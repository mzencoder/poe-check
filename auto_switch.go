package main

import (
	"fmt"
	"image"
	"slices"

	"github.com/mzencoder/poe-check/internal/ledger"
)

func (m mark) stack() bool { return m.weaponSelection == (weaponSelection{}) }

// Prefer a precise hit. Weapons are taller than one cell, so allow a little
// more vertical travel around the point copied or dropped by the player.
// Never expand a stack's hit area or guess between overlapping targets.
func (t *tracker) targetAt(p gameSlot) (*mark, bool) {
	if !p.valid() {
		return nil, false
	}
	var hit *mark
	for j := range t.marks {
		m := &t.marks[j]
		if m.pos.W == p.W && m.pos.H == p.H && image.Pt(p.X, p.Y).In(m.box) {
			if hit != nil {
				return nil, true
			}
			hit = m
		}
	}
	if hit != nil {
		return hit, false
	}
	if m := t.findMark(p); m != nil {
		return m, false
	}
	r := max(6, min(p.W*9/16, p.H)/58)
	for j := range t.marks {
		m := &t.marks[j]
		if p.near(m.pos) {
			return nil, true // tied nearest marks
		}
		if !t.auto || m.stack() || !m.box.Empty() || p.W != m.pos.W || p.H != m.pos.H {
			continue
		}
		dx, dy := p.X-m.pos.X, p.Y-m.pos.Y
		if dx*dx <= r*r && dy*dy <= 6*r*r {
			if hit != nil {
				return nil, true
			}
			hit = m
		}
	}
	return hit, false
}

// A marker routes a click. Only a copied description or an explicit player
// choice can identify an existing card. Never move a named card's expenses
// just because a different weapon was copied over its old location.
func (t *tracker) anonymousAt(p gameSlot) int64 {
	if m, _ := t.targetAt(p); m != nil && m.id != 0 {
		if i := t.book.Find(m.id); i != nil && !i.Done && lastCopy(i) == "" &&
			(i.Temporary || slices.ContainsFunc(i.Entries, func(e ledger.Entry) bool { return e.Unconfirmed })) {
			return i.ID
		}
	}
	return 0
}

func (t *tracker) rememberWeapon(p gameSlot) {
	if !t.auto || !t.focused() || !p.valid() {
		return
	}
	// The physical copy supersedes the last occupant of this position.
	// A temporary batch may already have been merged by Identify.
	t.selected = nil
	var old gameSlot
	var box image.Rectangle
	if occupied, _ := t.targetAt(p); occupied != nil {
		old = occupied.pos
		box = occupied.box
	}
	t.marks = slices.DeleteFunc(t.marks, func(m mark) bool {
		return p.near(m.pos) || m.pos == old ||
			m.weaponSelection == t.focus || m.id != 0 && t.book.Find(m.id) == nil
	})
	t.marks = append(t.marks, mark{pos: p, weaponSelection: t.focus, box: box})
}

func (t *tracker) moving() bool { return t.carry != nil }

func (t *tracker) releaseTarget() {
	if !t.auto || !t.focused() {
		return
	}
	t.selected = nil
	t.marks = slices.DeleteFunc(t.marks, func(m mark) bool { return m.weaponSelection == t.focus })
	if t.carry != nil && t.carry.weaponSelection == t.focus {
		t.cancelMove()
	}
	t.offset = 0
}

// If focus or the drag is lost we no longer know where the item is.
// Leave the ledger intact and require a new copy to restore this target.
func (t *tracker) cancelMove() {
	if t.carry == nil {
		return
	}
	if t.carry.weaponSelection == t.focus {
		t.focus = weaponSelection{}
	}
	t.carry = nil
	t.status = "Перенос прерван. Проверь пушку через Ctrl+C."
}

func (t *tracker) forgetAt(p gameSlot) {
	t.selected = nil
	t.cancelMove()
	if !t.auto || !t.enabled || !p.valid() || t.invalidate(p) {
		return
	}
	m, _ := t.targetAt(p)
	if m == nil {
		return
	}
	if m.weaponSelection == t.focus {
		t.focus = weaponSelection{}
	}
	pos := m.pos
	t.marks = slices.DeleteFunc(t.marks, func(q mark) bool { return q.pos == pos })
	t.status = "После быстрого переноса отметь предмет заново."
}

// Two clicks pick up and put down a weapon. Replacing another weapon
// leaves the displaced one on the cursor for the following click.
func (t *tracker) moveClick(p gameSlot) {
	dst, ambiguous := t.targetAt(p)
	if ambiguous || dst != nil && dst.stack() {
		t.cancelMove()
		return
	}
	if t.carry == nil {
		if dst == nil {
			return
		}
		next := *dst
		next.pos = p
		pos := dst.pos
		t.marks = slices.DeleteFunc(t.marks, func(q mark) bool { return q.pos == pos })
		t.carry = &next
		t.status = "Перенос оружия. Положи его левой кнопкой."
		return
	}
	if t.carry.pos.W != p.W || t.carry.pos.H != p.H {
		t.reset()
		return
	}
	placed := *t.carry
	if !placed.box.Empty() {
		placed.box = placed.box.Add(image.Pt(p.X-placed.pos.X, p.Y-placed.pos.Y))
	}
	placed.pos = p
	if dst != nil {
		displaced := *dst
		displaced.pos = p
		*dst, t.carry = placed, &displaced
		t.status = "Положи вторую пушку левой кнопкой."
		return
	}
	t.marks = append(t.marks, placed)
	t.carry = nil
	t.status = "Новое место оружия запомнено."
}

func (t *tracker) dropDragged(p gameSlot) {
	if !t.moving() {
		return
	}
	if !t.auto || !t.enabled || !p.valid() || t.invalidate(p) {
		t.cancelMove()
		return
	}
	// A small movement on button-up is still a click-to-pick-up.
	if !p.near(t.carry.pos) {
		t.moveClick(p)
	}
}

func (t *tracker) targetLabel(m mark) string {
	switch {
	case m.stack():
		return fmt.Sprintf("%d × %s", m.left, m.name)
	case m.base != nil:
		return m.base.name
	default:
		if i := t.book.Find(m.id); i != nil {
			return fmt.Sprintf("#%d   %s", m.id, i.Name)
		}
		return unlabelled
	}
}
