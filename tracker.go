package main

import (
	"fmt"
	"image"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mzencoder/poe-check/internal/exchange"
	"github.com/mzencoder/poe-check/internal/ledger"
	"github.com/mzencoder/poe-check/internal/market"
)

const trackerLeague = "Conquerors of Wraeclast"

// Click targets live only in the current game window, never in the ledger.
type gameSlot struct{ X, Y, W, H int }

func (p gameSlot) valid() bool {
	return p.W >= 320 && p.H >= 240 && p.X >= 0 && p.Y >= 0 && p.X < p.W && p.Y < p.H
}

type mark struct {
	weaponSelection // zero for a currency stack
	pos             gameSlot
	box             image.Rectangle // footprint determined on a manual click
	name            string
	left, used      int // last known stack minus observed uses, and uses since binding
}

type tracker struct {
	book                *ledger.Book
	focus               weaponSelection
	choice              *weaponChoice
	offers              map[weaponKey]offer
	unpriced            map[int64]string
	viewID              int64
	quotes              market.Snapshot
	exchangeHour        time.Time // UTC start of the GGG trading hour
	requestedHour       time.Time
	exchangeRetry       time.Time
	enabled, loading    bool
	auto                bool
	mouseMode           bool
	unmatched           bool
	missed              int
	carry               *mark
	marks               []mark
	bindID              int64
	selected            *mark
	at                  time.Time
	title, info, status string
	page                string
	archive             bool
	offset              int
	form                trackingForm
}

func (t *tracker) reset() {
	t.clearWeapon()
	t.marks = nil
	t.carry = nil
	t.unmatched = false
	t.bindID = 0
	if t.page == "marks" {
		t.offset = 0
	}
	t.status = "Привязки очищены. История сохранена."
}

func (t *tracker) invalidate(p gameSlot) bool {
	if len(t.marks) > 0 && (t.marks[0].pos.W != p.W || t.marks[0].pos.H != p.H) {
		id, focus := t.bindID, t.focus
		t.reset()
		t.bindID = id
		if !t.auto {
			t.focus = focus
		}
		t.status = "Размер игры изменился. Повтори привязку."
		return true
	}
	return false
}

func (t *tracker) findMark(p gameSlot) *mark {
	if !p.valid() {
		return nil
	}
	r := max(6, min(p.W*9/16, p.H)/58)
	var found *mark
	best := r*r + 1
	for i := range t.marks {
		q := t.marks[i].pos
		if p.W != q.W || p.H != q.H {
			continue
		}
		d := (p.X-q.X)*(p.X-q.X) + (p.Y-q.Y)*(p.Y-q.Y)
		if d == best {
			found = nil
		}
		if d < best {
			found, best = &t.marks[i], d
		}
	}
	return found
}

func (t *tracker) unbind(id int64) {
	t.selected = nil
	if t.carry != nil && t.carry.id == id {
		t.cancelMove()
	}
	t.marks = slices.DeleteFunc(t.marks, func(m mark) bool { return m.id == id })
	if t.bindID == id {
		t.bindID = 0
	}
}

func closedHour(now time.Time) time.Time {
	return now.UTC().Truncate(time.Hour).Add(-time.Hour)
}

func (t *tracker) pricesFresh(now time.Time) bool {
	if t.quotes.League != trackerLeague || t.quotes.At.IsZero() || now.Before(t.quotes.At) || len(t.quotes.Prices) == 0 {
		return false
	}
	if t.exchangeHour.IsZero() {
		return now.Sub(t.quotes.At) < time.Hour
	}
	return t.exchangeHour.Equal(closedHour(now))
}

func (t *tracker) beginExchange(now time.Time) bool {
	if t == nil || t.book == nil || t.loading || now.Before(t.exchangeRetry) || t.pricesFresh(now) {
		return false
	}
	t.loading = true
	t.requestedHour = closedHour(now)
	return true
}

var apostrophes = strings.NewReplacer("’", "'", "‘", "'", "ʼ", "'", "＇", "'")

// Keep the window's existing typed message. At carries the closing time of
// the digest, so a delayed result can be checked against the requested hour.
func exchangeQuotes(s exchange.Snapshot) market.Snapshot {
	if s.Hour.IsZero() || len(s.Prices) == 0 {
		return market.Snapshot{}
	}
	names := make(map[string]string, len(s.Prices))
	for name := range s.Prices {
		normalized := apostrophes.Replace(name)
		if _, exists := names[normalized]; exists {
			names[normalized] = "" // don't price an ambiguous material
			continue
		}
		names[normalized] = name
	}
	return market.Snapshot{League: s.League, At: s.Hour.Add(time.Hour), Prices: s.Prices, Names: names}
}

func (t *tracker) rate(name string, now time.Time) (int64, bool) {
	if strings.EqualFold(name, "Divine Orb") {
		return ledger.Scale, true
	}
	if !t.pricesFresh(now) {
		return 0, false
	}
	price, ok := t.quotes.Quote(apostrophes.Replace(name))
	if !ok || price <= 0 || price > 1e8 || math.IsNaN(price) {
		return 0, false
	}
	n := int64(math.Round(price * ledger.Scale))
	return n, n > 0
}

