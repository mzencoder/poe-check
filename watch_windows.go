package main

import (
	"syscall"
	"unsafe"
)

const craftFocusTimer = 5

var (
	getClientRect   = user32.NewProc("GetClientRect")
	windowFromPoint = user32.NewProc("WindowFromPoint")
	isChild         = user32.NewProc("IsChild")
	craftFocusProc  = syscall.NewCallback(checkCraftFocus)
	craftWatch      struct {
		enabled, timer bool
		shift          [2]bool
		buttons        uint16
	}
)

// Register a single passive mouse destination. The overlay's own registration
// (or its polling fallback) resumes as soon as the user pauses the counter.
func watchCraftClicks(enabled bool) bool {
	if craftWatch.enabled == enabled {
		return true
	}
	if enabled {
		// Never count with a broken keyboard listener (no modifiers or Esc).
		if mainWindow == 0 || copyUnavailable || !watchMouse(mainWindow) {
			return false
		}
		craftWatch.enabled = true
		if overlayWindow != 0 && !listeningForClick {
			killTimer.Call(overlayWindow, mousePollTimer)
			heldMouseButtons = 0
			listeningForClick = true
		}
		// A copy from before opt-in must not create a new binding.
		listener = copyListener{consumed: listener.consumed}
		listener.focus(gameWindow())
		return true
	}
	if !watchMouse(0) {
		return false
	}
	cancelSelection()
	craftWatch.enabled = false
	craftWatch.shift = [2]bool{}
	craftWatch.buttons = 0
	listener = copyListener{consumed: listener.consumed}
	if overlayWindow != 0 {
		beginClickWatch(overlayWindow)
	}
	return true
}

// ScreenToClient uses signed virtual-desktop coordinates. Do not divide by
// the app's DPI scale. Marks and checks use the same physical client pixels.
func slotAt(game uintptr, point winPoint) gameSlot {
	if game == 0 {
		return gameSlot{}
	}
	var bounds winRect
	if ok, _, _ := getClientRect.Call(game, uintptr(unsafe.Pointer(&bounds))); ok == 0 {
		return gameSlot{}
	}
	if ok, _, _ := screenToClient.Call(game, uintptr(unsafe.Pointer(&point))); ok == 0 {
		return gameSlot{}
	}
	slot := gameSlot{X: int(point.x), Y: int(point.y), W: int(bounds.right), H: int(bounds.bottom)}
	if !slot.valid() {
		return gameSlot{}
	}
	return slot
}

// Reject an overlapping application even if it did not take focus. Our own
// result and celebration surfaces pass their clicks straight through.
func overGame(game uintptr, point winPoint) bool {
	if game == 0 {
		return false
	}
	// WindowFromPoint takes a POINT by value on Windows x64.
	packed := uint64(uint32(point.x)) | uint64(uint32(point.y))<<32
	hwnd, _, _ := windowFromPoint.Call(uintptr(packed))
	if hwnd == 0 {
		return false
	}
	if hwnd == game || hwnd == overlayWindow || hwnd == animation.hwnd {
		return true
	}
	child, _, _ := isChild.Call(game, hwnd)
	return child != 0
}

func stopCraftFocusTimer() {
	if craftWatch.timer {
		killTimer.Call(mainWindow, craftFocusTimer)
		craftWatch.timer = false
	}
}

func cancelSelection() {
	stopCraftFocusTimer()
	cancelCraftClick()
	if t := screen.tracker; t != nil {
		t.cancelMove()
	}
}

func craftNeedsFocus() bool {
	t := screen.tracker
	return t != nil && (t.selected != nil || t.moving())
}

// Keep checking focus during both Shift series and a pending item pickup.
// In particular, releasing the mouse at the pickup point leaves the item
// ready for placement by a second click.
func syncCraftFocusTimer() {
	if !craftNeedsFocus() {
		stopCraftFocusTimer()
	} else if !craftWatch.timer {
		timer, _, _ := setTimer.Call(mainWindow, craftFocusTimer, 100, craftFocusProc)
		craftWatch.timer = timer != 0
		if !craftWatch.timer {
			cancelSelection()
		}
	}
}

func craftFocusChanged(game uintptr) {
	if !craftWatch.enabled {
		return
	}
	cancelSelection()
	craftWatch.shift = [2]bool{}
	craftWatch.buttons = 0
	if game != 0 {
		craftWatch.shift = [2]bool{keyHeld(0xA0), keyHeld(0xA1)}
	}
}

// Catch focus changes even if the player switches applications without
// sending another keyboard or mouse event. This runs on the UI thread.
func checkCraftFocus(hwnd, msg, id, tick uintptr) uintptr {
	if craftWatch.timer && hwnd == mainWindow {
		if foreground, _, _ := getForegroundWindow.Call(); foreground != listener.window {
			listener.focus(0)
		} else if !craftNeedsFocus() {
			stopCraftFocusTimer()
		}
	}
	return 0
}

