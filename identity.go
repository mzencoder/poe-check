package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mzencoder/poe-check/internal/ledger"
)

// Coordinates are not part of a weapon identity. In particular a Divine
// can change every non-fractured number, while a Regal replaces the name.
func containsKeys(now, before []string) bool {
	j := 0
	for _, key := range now {
		if j < len(before) && before[j] == key {
			j++
		}
	}
	return j == len(before)
}

type confidence int

const (
	different confidence = iota
	possible
	promotion
	sameRare
	sameAffixes
)

func identityMatch(old, next weaponIdentity) confidence {
	if old.Name == "" || next.Name == "" ||
		old.Level > 0 && next.Level > 0 && old.Level != next.Level ||
		old.Class != "" && next.Class != "" && old.Class != next.Class ||
		old.Base != "" && next.Base != "" && old.Base != next.Base ||
		!containsKeys(next.Fractures, old.Fractures) {
		return different
	}
	complete := old.Base != "" && old.Base == next.Base && old.Level != 0 && old.Level == next.Level && old.Class != "" && old.Class == next.Class
	switch old.Rarity {
	case "rare", "unique":
		if old.Rarity != next.Rarity || old.Name != next.Name {
			return different
		}
		if !complete || old.Rarity == "unique" {
			return possible
		}
		if len(old.Affixes) > 0 && slices.Equal(old.Affixes, next.Affixes) {
			return sameAffixes
		}
		return sameRare
	case "magic":
		if next.Rarity != "magic" && next.Rarity != "rare" {
			return different
		}
		if len(old.Affixes) > 0 && containsKeys(next.Affixes, old.Affixes) {
			if complete {
				return promotion
			}
			return possible
		}
		if old.Name == next.Name || complete && next.Rarity == "rare" {
			return possible
		}
	case "normal":
		if complete && (next.Rarity == "normal" || next.Rarity == "magic" || next.Rarity == "rare") {
			return possible
		}
	}
	return different
}

func lastCopy(i *ledger.Item) string {
	if i.Snapshot != "" {
		return i.Snapshot
	}
	return i.Seed
}

// Never break a tie with recency, current position or selected card.
func (t *tracker) matches(raw string) ([]int64, confidence) {
	next := parseIdentity(raw)
	var ids []int64
	best := different
	for j := range t.book.Items {
		i := &t.book.Items[j]
		if i.Done || lastCopy(i) == "" {
			continue
		}
		rank := identityMatch(parseIdentity(lastCopy(i)), next)
		if rank == different || rank < best {
			continue
		}
		if rank > best {
			best = rank
			ids = nil
		}
		ids = append(ids, i.ID)
	}
	return ids, best
}

type weaponSelection struct {
	id   int64
	base *previewBase // a copied new base starts costing only on first use
}

type weaponChoice struct {
	candidates []int64
	from       int64
	raw, name  string
	pos        gameSlot
	at         time.Time
}

func (t *tracker) clearWeapon() {
	t.focus = weaponSelection{}
	t.selected = nil
	t.choice = nil
	if t.page == "choose" {
		t.page, t.offset = "", 0
	}
}

func (t *tracker) focused() bool { return t.focus.id != 0 || t.focus.base != nil }

func (t *tracker) focusLabel() string {
	if i := t.book.Find(t.focus.id); i != nil {
		return fmt.Sprintf("#%d   %s", i.ID, i.Name)
	}
	if b := t.focus.base; b != nil {
		return b.name
	}
	return ""
}

func (t *tracker) selectWeapon(id int64) {
	t.clearWeapon()
	t.bindID = 0
	t.focus.id = id
	// A merged batch has no remaining card. Manual selection retains
	// locations only for stacks and unidentified batches.
	t.marks = slices.DeleteFunc(t.marks, func(m mark) bool {
		if m.id == 0 {
			return !t.auto && !m.stack()
		}
		i := t.book.Find(m.id)
		return i == nil || i.Done || !t.auto && !i.Temporary
	})
	if t.page == "" {
		t.archive = false
		t.offset = 0
	}
}

// A DPS check during an ongoing Shift series must not end the series.
// Only continue on the exact same card and within the original timeout.
func (t *tracker) inspectWeapon(raw string, p gameSlot, now time.Time, shift bool) string {
	var source mark
	var id int64
	if shift && t.selected != nil && t.selected.used > 0 && !now.Before(t.at) && now.Sub(t.at) <= 15*time.Second {
		if target, _ := t.targetAt(p); target != nil && target.id != 0 && target.id == t.focus.id {
			source, id = *t.selected, target.id
		}
	}
	result := t.copyWeapon(raw, p, now)
	if id != 0 && t.focus.id == id && t.choice == nil {
		if i := t.book.Find(id); i != nil && i.CapturedAt.Equal(now) && i.Snapshot == raw {
			if source.left < 0 && t.mouseMode && t.auto {
				t.selected = &source
			} else if m := t.findMark(source.pos); m != nil && m.stack() && m.name == source.name && m.left > 0 {
				t.selected = m // copying may have reallocated the marks
			}
		}
	}
	return result
}

