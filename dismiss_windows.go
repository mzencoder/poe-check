package main

import "unsafe"

var listeningForClick bool

// Register only for the lifetime of the click-through result. RIDEV_INPUTSINK
// leaves the game in the foreground and does not intercept its mouse events.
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

func mouseButtons(param uintptr) uint16 {
	var raw struct {
		header struct {
			kind, size    uint32
			device, param uintptr
		}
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

func overlayMouseInput(flags uint16) {
	// Left, right, middle, X1 and X2 down. Movement, scrolling and releases
	// must not dismiss a result while the user is reading it.
	const down = 0x0001 | 0x0004 | 0x0010 | 0x0040 | 0x0100
	if overlayWindow != 0 && flags&down != 0 {
		closeOverlay()
	}
}
