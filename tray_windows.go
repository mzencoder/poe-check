package main

import (
	"os"
	"unicode/utf16"
	"unsafe"
)

const (
	wmTray    = 0x8004
	wmExit    = 0x8005
	wmRestore = 0x8006
	trayTimer = 6
)

// NOTIFYICONDATAW. Use the original callback protocol (ID in wParam,
// message in lParam) so the app also works with classic notification areas.
type notifyData struct {
	size                uint32
	window              uintptr
	id, flags, callback uint32
	icon                uintptr
	tip                 [128]uint16
	state, mask         uint32
	info                [256]uint16
	timeout             uint32
	title               [64]uint16
	infoFlags           uint32
	guid                [16]byte
	balloonIcon         uintptr
}

var (
	shellNotify     = systemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
	registerMessage = user32.NewProc("RegisterWindowMessageW")
	createMenu      = user32.NewProc("CreatePopupMenu")
	appendMenu      = user32.NewProc("AppendMenuW")
	destroyMenu     = user32.NewProc("DestroyMenu")
	trackMenu       = user32.NewProc("TrackPopupMenu")
	tray            struct {
		taskbar             uint32
		added, hidden, menu bool
		icon                uintptr
	}
)

func trayNotify(op uintptr) bool {
	d := notifyData{window: mainWindow, id: 1, flags: 7, callback: wmTray, icon: tray.icon}
	d.size = uint32(unsafe.Sizeof(d))
	tip := appTitle + " · " + screen.dpsLabel()
	if screen.updateReady {
		tip += " · Доступно обновление"
	}
	copy(d.tip[:], utf16.Encode([]rune(tip)))
	ok, _, _ := shellNotify.Call(op, uintptr(unsafe.Pointer(&d)))
	return ok != 0
}

func ensureTray() {
	if tray.added && trayNotify(1) {
		return
	}
	tray.added = trayNotify(0)
	if tray.added {
		killTimer.Call(mainWindow, trayTimer)
		return
	}
	// A missing Explorer must never strand a hidden application.
	if tray.hidden {
		restorePanel()
	}
	setTimer.Call(mainWindow, trayTimer, 15000, 0)
}

func startTray() {
	id, _, _ := registerMessage.Call(uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	tray.taskbar = uint32(id)
	ensureTray()
	if len(os.Args) == 2 && os.Args[1] == "--tray" && tray.added {
		tray.hidden = true
	} else {
		showWindow.Call(mainWindow, 5)
	}
}

func restorePanel() {
	tray.hidden = false
	showWindow.Call(mainWindow, 9)
	setForegroundWindow.Call(mainWindow)
	redrawMain()
}

func hidePanel() {
	closeOverlay()
	hovered, pressed = "", ""
	ensureTray()
	if !tray.added {
		showWindow.Call(mainWindow, 6)
		return
	}
	tray.hidden = true
	showWindow.Call(mainWindow, 0)
	applyWhenHidden()
}

func trayMenu() {
	if tray.menu {
		return
	}
	menu, _, _ := createMenu.Call()
	if menu == 0 {
		return
	}
	tray.menu = true
	defer func() { destroyMenu.Call(menu); tray.menu = false }()
	item := func(id uintptr, label string) { appendMenu.Call(menu, 0, id, uintptr(unsafe.Pointer(wide(label)))) }
	item(1, "Открыть Divine DPS")
	item(2, "Затраты")
	label := "Проверить обновления"
	if screen.updateReady {
		label = "Установить обновление"
	}
	if screen.portable && !screen.updateReady {
		label = "Установить Divine DPS…"
	}
	item(3, label)
	appendMenu.Call(menu, 0x800, 0, 0)
	item(4, "Выход")
	var pt winPoint
	getCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	setForegroundWindow.Call(mainWindow)
	id, _, _ := trackMenu.Call(menu, 0x102, uintptr(pt.x), uintptr(pt.y), 0, mainWindow, 0)
	postMessage.Call(mainWindow, 0, 0, 0)
	switch id {
	case 1:
		restorePanel()
	case 2:
		screen.settings = false
		screen.trackingPage = true
		restorePanel()
	case 3:
		restorePanel()
		if !screen.settings {
			act("settings")
		}
		perform("updates")
	case 4:
		postMessage.Call(mainWindow, wmExit, 0, 0)
	}
}
