package main

import (
	"syscall"
	"time"
	"unsafe"

	"github.com/mzencoder/poe-check/internal/market"
)

var (
	addClipboardListener    = user32.NewProc("AddClipboardFormatListener")
	removeClipboardListener = user32.NewProc("RemoveClipboardFormatListener")
	registerRawInput        = user32.NewProc("RegisterRawInputDevices")
	getRawInput             = user32.NewProc("GetRawInputData")
	getAsyncKeyState        = user32.NewProc("GetAsyncKeyState")
	getForegroundWindow     = user32.NewProc("GetForegroundWindow")
	getWindowText           = user32.NewProc("GetWindowTextW")
	getMessageTime          = user32.NewProc("GetMessageTime")
	peekMessage             = user32.NewProc("PeekMessageW")
	getWindowPID            = user32.NewProc("GetWindowThreadProcessId")
	getClipboardOwner       = user32.NewProc("GetClipboardOwner")
	getClipboardSequence    = user32.NewProc("GetClipboardSequenceNumber")
	openClipboard           = user32.NewProc("OpenClipboard")
	closeClipboard          = user32.NewProc("CloseClipboard")
	getClipboardData        = user32.NewProc("GetClipboardData")
	globalSize              = kernel32.NewProc("GlobalSize")
	globalLock              = kernel32.NewProc("GlobalLock")
	globalUnlock            = kernel32.NewProc("GlobalUnlock")
	moveMemory              = kernel32.NewProc("RtlMoveMemory")
	copyUnavailable         bool
)

func gameWindow() uintptr {
	hwnd, _, _ := getForegroundWindow.Call()
	if hwnd != 0 {
		var title [64]uint16
		getWindowText.Call(hwnd, uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
		if syscall.UTF16ToString(title[:]) == "Path of Exile 2" {
			return hwnd
		}
	}
	return 0
}

func keyHeld(key uintptr) bool {
	state, _, _ := getAsyncKeyState.Call(key)
	return state&0x8000 != 0
}

func startListening(hwnd uintptr) error {
	copyUnavailable = true
	// Raw Input observes physical presses without intercepting the game's
	// shortcuts. RegisterHotKey would take Ctrl+C away from the game.
	dev := struct {
		page, usage uint16
		flags       uint32
		target      uintptr
	}{1, 6, 0x100, hwnd} // keyboard, RIDEV_INPUTSINK
	if ok, _, err := registerRawInput.Call(uintptr(unsafe.Pointer(&dev)), 1, unsafe.Sizeof(dev)); ok == 0 {
		return err
	}
	if ok, _, err := addClipboardListener.Call(hwnd); ok == 0 {
		return err
	}
	copyUnavailable = false
	return nil
}

type copyEvent struct {
	window uintptr
	tick   uint32
}

type copyMode uint8

const (
	noCopy copyMode = iota
	dpsCopy
	craftCopy
)

type copyPress struct {
	copyEvent
	mode copyMode
	slot gameSlot
}

type copyListener struct {
	window             uintptr
	held               [4]bool // VK_LCONTROL, VK_RCONTROL, VK_LMENU, VK_RMENU
	cDown              bool
	deferred           bool
	press              copyPress
	change             copyEvent
	sequence, consumed uintptr
}

// Use the physical modifier transitions in queue order. Sampling Alt when the
// clipboard changes loses a quick release, or sees Alt from the next copy.
func (c *copyListener) key(event copyEvent, key, flags uint16) bool {
	down := flags&1 == 0     // RI_KEY_BREAK
	side := (flags >> 1) & 1 // RI_KEY_E0 distinguishes the right modifier
	switch key {
	case 0x11: // VK_CONTROL
		key = 0xA2 + side
	case 0x12: // VK_MENU
		key = 0xA4 + side
	}
	if key >= 0xA2 && key <= 0xA5 {
		c.held[key-0xA2] = down
		return false
	}
	if key != 'C' || c.cDown == down {
		return false
	}
	c.cDown = down
	if !down {
		return false
	}
	c.press = copyPress{}
	if c.held[0] || c.held[1] {
		c.press = copyPress{copyEvent: event, mode: dpsCopy}
		if c.held[2] || c.held[3] {
			c.press.mode = craftCopy
		}
		// Marking a stack can start tracking. Ordinary DPS checks only
		// need the C-down position when tracking is already active.
		return c.press.mode == craftCopy || craftWatch.enabled
	}
	return false
}

// A newer Ctrl+C may already be queued behind a posted clipboard notification.
// Let both queues drain before pairing the latest press with the latest copy.
func pendingCopyMessage() bool {
	var msg struct {
		window         uintptr
		id             uint32
		wparam, lparam uintptr
		tick           uint32
		point          winPoint
		private        uint32
	}
	for _, id := range [...]uintptr{wmInput, wmClipboardUpdate} {
		if ok, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&msg)), mainWindow, id, id, 0); ok != 0 { // PM_NOREMOVE
			return true
		}
	}
	return false
}

func (c *copyListener) focus(game uintptr) {
	if game != c.window {
		*c = copyListener{window: game, consumed: c.consumed}
		craftFocusChanged(game)
		if game != 0 {
			// A modifier may already be held when the game receives focus.
			for i := range c.held {
				c.held[i] = keyHeld(0xA2 + uintptr(i))
			}
		}
	}
}

