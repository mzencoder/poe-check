package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mzencoder/poe-check/internal/ledger"
	"github.com/mzencoder/poe-check/internal/market"
)

type trackingForm struct {
	field    int
	paidIn   int
	seed     string
	preview  *previewBase
	listing  bool
	selected bool
	values   [3]string // name, base cost / quantity, optional price per unit
	error    string
}

var paymentCurrency = [...]string{"Divine Orb", "Exalted Orb", "Chaos Orb"}

func paymentLabel(currency string) string {
	return strings.TrimSuffix(currency, " Orb")
}

func (f *trackingForm) loadListing(raw string) {
	note := priceNote.FindStringSubmatch(strings.ReplaceAll(raw, "\u00a0", " "))
	if note == nil {
		return
	}
	if _, ok := parseMoney(note[1]); !ok {
		return
	}
	f.paidIn = 0
	switch strings.ToLower(note[2])[:2] {
	case "ex":
		f.paidIn = 1
	case "ch":
		f.paidIn = 2
	}
	f.values[1] = strings.ReplaceAll(note[1], ".", ",")
	f.listing = true
}

func parseMoney(raw string) (int64, bool) {
	raw = strings.ReplaceAll(strings.TrimSpace(raw), ",", ".")
	whole, fraction, _ := strings.Cut(raw, ".")
	if len(whole) > 8 || len(fraction) > 6 || raw == "" || raw == "." {
		return 0, false
	}
	n, err := strconv.ParseUint("0"+whole+(fraction + "000000")[:6], 10, 64)
	return int64(n), err == nil
}

func (t *tracker) editing() bool { return t.page == "new" || t.page == "edit" || t.page == "spend" }

func (t *tracker) nextField() {
	if !t.editing() {
		return
	}
	n := 2
	if t.page == "spend" {
		n++
	}
	t.form.field = (t.form.field + 1) % n
	t.form.selected = true
}

func (t *tracker) input(r rune) {
	if !t.editing() {
		return
	}
	f := &t.form
	s := &f.values[f.field]
	if r == 1 {
		f.selected = true
		return
	}
	if r != '\b' && (!unicode.IsPrint(r) || (f.field > 0 && (r < '0' || r > '9') && r != '.' && r != ',')) {
		return
	}
	if f.selected {
		*s = ""
		f.selected = false
	}
	f.error = ""
	if r == '\b' {
		_, size := utf8.DecodeLastRuneInString(*s)
		*s = (*s)[:len(*s)-size]
		return
	}
	if f.field == 0 && utf8.RuneCountInString(*s) >= 120 || f.field > 0 && len(*s) >= 15 {
		return
	}
	*s += string(r)
}

func (t *tracker) paste(s string) {
	if !t.editing() {
		return
	}
	if t.page == "spend" {
		if name, _, ok := market.ReadStack(s); ok {
			t.form.values = [3]string{name, "1", ""}
			t.form.field, t.form.selected = 1, true
			return
		}
	} else if t.page == "new" {
		if r := parseWeapon(s); len(s) <= 65536 && r.seen.aps > 0 && r.name != "" {
			t.form = trackingForm{seed: s}
			t.form.values[0] = weaponTitle(r.name, r.base)
			if b := t.focus.base; b != nil && b.key == offerKey(s) {
				t.form.preview = b
			}
			t.form.loadListing(t.noteFor(s, time.Now()))
			t.form.field, t.form.selected = 1, true
			return
		}
	} else if t.page == "edit" && priceNote.MatchString(s) {
		t.form.loadListing(s)
		t.form.field, t.form.selected = 1, true
		return
	}
	s = strings.TrimSpace(s)
	if strings.ContainsAny(s, "\n\r") || len(s) > 500 {
		t.form.error = "Вставь одну строку."
		return
	}
	if t.form.field != 0 {
		proposed := s
		if !t.form.selected {
			proposed = t.form.values[t.form.field] + s
		}
		if _, ok := parseMoney(proposed); !ok {
			t.form.error = "Вставь число без знака и названия валюты."
			return
		}
	}
	for _, r := range s {
		t.input(r)
	}
}