func (t *tracker) copyWeapon(raw string, p gameSlot, now time.Time) string {
	if !t.enabled || t.book == nil || len(raw) > 65536 {
		return ""
	}
	w := parseWeapon(raw)
	if w.name == "" || w.seen.aps <= 0 || w.seen.total() <= 0 {
		return ""
	}
	if t.choice != nil {
		return "Выбери оружие в разделе «Затраты»"
	}
	if p.valid() {
		t.invalidate(p)
	}
	name := weaponTitle(w.name, w.base)
	t.selected = nil
	t.cancelMove()
	from := t.anonymousAt(p)
	if t.bindID != 0 {
		return t.confirmWeapon(from, t.bindID, raw, name, p, now)
	}
	ids, rank := t.matches(raw)
	if !t.auto && t.focused() && len(ids) > 0 {
		from = 0
	}
	if len(ids) == 1 && rank >= promotion {
		return t.confirmWeapon(from, ids[0], raw, name, p, now)
	}
	if len(ids) == 0 && from != 0 {
		return t.confirmWeapon(0, from, raw, name, p, now)
	}
	if len(ids) == 0 && (!t.focused() || t.auto) {
		for _, i := range t.book.Items {
			// A different weapon still on the table is not a candidate.
			if !i.Done && i.Temporary && !(t.auto && slices.ContainsFunc(t.marks, func(m mark) bool { return m.id == i.ID })) {
				ids = append(ids, i.ID)
			}
		}
	}
	if len(ids) > 0 {
		t.choice = &weaponChoice{candidates: ids, from: from, raw: raw, name: name, pos: p, at: now}
		t.page, t.offset = "choose", 0
		t.status = "Выбери оружие в разделе «Затраты»"
		return t.status
	}
	t.prepareWeapon(raw, name, p)
	t.status = "Новая база   ·   Учёт с первой траты"
	return t.status
}

func (t *tracker) prepareWeapon(raw, name string, p gameSlot) {
	t.selectWeapon(0)
	t.focus.base = &previewBase{name: name, raw: raw, key: offerKey(raw)}
	t.rememberWeapon(p)
}

func (t *tracker) confirmWeapon(from, id int64, raw, title string, p gameSlot, now time.Time) string {
	rename := title
	if old := t.book.Find(id); old != nil {
		prev := parseWeapon(lastCopy(old))
		// Respect an explicitly assigned alias while updating the real
		// item name in the copy used by subsequent comparisons.
		if old.Name != unlabelled && old.Name != weaponTitle(prev.name, prev.base) {
			rename = ""
		}
	}
	if !t.saved(t.book.Identify(from, id, raw, now.UTC(), rename)) {
		return t.status
	}
	if id == 0 {
		id = t.book.Active
	}
	if from != 0 && t.viewID == from && t.book.Find(from) == nil {
		t.viewID = id
		t.page = ""
	}
	t.selectWeapon(id)
	t.rememberWeapon(p)
	t.status = savedReceipt(t.book.Find(id))
	return t.status
}

func savedReceipt(i *ledger.Item) string {
	return fmt.Sprintf("Крафт #%d   ·   Снимок сохранён   ·   %s", i.ID, itemCost(*i))
}

func (t *tracker) chooseWeapon(id int64) {
	q := t.choice
	if q == nil || id != 0 && !slices.Contains(q.candidates, id) {
		return
	}
	if id == 0 && q.from == 0 {
		t.prepareWeapon(q.raw, q.name, q.pos)
		t.status = "Новый крафт с первой траты."
		return
	}
	t.confirmWeapon(q.from, id, q.raw, q.name, q.pos, q.at)
}

func (t *tracker) spendOn(target weaponSelection, entry ledger.Entry) (int64, bool) {
	if b := target.base; b != nil {
		note := t.noteFor(b.raw, entry.At)
		price, has := t.baseQuote(note, entry.At)
		if !t.saved(t.book.StartTracked(b.name, price, !has, has, entry, seedWithOffer(b.raw, note))) {
			return 0, false
		}
		delete(t.offers, b.key)
		t.pendingNote(t.book.Active, note, has)
		return t.book.Active, true
	}
	return target.id, t.saved(t.book.Spend(target.id, entry))
}

func (c *canvas) choicePanel(t *tracker) {
	q := t.choice
	c.text(24, 78, 396, 21, true, gold, left, "Какой крафт продолжить?")
	c.text(24, 109, 396, 16, true, white, left, q.name)
	info := "Есть похожие вещи. Учёт ждёт твоего выбора."
	if q.from != 0 {
		info = fmt.Sprintf("Куда записать последние траты из #%d?", q.from)
	}
	c.text(24, 139, 396, 14, false, light, left, info)
	for j := 0; j < trackerRows && t.offset*trackerRows+j < len(q.candidates); j++ {
		i := t.book.Find(q.candidates[t.offset*trackerRows+j])
		if i == nil {
			continue
		}
		y := 166 + 45*j
		c.box(24, y, 396, 41, 7, raised)
		c.text(35, y+11, 255, 15, true, white, left, fmt.Sprintf("#%d  %s", i.ID, i.Name))
		c.text(286, y+11, 122, 14, true, gold, right, itemCost(*i))
		hint := lastUse(i)
		if n := len(i.Entries); n > 0 {
			hint += "   ·   " + strings.TrimSpace(i.Entries[n-1].Name)
		}
		c.text(35, y+29, 372, 12, false, muted, left, hint)
	}
	c.text(24, 416, 271, 14, false, muted, left, "Отдельную вещь начни как новую.")
}
