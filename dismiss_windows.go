package main

import "unsafe"

const (
	mousePollTimer = 3
	// Left, right, middle, X1, X2 down in RAWMOUSE.usButtonFlags.
	mouseDownMask = 0x0001 | 0x0004 | 0x0010 | 0x0040 | 0x0100
)

var (
	listeningForClick bool
	heldMouseButtons  uint16
	getMessagePos     = user32.NewProc("GetMessagePos")
)

func beginClickWatch(hwnd uintptr) {
	// Raw Input allows a single mouse target per process. While expense
	// tracking is enabled, the main window already forwards these presses.
	listeningForClick = craftWatch.enabled || watchMouse(hwnd)
	if !listeningForClick {
		// If Raw Input isn't available, look for new button presses only.
		// A button already down when the popup opens must not dismiss it.
		heldMouseButtons = currentMouseButtons()
		setTimer.Call(hwnd, mousePollTimer, 16, 0)
	}
}

func endClickWatch(hwnd uintptr) {
	if listeningForClick {
		if !craftWatch.enabled {
			watchMouse(0)
		}
		listeningForClick = false
	} else {
		killTimer.Call(hwnd, mousePollTimer)
		heldMouseButtons = 0
	}
}

func currentMouseButtons() uint16 {
	var buttons uint16
	for i, key := range [...]uintptr{1, 2, 4, 5, 6} { // VK_LBUTTON through VK_XBUTTON2, skipping VK_CANCEL
		if keyHeld(key) {
			buttons |= 1 << (2 * i)
		}
	}
	return buttons
}

func pollMouseClick() {
	buttons := currentMouseButtons()
	down := buttons &^ heldMouseButtons
	heldMouseButtons = buttons
	if down == 0 {
		return
	}
	var point winPoint
	if ok, _, _ := getCursorPos.Call(uintptr(unsafe.Pointer(&point))); ok != 0 {
		overlayMouseInput(down, point)
	}
}

// RIDEV_INPUTSINK leaves the game in the foreground and does not intercept
// its mouse events. No mouse target is needed when both features are off.
func watchMouse(target uintptr) bool {
	device := struct {
		page, usage uint16
		flags       uint32
		target      uintptr
	}{1, 2, 0x100, target}
	if target == 0 {
		device.flags = 1
	} // RIDEV_REMOVE requires a null target
	ok, _, _ := registerRawInput.Call(uintptr(unsafe.Pointer(&device)), 1, unsafe.Sizeof(device))
	return ok != 0
}

type rawInputHeader struct {
	kind, size    uint32
	device, param uintptr
}

func mouseButtons(param uintptr) uint16 {
	var raw struct {
		header                        rawInputHeader
		flags, padding, buttons, data uint16
		_                             [4]uint32
	}
	size := uint32(unsafe.Sizeof(raw))
	n, _, _ := getRawInput.Call(param, 0x10000003, uintptr(unsafe.Pointer(&raw)), uintptr(unsafe.Pointer(&size)), unsafe.Sizeof(raw.header))
	if uint32(n) != uint32(unsafe.Sizeof(raw)) || raw.header.kind != 0 {
		return 0
	}
	return raw.buttons
}

func clickPosition() winPoint {
	// Capture the queued click position, not where the cursor moved later.
	// Both axes are signed on a multi-monitor virtual desktop.
	packed, _, _ := getMessagePos.Call()
	return winPoint{int32(int16(packed)), int32(int16(packed >> 16))}
}

func overlayMouseInput(flags uint16, point winPoint) {
	if overlayWindow == 0 || flags&mouseDownMask == 0 {
		return
	}
	// GetWindowRect and the event position use the same screen coordinates
	// on our per-monitor DPI-aware thread. No logical pixel conversion here.
	var panel winRect
	if ok, _, _ := getWindowRect.Call(overlayWindow, uintptr(unsafe.Pointer(&panel))); ok == 0 {
		return
	}
	if point.x < panel.left || point.x >= panel.right || point.y < panel.top || point.y >= panel.bottom {
		closeOverlay()
	}
}
