package main

import (
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

const (
	appTitle      = "Divine DPS"
	panelClass    = "DivineDPS.Panel"
	wsPopup       = 0x80000000
	wsCaption     = 0x00C00000
	wsSysMenu     = 0x00080000
	wsMinimizeBox = 0x00020000
	exTopmost     = 0x00000008
	exTransparent = 0x00000020
	exToolWindow  = 0x00000080
	exAppWindow   = 0x00040000
	exLayered     = 0x00080000
	exNoActivate  = 0x08000000

	wmDestroy         = 0x0002
	wmSize            = 0x0005
	wmSetCursor       = 0x0020
	wmDisplayChange   = 0x007E
	wmNCCalcSize      = 0x0083
	wmNCHitTest       = 0x0084
	wmNCPaint         = 0x0085
	wmNCActivate      = 0x0086
	wmInput           = 0x00FF
	wmKeyDown         = 0x0100
	wmChar            = 0x0102
	wmTimer           = 0x0113
	wmMouseMove       = 0x0200
	wmLButtonDown     = 0x0201
	wmLButtonUp       = 0x0202
	wmCaptureChanged  = 0x0215
	wmMouseLeave      = 0x02A3
	wmDPIChanged      = 0x02E0
	wmClipboardUpdate = 0x031D
	wmReposition      = 0x8001 // WM_APP + 1
)

var (
	findWindow          = user32.NewProc("FindWindowW")
	setForegroundWindow = user32.NewProc("SetForegroundWindow")
	registerClass       = user32.NewProc("RegisterClassExW")
	createWindow        = user32.NewProc("CreateWindowExW")
	destroyWindow       = user32.NewProc("DestroyWindow")
	showWindow          = user32.NewProc("ShowWindow")
	isIconic            = user32.NewProc("IsIconic")
	loadIcon            = user32.NewProc("LoadIconW")
	loadCursor          = user32.NewProc("LoadCursorW")
	setCursor           = user32.NewProc("SetCursor")
	getMessage          = user32.NewProc("GetMessageW")
	translateMessage    = user32.NewProc("TranslateMessage")
	dispatchMessage     = user32.NewProc("DispatchMessageW")
	postMessage         = user32.NewProc("PostMessageW")
	postQuitMessage     = user32.NewProc("PostQuitMessage")
	defWindowProc       = user32.NewProc("DefWindowProcW")
	messageBox          = user32.NewProc("MessageBoxW")
	screenToClient      = user32.NewProc("ScreenToClient")
	trackMouseEvent     = user32.NewProc("TrackMouseEvent")
	setCapture          = user32.NewProc("SetCapture")
	releaseCapture      = user32.NewProc("ReleaseCapture")
	setTimer            = user32.NewProc("SetTimer")
	killTimer           = user32.NewProc("KillTimer")

	// All mutable UI state is confined to the thread running the message loop.
	mainWindow, overlayWindow uintptr
	mainScale                 = 1.0
	overlayScale              = 1.0
	wasMinimized              bool
	hovered, pressed          string
	listener                  copyListener
)

func wide(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func message(s string) {
	messageBox.Call(mainWindow, uintptr(unsafe.Pointer(wide(tr(s)))), uintptr(unsafe.Pointer(wide(appTitle))), 0x30)
}

func main() {
	runtime.LockOSThread()
	enableDPI()
	className, title := wide(panelClass), wide(appTitle)
	if existing, _, _ := findWindow.Call(uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title))); existing != 0 {
		showWindow.Call(existing, 9) // Also restore pre-tray versions.
		postMessage.Call(existing, wmRestore, 0, 0)
		setForegroundWindow.Call(existing)
		return
	}

	screen.appearance = loadAppearance()
	screen.threshold = loadThreshold()
	screen.ele = loadMode()
	screen.altCheck = loadCheckKey()
	act("settings")
	screen.tracker = loadTracker()
	if err := registerPanelClass(); err != nil {
		message(fmt.Sprint(tr("Не удалось зарегистрировать окно. "), err))
		return
	}
	instance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	mainWindow, _, _ = createWindow.Call(exAppWindow|exLayered, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)),
		wsPopup|wsCaption|wsSysMenu|wsMinimizeBox, 0, 0, mainWidth, panelHeight, 0, 0, instance, 0)
	if mainWindow == 0 {
		message("Не удалось создать окно приложения.")
		return
	}
	if err := placeMain(true); err != nil {
		message(fmt.Sprint(tr("Не удалось отобразить окно. "), err))
		return
	}
	startTray()
	if err := startListening(mainWindow); err != nil {
		message(fmt.Sprint(tr("Автоматический показ в игре недоступен. Вставьте предмет в это окно через Ctrl+V.\n\n"), err))
	}

	startUpdater()
	var msg struct {
		window         uintptr
		id             uint32
		wparam, lparam uintptr
		tick           uint32
		point          winPoint
		private        uint32
	}
	for {
		status, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(status) == 0 {
			finishUpdates()
			return
		}
		if int32(status) < 0 {
			return
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func registerPanelClass() error {
	className := wide(panelClass)
	instance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	icon, _, _ := loadIcon.Call(instance, 1)
	if icon == 0 {
		icon, _, _ = loadIcon.Call(0, 32512) // IDI_APPLICATION
	}
	// Ask Windows for the small variant of the embedded Divine Orb group.
	metrics := user32.NewProc("GetSystemMetrics")
	cx, _, _ := metrics.Call(49)
	cy, _, _ := metrics.Call(50)
	small, _, _ := user32.NewProc("LoadImageW").Call(instance, 1, 1, cx, cy, 0x8000)
	if small == 0 {
		small = icon
	}
	tray.icon = small
	arrow, _, _ := loadCursor.Call(0, 32512)
	class := struct {
		size, style                        uint32
		proc                               uintptr
		classExtra, windowExtra            int32
		instance, icon, cursor, background uintptr
		menu, name                         *uint16
		smallIcon                          uintptr
	}{proc: syscall.NewCallback(windowProc), instance: instance, icon: icon, cursor: arrow, name: className, smallIcon: small}
	class.size = uint32(unsafe.Sizeof(class))
	if ok, _, err := registerClass.Call(uintptr(unsafe.Pointer(&class))); ok == 0 {
		return err
	}
	return nil
}

// A result gets a fresh HWND on every copy. Only the settings window and
// keyboard listener outlive the check.
func newOverlay() uintptr {
	instance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	hwnd, _, _ := createWindow.Call(exLayered|exNoActivate|exTransparent|exToolWindow|exTopmost,
		uintptr(unsafe.Pointer(wide(panelClass))), 0, wsPopup, 0, 0, 1, 1, 0, 0, instance, 0)
	return hwnd
}

func placeMain(center bool) error {
	area, scale := panelArea(mainWindow)
	mainScale = scale
	frame := render(scale, false, hovered)
	pos := panelPosition(area, frame, true)
	var r winRect
	if ok, _, _ := getWindowRect.Call(mainWindow, uintptr(unsafe.Pointer(&r))); ok != 0 && !center {
		pos.x = max(area.left, min(r.left, area.right-int32(frame.Rect.Dx())))
		pos.y = max(area.top, min(r.top, area.bottom-int32(frame.Rect.Dy())))
	}
	return drawLayer(mainWindow, frame, &pos)
}

func redrawMain() {
	if minimized, _, _ := isIconic.Call(mainWindow); minimized == 0 {
		placeMain(false)
	}
}

func showOverlay(game uintptr) {
	next := newOverlay()
	if next == 0 {
		return
	}
	area, scale := panelArea(game)
	frame := render(scale, true, "")
	pos := panelPosition(area, frame, false)
	if err := drawLayer(next, frame, &pos); err != nil {
		destroyWindow.Call(next)
		return
	}
	// Keep the old result until the replacement has been copied and drawn.
	closeOverlay()
	overlayWindow = next
	overlayScale = scale
	beginClickWatch(overlayWindow)
	showWindow.Call(overlayWindow, 4) // SW_SHOWNOACTIVATE
	if !screen.bindingInfo {
		startCelebration(overlayWindow)
	}
}

func closeOverlay() {
	stopCelebration()
	if hwnd := overlayWindow; hwnd != 0 {
		overlayWindow = 0
		endClickWatch(hwnd)
		destroyWindow.Call(hwnd)
	}
}

func perform(action string) {
	newResult := action == "paste"
	if newResult || action == "settings" || action == "craft" {
		stopCelebration()
	}
	switch action {
	case "":
		return
	case "phys", "ele":
		stopCelebration()
		act(action)
		if err := saveMode(screen.ele); err != nil {
			message("Не удалось сохранить режим DPS.")
		}
		ensureTray()
		if overlayWindow != 0 {
			drawLayer(overlayWindow, render(overlayScale, true, ""), nil)
		}
	case "close":
		hidePanel()
		return
	case "quit":
		postMessage.Call(mainWindow, wmExit, 0, 0)
		return
	case "minimize":
		showWindow.Call(mainWindow, 6) // SW_MINIMIZE
		return
	case "paste":
		onClipboard(readClipboard(0, 0))
		act("calculator")
	case "play":
		playGrunt()
		return
	case "ru", "en", "dark", "light", "cap", "king", "biker", "classic", "cheery", "bass":
		next := screen.appearance
		switch action {
		case "ru", "en":
			next.English = action == "en"
		case "dark", "light":
			next.Light = action == "light"
		case "cap", "king", "biker":
			next.Pig = map[string]int{"cap": 0, "king": 1, "biker": 2}[action]
		case "classic", "cheery", "bass":
			next.Sound = map[string]int{"classic": 0, "cheery": 1, "bass": 2}[action]
		}
		if err := next.save(); err != nil {
			message(tr("Не удалось сохранить настройки."))
			return
		}
		screen.appearance = next
		ensureTray()
		if overlayWindow != 0 {
			drawLayer(overlayWindow, render(overlayScale, true, ""), nil)
		}
	case "craft", "settings", "calculator", "pig":
		act(action)
	case "plain", "alt":
		if err := saveCheckKey(action == "alt"); err != nil {
			message("Не удалось сохранить сочетание клавиш.")
			return
		}
		act(action)
	case "install":
		if screen.updateReady && updater.pending != nil {
			manualUpdate()
		}
		return
	case "updates":
		manualUpdate()
	case "save":
		v, ok := screen.edit.value()
		if !ok {
			return
		}
		if err := saveThreshold(v); err != nil {
			message(fmt.Sprint(tr("Не удалось сохранить порог свинки. "), err))
			return
		}
		screen.threshold, screen.editing = v, false
		screen.edit = editThreshold(v)
	default:
		if screen.trackingPage && !screen.settings && action != "settings" {
			trackerAction(action)
		} else {
			act(action)
		}
	}
	redrawMain()
	if newResult {
		startCelebration(mainWindow)
	}
}

func mousePoint(param uintptr, screen bool) (int, int) {
	point := winPoint{int32(int16(param)), int32(int16(param >> 16))}
	if screen {
		screenToClient.Call(mainWindow, uintptr(unsafe.Pointer(&point)))
	}
	return int(float64(point.x) / mainScale), int(float64(point.y) / mainScale)
}

func updateHover(next string) {
	if next != hovered {
		hovered = next
		redrawMain()
	}
}

func windowProc(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
	// Keep the native system menu, taskbar entry and drag behavior, but draw
	// the entire surface ourselves, including the title bar and its buttons.
	switch msg {
	case wmNCCalcSize, wmNCPaint:
		return 0
	case wmNCActivate:
		return 1
	}
	if (hwnd == overlayWindow || hwnd == animation.hwnd) && msg == wmNCHitTest {
		return ^uintptr(0) // HTTRANSPARENT
	}
	if hwnd == overlayWindow {
		switch msg {
		case wmInput:
			flags := mouseButtons(lparam)
			if flags&mouseDownMask == 0 {
				break
			}
			point := clickPosition()
			// Windows must finish its input cleanup before the HWND goes away.
			result, _, _ := defWindowProc.Call(hwnd, uintptr(msg), wparam, lparam)
			overlayMouseInput(flags, point)
			return result
		case wmTimer:
			if wparam == mousePollTimer && !listeningForClick {
				pollMouseClick()
			}
			return 0
		case 0x0010: // WM_CLOSE
			closeOverlay()
			return 0
		}
	}
	if hwnd == mainWindow {
		if msg != 0 && msg == tray.taskbar {
			tray.added = false
			ensureTray()
			return 0
		}
		switch msg {
		case wmRestore:
			restorePanel()
			return 0
		case wmTray:
			if wparam == 1 {
				switch lparam {
				case wmLButtonUp, 0x203:
					restorePanel()
				case 0x205:
					trayMenu()
				}
			}
			return 0
		case 0x0010:
			hidePanel()
			return 0
		case wmExit:
			destroyWindow.Call(hwnd)
			return 0
		case wmDestroy:
			if tray.added {
				trayNotify(2)
				tray.added = false
			}
			killTimer.Call(hwnd, trayTimer)
			watchCraftClicks(false)
			closeOverlay()
			removeClipboardListener.Call(hwnd)
			postQuitMessage.Call(0)
			return 0
		case wmNCHitTest:
			x, y := mousePoint(lparam, true)
			if y >= 0 && y < 50 && hitTest(x, y) == "" {
				return 2 // HTCAPTION
			}
			return 1 // HTCLIENT
		case wmMouseMove:
			track := struct {
				size, flags uint32
				window      uintptr
				hoverTime   uint32
			}{flags: 2, window: hwnd} // TME_LEAVE
			track.size = uint32(unsafe.Sizeof(track))
			trackMouseEvent.Call(uintptr(unsafe.Pointer(&track)))
			updateHover(hitTest(mousePoint(lparam, false)))
		case wmMouseLeave:
			updateHover("")
		case wmSetCursor:
			if uint16(lparam) == 1 && hovered != "" {
				hand, _, _ := loadCursor.Call(0, 32649) // IDC_HAND
				setCursor.Call(hand)
				return 1
			}
		case wmLButtonDown:
			pressed = hitTest(mousePoint(lparam, false))
			if pressed != "" {
				setCapture.Call(hwnd)
			}
			return 0
		case wmLButtonUp:
			action := pressed
			releaseCapture.Call()
			if action == hitTest(mousePoint(lparam, false)) {
				perform(action)
			}
			return 0
		case wmCaptureChanged:
			pressed = ""
		case 0x0302: // WM_PASTE
			if !screen.trackingPage && !screen.editing {
				perform("paste")
			}
			return 0
		case wmKeyDown:
			if screen.settings && screen.editing && !screen.trackingPage {
				switch wparam {
				case 0x0D:
					perform("save")
				case 0x1B:
					perform("cancel")
				case 0x26:
					perform("raise")
				case 0x28:
					perform("lower")
				case 0x2E: // Delete
					screen.edit.text = ""
					redrawMain()
				}
				return 0
			}
			if screen.trackingPage {
				t := screen.tracker
				switch wparam {
				case 0x1B:
					if t.page == "" {
						perform("back")
					} else {
						perform("return")
					}
				case 0x0D:
					if t.editing() && lparam&(1<<30) == 0 {
						perform("commit")
					}
				case 9:
					t.nextField()
					redrawMain()
				case 'V':
					if keyHeld(0x11) && lparam&(1<<30) == 0 {
						perform("pasteField")
					}
				}
				return 0
			}
			if wparam == 'V' && lparam&(1<<30) == 0 && keyHeld(0x11) {
				perform("paste")
				return 0
			}
		case wmChar:
			if screen.settings && screen.editing && !screen.trackingPage {
				screen.edit.input(rune(wparam))
				redrawMain()
				return 0
			}
			if screen.trackingPage {
				screen.tracker.input(rune(wparam))
				redrawMain()
				return 0
			}
		case wmInput, wmClipboardUpdate:
			if msg != wmInput || !craftRawInput(lparam) {
				listener.event(msg, lparam)
			}
			// WM_INPUT must also reach DefWindowProc for cleanup.
		case wmMarket:
			select {
			case result := <-marketResult:
				screen.tracker.receive(result, time.Now())
				refreshReceipt()
				redrawMain()
			default:
			}
			return 0
		case wmUpdateResult:
			receiveUpdate()
			applyWhenHidden()
			return 0
		case wmTimer:
			if wparam == trayTimer {
				ensureTray()
				return 0
			}
			if wparam == applyTimer {
				applyWhenHidden()
				return 0
			}
			if wparam == updateTimer {
				applyWhenHidden()
				checkUpdate()
				return 0
			}
			if wparam == celebrationTimer {
				paintCelebration()
				return 0
			}
		case wmDPIChanged, wmDisplayChange:
			postMessage.Call(hwnd, wmReposition, 0, 0)
			return 0
		case wmReposition:
			if minimized, _, _ := isIconic.Call(hwnd); minimized == 0 {
				placeMain(false)
			}
			return 0
		case wmSize:
			// UpdateLayeredWindow itself can send WM_SIZE. Only refresh
			// after restoring, never from inside an ongoing surface update.
			if wparam == 1 { // SIZE_MINIMIZED
				stopCelebration()
				hovered = ""
				wasMinimized = true
			} else if wasMinimized {
				wasMinimized = false
				postMessage.Call(hwnd, wmReposition, 0, 0)
			}
		}
	}
	result, _, _ := defWindowProc.Call(hwnd, uintptr(msg), wparam, lparam)
	return result
}
