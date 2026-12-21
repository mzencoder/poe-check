package main

import (
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func TestCraftMouseButtons(t *testing.T) {
	for _, tt := range []struct {
		flags uint16
		want  craftMouseAction
	}{
		{1, mouseLeft}, {4, mouseRight},
		{1 | 8, mouseLeft}, {4 | 2, mouseRight}, // release of the opposite button
		{0, mouseIgnore}, {2, mouseIgnore}, {8, mouseIgnore},
		{0x400, mouseIgnore}, {0x800, mouseIgnore},
		{0x10, mouseCancel}, {0x40, mouseCancel}, {0x100, mouseCancel},
		{1 | 4, mouseCancel}, {1 | 0x10, mouseCancel},
	} {
		var buttons uint16
		if got := craftButton(tt.flags, true, &buttons, [4]bool{}, false); got != tt.want {
			t.Errorf("flags %#x: got %d, want %d", tt.flags, got, tt.want)
		}
	}
	for _, flags := range []uint16{1, 4} {
		var buttons uint16
		if craftButton(flags, false, &buttons, [4]bool{}, false) != mouseCancel {
			t.Error("accepted a click with no physical device")
		}
	}
	for i := range 4 {
		var buttons uint16
		var held [4]bool
		held[i] = true
		if craftButton(1, true, &buttons, held, false) != mouseTransfer ||
			craftButton(1, true, &buttons, held, false) != mouseIgnore ||
			craftButton(2, true, &buttons, held, false) != mouseIgnore ||
			craftButton(4, true, &buttons, held, false) != mouseCancel {
			t.Errorf("incorrect quick transfer or modified right click with modifier %d", i)
		}
	}
}

func TestCraftDragRelease(t *testing.T) {
	var buttons uint16
	for _, step := range []struct {
		flags            uint16
		physical, moving bool
		want             craftMouseAction
	}{
		{2, true, true, mouseIgnore}, // no preceding press
		{1, true, false, mouseLeft},
		{0, true, true, mouseIgnore},
		{8, true, true, mouseIgnore},
		{2, false, true, mouseIgnore}, // no device
		{2, true, true, mouseDrop},
		{2, true, true, mouseIgnore}, // repeat after a click-to-pick-up
		{1, true, true, mouseLeft},   // second click places the item
		{2, true, false, mouseIgnore},
		{1, true, false, mouseLeft}, // normal use of a currency
		{2, true, false, mouseIgnore},
	} {
		got := craftButton(step.flags, step.physical, &buttons, [4]bool{}, step.moving)
		if got != step.want {
			t.Fatalf("step %+v: got %d", step, got)
		}
	}
}

func TestCraftMouseRepeats(t *testing.T) {
	var held uint16
	for _, step := range []struct {
		flags uint16
		fresh bool
	}{
		{4, true}, {4, false}, {8, false}, // right click on a stack
		{1, true}, {0, false}, {0x400, false}, {1, false},
		{2, false}, {1, true}, {1, false}, // distinct second left click
		{2 | 4, true}, {4, false}, {8, false},
	} {
		if got := freshMousePress(&held, step.flags); got != step.fresh {
			t.Errorf("flags %#x: fresh=%v, want %v", step.flags, got, step.fresh)
		}
	}
}

func TestCraftKeyboardCancellation(t *testing.T) {
	oldWatch, oldTracker, oldListener := craftWatch, screen.tracker, listener
	defer func() { craftWatch, screen.tracker, listener = oldWatch, oldTracker, oldListener }()
	tr := &tracker{selected: &mark{}}
	screen.tracker = tr
	craftWatch.enabled = false
	craftKey(0x1B, 0, 0)
	if tr.selected == nil {
		t.Fatal("handled a key while paused")
	}
	craftWatch.enabled = true
	craftKey(0x10, 0x2a, 0)
	craftKey(0x10, 0x36, 0)
	craftKey(0x10, 0x2a, 1)
	if tr.selected == nil || craftWatch.shift != [2]bool{false, true} {
		t.Fatal("left Shift cancelled a series still held by right Shift")
	}
	craftKey(0x10, 0x36, 1)
	if tr.selected != nil || craftWatch.shift != [2]bool{} {
		t.Fatal("releasing the last Shift did not cancel the series")
	}
	tr.selected = &mark{}
	craftKey(0x1B, 0, 1)
	if tr.selected == nil {
		t.Fatal("Escape key-up cancelled the selection")
	}
	craftKey(0x1B, 0, 0)
	if tr.selected != nil {
		t.Fatal("Escape key-down did not cancel the selection")
	}
	tr.selected = &mark{}
	listener = copyListener{}
	craftKey(0x09, 0, 0)
	if tr.selected == nil {
		t.Fatal("Tab without Alt cancelled the selection")
	}
	listener.key(copyEvent{1, 0}, 0x12, 0)
	craftKey(0x09, 0, 0)
	if tr.selected != nil {
		t.Fatal("Alt+Tab did not cancel the selection")
	}
	tr.selected = &mark{}
	craftKey(0xA1, 0, 0)
	craftWatch.buttons = 1
	c := copyListener{window: 123, consumed: 24, deferred: true, press: copyPress{mode: craftCopy}}
	c.focus(0)
	if tr.selected != nil || craftWatch.shift != [2]bool{} || craftWatch.buttons != 0 || c != (copyListener{consumed: 24}) {
		t.Fatal("selection, modifiers or pending copy survived loss of game focus")
	}
}

// Exercise the real timer on a hidden window. No mouse subscription, desktop
// focus, physical input or market request is needed.
func TestCraftMoveFocusTimer(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hwnd, _, err := createWindow.Call(exToolWindow|exNoActivate, uintptr(unsafe.Pointer(wide("STATIC"))),
		0, wsPopup, 0, 0, 1, 1, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatal(err)
	}
	defer destroyWindow.Call(hwnd)
	oldWindow, oldWatch, oldTracker := mainWindow, craftWatch, screen.tracker
	defer func() {
		stopCraftFocusTimer()
		mainWindow, craftWatch, screen.tracker = oldWindow, oldWatch, oldTracker
	}()
	mainWindow = hwnd
	craftWatch.enabled = true
	for _, action := range []string{"drag", "second click", "escape", "focus loss"} {
		tr, raw, _ := eventTracker(t)
		tr.auto = true
		screen.tracker = tr
		a, b := eventSlot(1), eventSlot(3)
		now := time.Now()
		tr.copyWeapon(raw, a, now)
		tr.click(a, false, false, now)
		syncCraftFocusTimer()
		if !tr.moving() || !craftWatch.timer {
			t.Fatal("pickup did not start monitoring focus")
		}
		craftKey(0xA0, 0, 0)
		craftKey(0xA0, 0, 1)
		if !tr.moving() || !craftWatch.timer {
			t.Fatal("Shift release cancelled a pending move")
		}
		switch action {
		case "drag":
			tr.dropDragged(b)
			syncCraftFocusTimer()
		case "second click":
			tr.dropDragged(a)
			syncCraftFocusTimer()
			if !tr.moving() || !craftWatch.timer {
				t.Fatal("release at the source cancelled click-to-place")
			}
			tr.click(b, false, false, now)
			syncCraftFocusTimer()
		case "escape":
			craftKey(0x1B, 0, 0)
		case "focus loss":
			craftFocusChanged(0)
		}
		if tr.moving() || craftWatch.timer || len(tr.book.Items) != 0 {
			t.Fatalf("%s left a pending timer or created an expense", action)
		}
	}
}

func TestCraftSlotUsesClientPixels(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// A hidden, decorated surrogate on a virtual monitor with negative X.
	game, _, err := createWindow.Call(exToolWindow|exNoActivate, uintptr(unsafe.Pointer(wide("STATIC"))),
		0, wsPopup|wsCaption, ^uintptr(1399), 120, 1100, 800, 0, 0, 0, 0)
	if game == 0 {
		t.Fatal(err)
	}
	defer destroyWindow.Call(game)
	var origin winPoint
	var bounds winRect
	if ok, _, err := user32.NewProc("ClientToScreen").Call(game, uintptr(unsafe.Pointer(&origin))); ok == 0 {
		t.Fatal(err)
	}
	if ok, _, err := getClientRect.Call(game, uintptr(unsafe.Pointer(&bounds))); ok == 0 {
		t.Fatal(err)
	}
	for _, p := range []winPoint{{0, 0}, {134, 203}, {bounds.right - 1, bounds.bottom - 1}} {
		want := gameSlot{X: int(p.x), Y: int(p.y), W: int(bounds.right), H: int(bounds.bottom)}
		if got := slotAt(game, winPoint{origin.x + p.x, origin.y + p.y}); got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	}
	for _, p := range []winPoint{{-1, 0}, {0, -1}, {bounds.right, 10}, {10, bounds.bottom}} {
		if got := slotAt(game, winPoint{origin.x + p.x, origin.y + p.y}); got != (gameSlot{}) {
			t.Errorf("accepted non-client position %+v", p)
		}
	}
}