// Posted clipboard notifications can arrive ahead of the raw input message.
// Pair the two by their queue timestamps, not dispatch order. Never read text
// just because the clipboard changed, or reuse a previous item's contents.
func (c *copyListener) event(msg uint32, param uintptr) {
	stamp, _, _ := getMessageTime.Call()
	game := gameWindow()
	c.focus(game)
	if game == 0 {
		return
	}
	event := copyEvent{game, uint32(stamp)}
	if msg == wmInput {
		var raw struct {
			header                     rawInputHeader
			code, flags, reserved, key uint16
			message, extra             uint32
			_                          [8]byte // room for the full RAWINPUT union
		}
		size := uint32(unsafe.Sizeof(raw))
		n, _, _ := getRawInput.Call(param, 0x10000003, uintptr(unsafe.Pointer(&raw)), uintptr(unsafe.Pointer(&size)), unsafe.Sizeof(raw.header))
		if uint32(n) != ^uint32(0) && raw.header.kind == 1 {
			if c.key(event, raw.key, raw.flags) {
				c.press.slot = slotAt(game, clickPosition())
			}
			craftKey(raw.key, raw.code, raw.flags)
		}
	} else {
		c.change = event
		c.sequence, _, _ = getClipboardSequence.Call()
	}
	c.finishCopy(game, false)
}

func (c *copyListener) finishCopy(game uintptr, beforeClick bool) {
	c.deferred = c.paired(game) && !beforeClick && pendingCopyMessage()
	slot := c.press.slot
	mode := c.consume(game, c.deferred)
	if mode == noCopy {
		return
	}
	if text := readClipboard(game, c.sequence); text != "" && gameWindow() == game {
		mode = checkMode(mode, screen.altCheck, text)
		if mode == noCopy {
			// Keep the tracking snapshot without opening a second DPS overlay.
			if craftWatch.enabled && evaluate(text).now.aps > 0 {
				onTrackedResult(text, slot)
				redrawMain()
			}
			return
		}
		if mode == craftCopy {
			wasEnabled, down, held := craftWatch.enabled, c.cDown, c.held
			if wasEnabled {
				cancelSelection()
			}
			onCraftClipboard(text, slot)
			if !wasEnabled && craftWatch.enabled && c.window == game {
				// Enabling the mouse subscription clears stale copy events.
				// Preserve this key's state until its physical release so
				// auto-repeat cannot bind the same stack twice.
				c.cDown, c.held = down, held
			}
		} else {
			onClipboard(text)
			if craftWatch.enabled {
				onTrackedResult(text, slot)
			}
		}
		showOverlay(game)
		redrawMain()
	}
}

// Unsigned subtraction accommodates GetMessageTime wrapping every 49 days.
func (c *copyListener) paired(game uintptr) bool {
	return game != 0 && c.press.window == game && c.change.window == game &&
		c.sequence != 0 && c.sequence != c.consumed && c.change.tick-c.press.tick <= 1000
}

// Clear both events before opening the clipboard, even if the read fails.
func (c *copyListener) consume(game uintptr, pending bool) copyMode {
	if pending || !c.paired(game) {
		return noCopy
	}
	mode := c.press.mode
	c.press, c.change = copyPress{}, copyEvent{}
	c.consumed = c.sequence
	return mode
}

// The optional game handle restricts an automatic read to a fresh copy from
// that game window. Explicit paste in the main window accepts any source.
func readClipboard(game, sequence uintptr) string {
	for attempt := 0; ; attempt++ {
		if ok, _, _ := openClipboard.Call(mainWindow); ok != 0 {
			break
		}
		if attempt == 4 {
			return ""
		}
		// Clipboard history may briefly hold the lock. Retry only the lock,
		// never the text read or the user's in-game copy.
		time.Sleep(10 * time.Millisecond)
	}
	defer closeClipboard.Call()
	if game != 0 {
		current, _, _ := getClipboardSequence.Call()
		if current != sequence || gameWindow() != game {
			return ""
		}
		if owner, _, _ := getClipboardOwner.Call(); owner != 0 && owner != game {
			var sourcePID, gamePID uint32
			getWindowPID.Call(owner, uintptr(unsafe.Pointer(&sourcePID)))
			getWindowPID.Call(game, uintptr(unsafe.Pointer(&gamePID)))
			if sourcePID == 0 || gamePID != sourcePID {
				return ""
			}
		}
	}
	handle, _, _ := getClipboardData.Call(13) // CF_UNICODETEXT
	if handle == 0 {
		return ""
	}
	size, _, _ := globalSize.Call(handle)
	if size < 2 || size > 256*1024 {
		return ""
	}
	data, _, _ := globalLock.Call(handle)
	if data == 0 {
		return ""
	}
	defer globalUnlock.Call(handle)
	buf := make([]uint16, size/2)
	moveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), data, uintptr(len(buf))*2)
	return syscall.UTF16ToString(buf)
}

func checkMode(mode copyMode, alt bool, text string) copyMode {
	if !alt || mode == noCopy {
		return mode
	}
	if mode == dpsCopy {
		return noCopy
	}
	if _, _, stack := market.ReadStack(text); stack {
		return craftCopy
	}
	return dpsCopy
}