func (t *tracker) receive(s market.Snapshot, now time.Time) {
	t.loading = false
	requested := t.requestedHour
	t.requestedHour, t.exchangeHour, t.exchangeRetry = time.Time{}, time.Time{}, time.Time{}
	if !requested.IsZero() {
		// If UTC rolled over in flight, retry on the next action. An older
		// digest must never settle pending costs using an out-of-date price.
		if !requested.Equal(closedHour(now)) {
			t.quotes = market.Snapshot{}
			return
		}
		if s.League != trackerLeague || !s.At.Equal(requested.Add(time.Hour)) || len(s.Prices) == 0 {
			t.quotes = market.Snapshot{}
			t.exchangeRetry = now.Add(10 * time.Minute)
			if boundary := requested.Add(2 * time.Hour); t.exchangeRetry.After(boundary) {
				t.exchangeRetry = boundary
			}
			return
		}
		t.exchangeHour = requested
	}
	t.quotes = s
	if t.book == nil {
		return
	}
	for id, note := range t.unpriced {
		i := t.book.Find(id)
		if i == nil || i.Done || !i.BaseUnknown || i.PaidCurrency != "" {
			delete(t.unpriced, id)
			continue
		}
		if v, ok := t.baseQuote(note, now); ok && t.saved(t.book.EstimateBase(id, v)) {
			delete(t.unpriced, id)
		}
	}
	resolved := make(map[string]int64)
	for _, name := range paymentCurrency {
		if price, ok := t.rate(name, now); ok {
			resolved[name] = price
		}
	}
	if !t.saved(t.book.ResolvePurchases(resolved)) {
		return
	}
	for _, i := range t.book.Items {
		if i.Done {
			continue
		}
		for _, e := range i.Entries {
			if e.Pending {
				if price, ok := t.rate(e.Name, now); ok {
					resolved[e.Name] = price
				}
			}
		}
	}
	if len(resolved) > 0 {
		t.saved(t.book.Resolve(resolved))
	}
}

var priceNote = regexp.MustCompile(`(?im)^\s*(?:note|примечание):\s*~(?:price|b/o)\s+([0-9]+(?:[.,][0-9]+)?)\s+(div(?:ine)?|ex(?:alt(?:ed)?)?|chaos)(?:\s+orb[s]?)?[ \t\r]*$`)

func (t *tracker) baseQuote(raw string, now time.Time) (int64, bool) {
	m := priceNote.FindStringSubmatch(strings.ReplaceAll(raw, "\u00a0", " "))
	if m == nil {
		return 0, false
	}
	n, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", "."), 64)
	name := "Chaos Orb"
	switch {
	case strings.HasPrefix(strings.ToLower(m[2]), "div"):
		name = "Divine Orb"
	case strings.HasPrefix(strings.ToLower(m[2]), "ex"):
		name = "Exalted Orb"
	}
	rate, ok := t.rate(name, now)
	v := math.Round(float64(rate) * n)
	if !ok || err != nil || v < 1 || v > 1e14 {
		return 0, false
	}
	return int64(v), true
}

func (t *tracker) saved(err error) bool {
	if err == nil {
		return true
	}
	t.selected = nil
	t.status = "Ошибка записи. Проверь файл журнала."
	return false
}

func (t *tracker) bind(raw string, p gameSlot, now time.Time) {
	t.selected = nil
	t.cancelMove()
	t.title, t.info = "Нет привязки", "Скопируй оружие или стопку с количеством."
	if t.book == nil || !t.enabled {
		t.info = "Открой «История крафта» и включи учёт."
		return
	}
	if !p.valid() {
		t.info = "Точка вне окна игры. Повтори копирование."
		return
	}
	if t.invalidate(p) {
		t.info = t.status
		return
	}
	existing := t.findMark(p)
	if name, n, ok := market.ReadStack(raw); ok {
		if existing != nil && !existing.stack() && !t.auto {
			t.info = "Здесь есть траты. Проверь «История крафта»."
			return
		}
		t.title = name
		t.info = fmt.Sprintf("В стопке %d шт.", n)
		if price, ok := t.rate(name, now); ok {
			t.info += "   ·   " + money(price) + " за шт."
		} else {
			t.info += "   ·   Цена пока неизвестна"
		}
		if t.mouseMode && t.auto {
			// A copied stack is informational here. Never turn a source
			// position into a fallback if the icon is later unrecognizable.
			t.status = t.info
			return
		}
		if existing == nil {
			t.marks = append(t.marks, mark{pos: p, name: name, left: n})
		} else {
			if !existing.stack() && existing.weaponSelection == t.focus {
				t.focus = weaponSelection{}
			}
			if existing.name == name && existing.used > 0 {
				if existing.left != n {
					t.info = fmt.Sprintf("Ожидалось %d, в стопке %d. Сверь журнал.", existing.left, n)
				} else {
					t.info = fmt.Sprintf("Остаток совпал · учтено %d шт.", existing.used)
				}
			}
			*existing = mark{pos: p, name: name, left: n}
		}
		t.status = t.info
		return
	}
	w := parseWeapon(raw)
	if w.name == "" || w.seen.aps <= 0 || w.seen.total() <= 0 {
		return
	}
	// Explicit Ctrl+Alt+C on a weapon registers a separate copy even
	// when another weapon has completely identical stats.
	name := weaponTitle(w.name, w.base)
	t.title = name
	if t.bindID != 0 {
		t.info = t.confirmWeapon(t.anonymousAt(p), t.bindID, raw, name, p, now)
		return
	}
	note := t.noteFor(raw, now)
	price, has := t.baseQuote(note, now)
	if !t.saved(t.book.Register(name, price, !has, has, seedWithOffer(raw, note))) {
		t.info = t.status
		return
	}
	id := t.book.Active
	t.selectWeapon(id)
	t.rememberWeapon(p)
	delete(t.offers, offerKey(raw))
	t.pendingNote(id, note, has)
	t.info = fmt.Sprintf("Отдельный крафт #%d · база %s", id, shownCost(price, !has, has))
	t.status = t.info
}

