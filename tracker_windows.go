package main

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"time"

	"github.com/mzencoder/poe-check/internal/exchange"
	"github.com/mzencoder/poe-check/internal/ledger"
	"github.com/mzencoder/poe-check/internal/market"
)

const wmMarket = 0x8003

var marketResult = make(chan market.Snapshot, 1)

func loadTracker() *tracker {
	t := &tracker{auto: true}
	if root, err := os.UserConfigDir(); err == nil {
		t.book, _ = ledger.New(filepath.Join(root, "DivineDPS", "crafts.json"))
	}
	if t.book == nil {
		t.status = "Не удалось открыть журнал crafts.json."
	} else {
		for _, item := range t.book.Items {
			if !item.Done && item.BaseUnknown && item.PaidCurrency == "" {
				t.pendingNote(item.ID, priceNote.FindString(item.Seed), false)
			}
		}
	}
	return t
}

// Network workers have no access to the clipboard, marks or ledger.
func updatePrices() {
	t := screen.tracker
	now := time.Now()
	if !t.beginExchange(now) {
		return
	}
	h := mainWindow
	go func() {
		s, _ := exchange.Fetch(context.Background(), trackerLeague, now)
		marketResult <- exchangeQuotes(s)
		postMessage.Call(h, wmMarket, 0, 0)
	}()
}

func onCraftClipboard(text string, slot gameSlot) {
	t := screen.tracker
	if t != nil && t.choice != nil {
		t.title, t.info = "Выбери оружие", "Открой раздел «Затраты» для выбора."
		screen.bindingInfo = true
		return
	}
	if t != nil && !t.enabled && t.book != nil && slot.valid() {
		if _, _, ok := market.ReadStack(text); ok && watchCraftClicks(true) {
			t.enabled = true
		}
	}
	if t == nil || !t.enabled {
		onClipboard(text)
		return
	}
	screen.bindingInfo = true
	t.bind(text, slot, time.Now())
	updatePrices()
}

func onTrackedResult(text string, slot gameSlot) {
	if t := screen.tracker; t != nil && t.enabled {
		now := time.Now()
		screen.receipt = t.inspectWeapon(text, slot, now, craftWatch.shift[0] || craftWatch.shift[1])
		if i := t.book.Find(t.focus.id); i != nil && i.CapturedAt.Equal(now) {
			screen.receiptID = i.ID
		}
		if t.choice != nil {
			screen.trackingPage = true
		}
	}
}

// Only repaint the still-open copy that received a price. Never re-open
// a dismissed window or start a second celebration from a network callback.
func refreshReceipt() {
	t := screen.tracker
	if overlayWindow == 0 || screen.bindingInfo || screen.receiptID == 0 || t == nil || t.focus.id != screen.receiptID {
		return
	}
	if i := t.book.Find(screen.receiptID); i != nil && !i.Stale {
		if text := savedReceipt(i); text != screen.receipt {
			screen.receipt = text
			drawLayer(overlayWindow, render(overlayScale, true, ""), nil)
		}
	}
}

func cancelCraftClick() {
	if t := screen.tracker; t != nil {
		t.selected = nil
		t.unmatched = false
	}
}

func onCraftClick(game uintptr, slot gameSlot, right, shift bool) {
	t := screen.tracker
	if t == nil || !t.enabled {
		return
	}
	old := t.status
	if t.physicalClick(slot, right, shift, time.Now(), func() (*image.RGBA, error) {
		return captureClick(game, slot)
	}) || old != t.status {
		updatePrices()
		if screen.trackingPage {
			redrawMain()
		}
	}
}

func trackerAction(action string) {
	t := screen.tracker
	if t == nil {
		return
	}
	switch action {
	case "back":
		screen.trackingPage = false
	case "record":
		if t.book == nil {
			return
		}
		if !watchCraftClicks(!t.enabled) {
			t.status = "Не удалось подключить мышь."
			return
		}
		t.enabled = !t.enabled
		t.selected = nil
		if t.enabled {
			if t.auto {
				t.mouseMode = true
				t.missed = 0
				t.status = "Один фрагмент экрана на клик. Перед боем — пауза."
			} else {
				t.status = "Нажми Ctrl+Alt+C на стопках расходников."
			}
			updatePrices()
		} else {
			t.mouseMode = false
			t.reset()
			t.status = "На паузе. История сохранена."
		}
	case "pasteField":
		t.paste(readClipboard(0, 0))
	default:
		t.action(action)
		if t.enabled || t.editing() {
			updatePrices()
		}
	}
}
