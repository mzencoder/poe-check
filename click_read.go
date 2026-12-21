package main

import (
	"fmt"
	"image"
	"time"

	"github.com/mzencoder/poe-check/internal/vision"
)

func (p gameSlot) point() image.Point { return image.Pt(p.X, p.Y) }

// Called exclusively on a physical mouse-down in the foreground game.
// No input is sent to the game. A release, movement, timer or focus change
// cannot take a screenshot. One local crop is shared by all image checks.
func (t *tracker) physicalClick(p gameSlot, right, shift bool, now time.Time, read func() (*image.RGBA, error)) bool {
	if !t.mouseMode || !t.auto {
		return t.click(p, right, shift, now)
	}
	if !t.enabled || t.book == nil || t.choice != nil || t.bindID != 0 || !p.valid() || t.invalidate(p) {
		t.selected = nil
		t.cancelMove()
		return false
	}
	if right {
		t.cancelMove()
		t.unmatched = true
		t.selected = nil
		frame, err := read()
		if err != nil || frame == nil {
			t.status = "Не видно игру. Проверь оконный режим."
			return false
		}
		name := vision.Currency(frame, p.point(), p.H)
		if name == "" {
			t.status = "Иконка не распознана. Убери фильтр или подсказку."
			return false
		}
		// The source is intentionally short-lived. The same cell can
		// supply a different currency on the very next right click.
		t.unmatched = false
		t.selected = &mark{pos: p, name: name, left: -1}
		t.at = now
		t.status = "Выбрано · " + name
		return false
	}
	if t.unmatched {
		t.unmatched = shift
		t.missed++
		t.status = "Пропуск · валюта не распознана."
		return false
	}
	if t.selected == nil {
		return t.click(p, false, shift, now)
	}
	if p.near(t.selected.pos) || now.Before(t.at) || now.Sub(t.at) > 15*time.Second {
		t.selected = nil
		return false
	}
	frame, err := read()
	if err == nil && frame != nil {
		if box, ok := weaponBox(frame, p); ok {
			return t.applyToWeapon(p, box, shift, now)
		}
	}
	t.missed++
	t.status = "Пропуск · не удалось выделить оружие."
	if !shift {
		t.selected = nil
	}
	return false
}

func (t *tracker) applyToWeapon(p gameSlot, box image.Rectangle, shift bool, now time.Time) bool {
	// One footprint may straddle up to eight inventory cells. Combine
	// clicks anywhere on it but never combine two separate cards.
	p.X, p.Y = (box.Min.X+box.Max.X)/2, (box.Min.Y+box.Max.Y)/2
	var hit *mark
	for i := range t.marks {
		m := &t.marks[i]
		if !m.pos.point().In(box) {
			continue
		}
		if hit != nil || m.stack() {
			t.selected = nil
			t.missed++
			t.status = "Пропуск · проверь привязки оружия."
			return false
		}
		hit = m
	}
	if hit != nil {
		hit.pos = p
		hit.box = box
	}
	if !t.click(p, false, shift, now) {
		return false
	}
	if m := t.findMark(p); m != nil && !m.stack() {
		m.box = box
	}
	return true
}

func (t *tracker) exchangeStatus(now time.Time) string {
	switch {
	case t.loading:
		return "GGG · загрузка"
	case !t.pricesFresh(now):
		return "GGG · нет цен"
	default:
		start := t.quotes.At.Add(-time.Hour).Local()
		return fmt.Sprintf("GGG · %s–%s", start.Format("15:04"), t.quotes.At.Local().Format("15:04"))
	}
}