func (t *tracker) click(p gameSlot, right, shift bool, now time.Time) bool {
	if t.book == nil || !t.enabled || t.choice != nil || t.bindID != 0 || !p.valid() || t.invalidate(p) {
		t.selected = nil
		t.cancelMove()
		return false
	}
	if right {
		t.selected = nil
		t.cancelMove()
		if !t.mouseMode || !t.auto {
			if m := t.findMark(p); m != nil && m.stack() && m.left > 0 {
				t.selected, t.at = m, now
			}
		}
		return false
	}
	source := t.selected
	t.selected = nil
	if source == nil {
		if t.auto && !shift {
			t.moveClick(p)
		}
		return false
	}
	if source.left == 0 || p.near(source.pos) || now.Before(t.at) || now.Sub(t.at) > 15*time.Second {
		return false
	}
	m, ambiguous := t.targetAt(p)
	if ambiguous || m != nil && m.stack() {
		if ambiguous {
			t.status = "Цели слишком близко. Кликни точнее."
		}
		return false
	}
	unit, priced := t.rate(source.name, now)
	entry := ledger.Entry{Name: source.name, Quantity: 1, Unit: unit, At: now.UTC(), Estimated: priced && source.name != "Divine Orb", Pending: !priced, Unconfirmed: true}
	// In auto mode a previous DPS check must never direct the next debit.
	target := t.focus
	if t.auto || !t.focused() {
		target = weaponSelection{}
		if m != nil {
			target = m.weaponSelection
		}
	}
	var chargedID int64
	if target == (weaponSelection{}) {
		sourcePos := source.pos
		m = t.firstUse(p, entry)
		if m == nil {
			return true
		}
		// Appending the new mark can move the backing array.
		if source.left > 0 {
			source = t.findMark(sourcePos)
		}
		chargedID = m.id
	} else {
		id, ok := t.spendOn(target, entry)
		if !ok {
			return true
		}
		chargedID = id
	}
	// Publish a preview's new ID only after the journal write succeeded.
	if t.auto {
		m.weaponSelection = weaponSelection{id: chargedID}
		t.focus = m.weaponSelection
	} else if t.focused() {
		t.focus = weaponSelection{id: chargedID}
	}
	if source.left > 0 {
		source.left--
	}
	source.used++
	t.status = fmt.Sprintf("#%d   +1 %s · %s", chargedID, source.name, itemCost(*t.book.Find(chargedID)))
	if shift && source.left != 0 {
		t.selected = source
		t.at = now
	}
	return true
}

func money(n int64) string {
	s := strconv.FormatInt(n/ledger.Scale, 10)
	if fraction := n % ledger.Scale; fraction != 0 {
		s += decimal(".") + strings.TrimRight(fmt.Sprintf("%06d", fraction), "0")
	}
	return s + " D"
}

func cost(i ledger.Item) (int64, bool, bool) {
	missing, estimated := i.BaseUnknown, i.BaseEstimated
	for _, e := range i.Entries {
		missing = missing || e.Pending
		estimated = estimated || e.Estimated
	}
	return i.Total(), missing, estimated
}

func shownCost(n int64, missing, estimated bool) string {
	if missing && n == 0 {
		return tr("нет цены")
	}
	// Keep the full unit price in the journal and editor. Round only
	// after summing, so small currencies remain visible in totals.
	value := money(n)
	if n >= 1000 {
		step := int64(100)
		if n >= ledger.Scale {
			step = 10000
		} else if n >= 100000 {
			step = 1000
		}
		if n < math.MaxInt64-step {
			value = money((n + step/2) / step * step)
		}
	}
	if missing {
		return value + " + ?"
	}
	if estimated {
		return "≈ " + value
	}
	return value
}

func itemCost(i ledger.Item) string { return shownCost(cost(i)) }