func (t *tracker) commit() {
	if !t.editing() {
		return
	}
	f := &t.form
	name := strings.TrimSpace(f.values[0])
	if name == "" {
		f.error = "Укажи название."
		return
	}
	if t.page == "spend" {
		n, err := strconv.Atoi(f.values[1])
		if err != nil || n < 1 || n > 999999 {
			f.error = "Количество от 1 до 999 999."
			return
		}
		e := ledger.Entry{Name: name, Quantity: n}
		if f.values[2] == "" {
			rate, ok := t.rate(name, time.Now())
			e.Unit, e.Pending, e.Estimated = rate, !ok, ok && !strings.EqualFold(name, "Divine Orb")
		} else {
			value, ok := parseMoney(f.values[2])
			if !ok {
				f.error = "Укажи цену за штуку в Divine."
				return
			}
			e.Unit = value
		}
		if !t.saved(t.book.Spend(t.viewID, e)) {
			f.error = t.status
			return
		}
	} else {
		amount, ok := parseMoney(f.values[1])
		if !ok {
			f.error = "Введи цену покупки. Для своей базы — 0."
			return
		}
		currency := paymentCurrency[f.paidIn]
		rate, _ := t.rate(currency, time.Now())
		var id int64
		if t.page == "edit" {
			id = t.viewID
		}
		var seed []string
		if id == 0 && f.seed != "" {
			// A mouse application may have created this card while the
			// purchase editor was open. Never record the same base twice.
			if f.preview != nil && t.focus.base != f.preview {
				f.error = "Оружие сменилось. Проверь карточку в списке."
				return
			}
			seed = []string{f.seed}
		}
		if !t.saved(t.book.Purchase(id, name, amount, currency, rate, seed...)) {
			f.error = t.status
			return
		}
		delete(t.unpriced, id)
		if t.page == "new" {
			t.viewID = t.book.Active
			if f.seed != "" {
				delete(t.offers, offerKey(f.seed))
			}
			if f.preview != nil {
				// Replace only this particular preview, even if another
				// weapon has the same name and modifiers.
				t.focus = weaponSelection{id: t.viewID}
				for j := range t.marks {
					if t.marks[j].base == f.preview {
						t.marks[j].weaponSelection = t.focus
					}
				}
			}
			t.archive = false
		}
	}
	t.page, t.offset, t.status = "detail", 0, "Сохранено."
}

func (t *tracker) toggle(id int64) {
	i := t.book.Find(id)
	if i == nil {
		return
	}
	done := !i.Done
	if t.saved(t.book.SetDone(id, done)) {
		if t.focus.id == id {
			t.clearWeapon()
		}
		t.unbind(id)
		t.status = fmt.Sprintf("#%d снова в работе. Нажми Ctrl+C на пушке.", id)
		if done {
			t.status = fmt.Sprintf("#%d готово. Затраты зафиксированы.", id)
		}
		if t.page != "" {
			t.archive = done
		}
		t.offset = 0
	}
}

