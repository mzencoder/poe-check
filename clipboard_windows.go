package main

import (
	"syscall"
	"time"
	"unsafe"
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
	return nil
}

type copyEvent struct {
	window uintptr
	tick   uint32
}

type copyListener struct {
	cDown         bool
	press, change copyEvent
	sequence      uintptr
}

// Posted clipboard notifications can arrive ahead of the raw input message.
// Pair the two by their queue timestamps, not dispatch order. Never read text
// just because the clipboard changed, or reuse a previous item's contents.
func (c *copyListener) event(msg uint32, param uintptr) {
	stamp, _, _ := getMessageTime.Call()
	game := gameWindow()
	if game == 0 {
		*c = copyListener{}
		return
	}
	event := copyEvent{game, uint32(stamp)}
	if msg == wmInput {
		var raw struct {
			header struct {
				kind, size    uint32
				device, param uintptr
			}
			code, flags, reserved, key uint16
			message, extra             uint32
			_                          [8]byte // room for the full RAWINPUT union
		}
		size := uint32(unsafe.Sizeof(raw))
		n, _, _ := getRawInput.Call(param, 0x10000003, uintptr(unsafe.Pointer(&raw)), uintptr(unsafe.Pointer(&size)), unsafe.Sizeof(raw.header))
		if uint32(n) == ^uint32(0) || raw.header.kind != 1 || raw.key != 'C' {
			return
		}
		wasDown := c.cDown
		c.cDown = raw.flags&1 == 0                 // RI_KEY_BREAK
		if wasDown || !c.cDown || !keyHeld(0x11) { // VK_CONTROL, with or without Alt
			return
		}
		c.press = event
		closeOverlay()
	} else {
		c.change = event
		c.sequence, _, _ = getClipboardSequence.Call()
	}
	if !c.consume(game) {
		return
	}
	if text := readClipboard(game, c.sequence); text != "" && gameWindow() == game {
		onClipboard(text)
		showOverlay(game)
		redrawMain()
	}
}

// Unsigned subtraction accommodates GetMessageTime wrapping every 49 days.
// Clear both events before opening the clipboard, even if the read fails.
func (c *copyListener) consume(game uintptr) bool {
	if game == 0 || c.press.window != game || c.change.window != game || c.change.tick-c.press.tick > 1000 {
		return false
	}
	c.press, c.change = copyEvent{}, copyEvent{}
	return true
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