func craftKey(key, scan, flags uint16) {
	if !craftWatch.enabled {
		return
	}
	down := flags&1 == 0
	switch key {
	case 0x1B, 0x09: // Escape or Alt+Tab, even for a very short switch
		if down && (key == 0x1B || listener.held[2] || listener.held[3]) {
			cancelSelection()
		}
		return
	case 0x10: // RAWKEYBOARD usually reports VK_SHIFT for both keys.
		key = 0xA0
		if scan == 0x36 {
			key = 0xA1
		}
	case 0xA0, 0xA1:
	default:
		return
	}
	craftWatch.shift[key-0xA0] = down
	if !craftWatch.shift[0] && !craftWatch.shift[1] {
		cancelCraftClick()
		syncCraftFocusTimer()
	}
}

// Down and up occupy alternating bits in RAWMOUSE.usButtonFlags. A second
// down without a release must not debit a stack twice during a Shift series.
func freshMousePress(held *uint16, flags uint16) bool {
	down := flags & mouseDownMask
	fresh := down &^ *held
	*held = (*held | down) &^ ((flags >> 1) & mouseDownMask)
	return fresh != 0
}

type craftMouseAction uint8

const (
	mouseIgnore craftMouseAction = iota
	mouseCancel
	mouseLeft
	mouseRight
	mouseTransfer
	mouseDrop
)

func craftButton(flags uint16, physical bool, buttons *uint16, held [4]bool, moving bool) craftMouseAction {
	down := flags & mouseDownMask
	if !physical {
		if down != 0 {
			return mouseCancel
		}
		return mouseIgnore
	}
	wasLeft := *buttons&1 != 0
	fresh := freshMousePress(buttons, flags)
	if down == 0 {
		// Match a physical left-up to a press observed in the same game.
		// A repeated release must not move an item held for a second click.
		if flags&2 != 0 && wasLeft && moving {
			return mouseDrop
		}
		return mouseIgnore
	}
	if !fresh {
		return mouseIgnore
	}
	switch down {
	case 1:
		if held != [4]bool{} { // Ctrl or Alt quick transfer, not a craft
			return mouseTransfer
		}
		return mouseLeft
	case 4:
		if held == [4]bool{} {
			return mouseRight
		}
	}
	return mouseCancel
}

func craftMouseInput(flags uint16, physical bool, point winPoint) {
	game := gameWindow()
	listener.focus(game)
	t := screen.tracker
	if game == 0 || t == nil || !t.enabled {
		cancelSelection()
		return
	}
	action := craftButton(flags, physical, &craftWatch.buttons, listener.held, t.moving())
	if action == mouseIgnore {
		return
	}
	if action == mouseCancel || !overGame(game, point) {
		cancelSelection()
		return
	}
	slot := slotAt(game, point)
	if !slot.valid() {
		cancelSelection()
		return
	}
	switch action {
	case mouseTransfer:
		cancelSelection()
		t.forgetAt(slot)
	case mouseDrop:
		t.dropDragged(slot)
	case mouseLeft, mouseRight:
		onCraftClick(game, slot, action == mouseRight, craftWatch.shift[0] || craftWatch.shift[1])
	}
	syncCraftFocusTimer()
	if (action == mouseTransfer || action == mouseDrop) && screen.trackingPage {
		redrawMain()
	}
}

// The caller still sends WM_INPUT to DefWindowProc for Windows cleanup.
func craftRawInput(lparam uintptr) bool {
	if !craftWatch.enabled {
		return false
	}
	// RID_HEADER only. Let the keyboard listener check game focus before
	// retrieving any key payload.
	var header rawInputHeader
	size := uint32(unsafe.Sizeof(header))
	n, _, _ := getRawInput.Call(lparam, 0x10000005, uintptr(unsafe.Pointer(&header)), uintptr(unsafe.Pointer(&size)), unsafe.Sizeof(header))
	if n != unsafe.Sizeof(header) || header.kind != 0 {
		return false
	}
	flags := mouseButtons(lparam)
	down := flags&mouseDownMask != 0
	release := header.device != 0 && flags&2 != 0 && craftWatch.buttons&1 != 0 &&
		screen.tracker != nil && screen.tracker.moving()
	var point winPoint
	if down || release {
		point = clickPosition()
	}
	// A queued mouse packet can be the last WM_INPUT that deferred an
	// already matched manual copy. Mouse activity never initiates a read.
	if listener.deferred {
		game := gameWindow()
		listener.focus(game)
		// Commit an already matched earlier copy before the next physical
		// click. readClipboard still checks the exact sequence and owner.
		// Posted notifications from later than this press must still wait.
		stamp, _, _ := getMessageTime.Call()
		earlier := down && header.device != 0 && uint32(stamp)-listener.change.tick <= 1000
		listener.finishCopy(game, earlier)
	}
	if down {
		overlayMouseInput(flags, point)
	}
	if down || release {
		craftMouseInput(flags, header.device != 0, point)
	} else if header.device != 0 && flags != 0 {
		freshMousePress(&craftWatch.buttons, flags)
	}
	return true
}