func (t *tracker) action(action string) {
	if t.book == nil {
		return
	}
	cmd, arg, _ := strings.Cut(action, "/")
	id, _ := strconv.ParseInt(arg, 10, 64)
	i := t.book.Find(t.viewID)
	switch cmd {
	case "payment":
		if (t.page == "new" || t.page == "edit") && id >= 0 && id < int64(len(paymentCurrency)) {
			t.form.paidIn = int(id)
			t.form.field, t.form.selected = 1, true
		}
	case "pick":
		t.chooseWeapon(id)
	case "auto", "manual":
		if auto := cmd == "auto"; auto != t.auto {
			t.cancelMove()
			t.unmatched = false
			t.auto = auto
			t.selectWeapon(0)
			t.offset = 0
			t.status = "Выбор по Ctrl+C. Скопируй нужную пушку."
			if auto {
				t.status = "Автовыбор. Отметь каждую пушку один раз."
				if t.mouseMode {
					t.status = "Крафт мышью. ПКМ по валюте, затем ЛКМ по пушке."
					t.marks = slices.DeleteFunc(t.marks, func(m mark) bool { return m.stack() })
				}
			}
		}
	case "release":
		t.releaseTarget()
		t.clearWeapon()
		t.bindID = 0
		t.status = "Выбор снят. Для продолжения нажми Ctrl+C."
	case "open":
		if t.saved(t.book.Select(id)) {
			t.viewID = id
			t.page, t.offset = "detail", 0
		}
	case "check":
		t.toggle(id)
	case "work", "done":
		t.archive, t.offset = cmd == "done", 0
	case "return":
		if t.page == "choose" {
			if t.choice != nil && t.choice.from == 0 {
				t.forgetAt(t.choice.pos)
			}
			t.clearWeapon()
			t.status = "Выбор отменён. Нажми Ctrl+C для продолжения."
			return
		}
		target := ""
		switch t.page {
		case "edit", "spend", "log", "result":
			target = "detail"
		case "delete":
			target = "log"
		case "reset":
			target = "marks"
		}
		t.page, t.offset = target, 0
	case "detail", "log", "result", "marks", "reset":
		t.page, t.offset = cmd, 0
	case "clearMarks":
		t.reset()
		t.page, t.offset = "", 0
	case "prev", "next":
		n := t.pageCount()
		if cmd == "prev" {
			t.offset = (t.offset + n - 1) % n
		} else {
			t.offset = (t.offset + 1) % n
		}
	case "new", "edit", "spend":
		if cmd != "new" && (i == nil || i.Done) {
			return
		}
		t.page = cmd
		t.form = trackingForm{selected: true}
		switch cmd {
		case "edit":
			t.form.field = 1
			t.form.values[0] = i.Name
			if i.PaidCurrency != "" {
				for j, currency := range paymentCurrency {
					if i.PaidCurrency == currency {
						t.form.paidIn = j
					}
				}
				t.form.values[1] = strings.TrimSuffix(money(i.PaidAmount), " D")
			} else {
				if i.BaseEstimated || i.BaseUnknown {
					t.form.loadListing(i.Seed)
				}
				if !t.form.listing && !i.BaseUnknown {
					t.form.values[1] = strings.TrimSuffix(money(i.Base), " D")
					t.form.listing = i.BaseEstimated
				}
			}
		case "new":
			if t.focus.base != nil && t.enabled {
				t.paste(t.focus.base.raw)
			} else if !screen.demo && screen.result.now.aps > 0 {
				t.form.values[0] = screen.result.name
			}
		case "spend":
			t.form.values[1] = "1"
		}
	case "field":
		if id >= 0 && id < 3 {
			t.form.field, t.form.selected = int(id), true
		}
	case "commit":
		t.commit()
	case "delete":
		if i != nil && !i.Done && id >= 0 && id < int64(len(i.Entries)) {
			t.page, t.offset = "delete", int(id)
		}
	case "confirmDelete":
		if i != nil && t.saved(t.book.RemoveEntry(i.ID, t.offset)) {
			t.page, t.offset, t.status = "log", 0, "Расход удалён."
		}
	case "link":
		if i == nil || i.Done {
			return
		}
		if !t.enabled {
			t.status = "Сначала включи учёт в списке."
			return
		}
		t.clearWeapon()
		t.bindID = i.ID
		t.page, t.offset = "", 0
		t.status = fmt.Sprintf("Для #%d нажми Ctrl+C на оружии.", i.ID)
	case "cancelLink":
		t.bindID = 0
		t.status = "Привязка отменена."
	case "unlink":
		if i != nil {
			t.unbind(i.ID)
			t.status = "Оружие отвязано."
		}
	}
}
