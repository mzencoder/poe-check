package main

import (
	"context"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

const testOverlayStyle = exLayered | exTransparent | exToolWindow | exTopmost | exNoActivate

// Exercise the release executable only on a disposable CI runner. Send window
// messages directly to our own child process. No real keyboard, mouse, game,
// foreground access or screenshot of the desktop is required.
func TestWindowsUI(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") != "true" || os.Getenv("POECHECK_UI_TEST") != "1" {
		t.Skip("opt-in Windows CI smoke test")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	enableDPI()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, `dist\DivineDPS.exe`)
	dir := t.TempDir()
	cmd.Env = append(os.Environ(), "APPDATA="+dir, "DIVINEDPS_NO_UPDATE=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	findChild := func(title string) uintptr {
		class := wide(panelClass)
		hwnd, _, _ := findWindow.Call(uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(wide(title))))
		var pid uint32
		getWindowPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if int(pid) != cmd.Process.Pid {
			return 0
		}
		return hwnd
	}
	visible := user32.NewProc("IsWindowVisible")
	var panel uintptr
	for {
		panel = findChild(appTitle)
		shown, _, _ := visible.Call(panel)
		if panel != 0 && shown != 0 {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("app exited during startup: %v", err)
		case <-ctx.Done():
			t.Fatalf("startup timed out, main=%#x", panel)
		case <-time.After(50 * time.Millisecond):
		}
	}

	send := func(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
		t.Helper()
		var result uintptr
		ok, _, err := user32.NewProc("SendMessageTimeoutW").Call(hwnd, uintptr(msg), wparam, lparam,
			2, 2000, uintptr(unsafe.Pointer(&result))) // SMTO_ABORTIFHUNG
		if ok == 0 {
			t.Fatalf("window %#x message %#x failed: %v", hwnd, msg, err)
		}
		return result
	}
	if overlay := findChild(""); overlay != 0 {
		t.Fatalf("overlay %#x created before the first copy", overlay)
	}
	var bounds winRect
	if ok, _, _ := getWindowRect.Call(panel, uintptr(unsafe.Pointer(&bounds))); ok == 0 || bounds.right <= bounds.left || bounds.bottom <= bounds.top {
		t.Fatalf("invalid main window bounds: %+v", bounds)
	}
	screen.settings = true
	defer func() { screen.settings = false }()
	pack := func(x, y int32) uintptr { return uintptr(uint16(x)) | uintptr(uint16(y))<<16 }
	if send(panel, wmNCHitTest, 0, pack(bounds.left+60, bounds.top+10)) != 2 {
		t.Fatal("main window is not draggable")
	}
	sendClick := func(x, y int) {
		point := pack(int32(x)*(bounds.right-bounds.left)/mainWidth, int32(y)*(bounds.right-bounds.left)/mainWidth)
		send(panel, wmMouseMove, 0, point)
		send(panel, wmLButtonDown, 1, point)
		send(panel, wmLButtonUp, 0, point)
	}
	click := func(action string, x, y int) {
		t.Helper()
		if hitTest(x, y) != action {
			t.Fatalf("missing %s button at %d,%d", action, x, y)
		}
		sendClick(x, y)
	}
	for _, nav := range []struct {
		id string
		y  int
	}{{"craft", 198}, {"calculator", 149}, {"settings", 100}} {
		click(nav.id, 90, nav.y)
		var actual winRect
		if ok, _, _ := getWindowRect.Call(panel, uintptr(unsafe.Pointer(&actual))); ok == 0 || actual != bounds {
			t.Fatalf("window changed on %s: %+v", nav.id, actual)
		}
	}
	click("alt", sidebarWidth+352, 97)
	if b, e := os.ReadFile(filepath.Join(dir, "DivineDPS", "check-key.txt")); e != nil || string(b) != "ctrl-alt-c" {
		t.Fatal("hotkey preference", e)
	}
	click("plain", sidebarWidth+230, 97)
	click("ele", sidebarWidth+350, 183)
	modePath := filepath.Join(dir, "DivineDPS", "damage-mode.txt")
	if b, e := os.ReadFile(modePath); e != nil || string(b) != "elemental" {
		t.Fatal("elemental preference", e)
	}
	click("phys", sidebarWidth+240, 183)
	if b, e := os.ReadFile(modePath); e != nil || string(b) != "physical" {
		t.Fatal("physical preference", e)
	}
	// Smoke-test the native clipboard and the exact layered rendering path on
	// a hidden surrogate. CI workers need not have an interactive input desktop.
	fake, _, err := createWindow.Call(testOverlayStyle, uintptr(unsafe.Pointer(wide("STATIC"))),
		uintptr(unsafe.Pointer(wide("Divine DPS test surface"))), wsPopup, 0, 0, 1, 1, 0, 0, 0, 0)
	if fake == 0 {
		t.Fatal(err)
	}
	defer destroyWindow.Call(fake)
	saveThreshold := func(value string) {
		t.Helper()
		click("pig", 78, 247)
		sendClick(sidebarWidth+295, 275)
		for _, digit := range value {
			send(panel, 0x0102, uintptr(digit), 1) // WM_CHAR replaces the selected threshold
		}
		sendClick(sidebarWidth+360, 325) // Save is on the child's settings page only.
		data, err := os.ReadFile(filepath.Join(dir, "DivineDPS", "threshold.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(string(data)); got != value {
			t.Fatalf("saved threshold %q, want %q", got, value)
		}
	}
	text := sample(t, "tempest-thirst")
	if putTestItem(t, fake, text) {
		if copied := readClipboard(0, 0); copied != text {
			t.Fatal("clipboard round-trip did not preserve the sample")
		}
		send(panel, 0x0302, 0, 0)
		before := bounds
		if ok, _, _ := getWindowRect.Call(panel, uintptr(unsafe.Pointer(&bounds))); ok == 0 || bounds != before {
			t.Fatal("window resized after paste")
		}
		onClipboard(text)
		paste := func(raw string) {
			t.Helper()
			if !putTestItem(t, fake, raw) {
				t.Fatal("lost test clipboard")
			}
			send(panel, 0x0302, 0, 0)
		}
		paste(demoItem)
		if findChild(celebrationTitle) != 0 {
			t.Fatal("unexpected celebration for the ordinary example")
		}
		paste(highDPSItem)
		effect := findChild(celebrationTitle)
		if shown, _, _ := visible.Call(effect); effect == 0 || shown == 0 {
			t.Fatal("celebration didn't appear for the high DPS example")
		}
		if int32(send(effect, wmNCHitTest, 0, 0)) != -1 {
			t.Fatal("celebration intercepts mouse input")
		}
		var effectBounds winRect
		work, _ := panelArea(panel)
		if ok, _, _ := getWindowRect.Call(effect, uintptr(unsafe.Pointer(&effectBounds))); ok == 0 ||
			effectBounds.top < work.top || effectBounds.bottom <= effectBounds.top ||
			effectBounds.bottom > bounds.top+(bounds.bottom-bounds.top)*100/panelHeight ||
			effectBounds.left+effectBounds.right < bounds.left+bounds.right-1 ||
			effectBounds.left+effectBounds.right > bounds.left+bounds.right+1 {
			t.Fatalf("misplaced celebration %+v for panel %+v", effectBounds, bounds)
		}
		paste(demoItem)
		if findChild(celebrationTitle) != 0 {
			t.Fatal("celebration survived the next result")
		}
		paste(highDPSItem)
		if findChild(celebrationTitle) == 0 {
			t.Fatal("celebration did not restart")
		}
		deadline := time.Now().Add(5 * time.Second)
		for findChild(celebrationTitle) != 0 {
			if time.Now().After(deadline) {
				t.Fatal("celebration did not finish")
			}
			time.Sleep(50 * time.Millisecond)
		}

		saveThreshold("480")
		paste(demoItem)
		if shown, _, _ := visible.Call(findChild(celebrationTitle)); shown == 0 {
			t.Fatal("485.93 DPS did not trigger a celebration at 480")
		}
		saveThreshold("2000")
		for _, item := range []string{highDPSItem, demoItem} {
			paste(item)
			dps := display(evaluate(item).physicalAt20().now)
			if findChild(celebrationTitle) != 0 {
				t.Fatalf("%s DPS triggered a celebration below 2000", dps)
			}
		}

	} else {
		saveThreshold("480")
		saveThreshold("2000")
	}
	onClipboard(text)
	area, scale := panelArea(fake)
	frame := render(scale, true, "")
	pos := panelPosition(area, frame, false)
	if err := drawLayer(fake, frame, &pos); err != nil {
		t.Fatal(err)
	}
	var overlayBounds winRect
	if ok, _, _ := getWindowRect.Call(fake, uintptr(unsafe.Pointer(&overlayBounds))); ok == 0 ||
		int(overlayBounds.right-overlayBounds.left) != frame.Rect.Dx() || int(overlayBounds.bottom-overlayBounds.top) != frame.Rect.Dy() {
		t.Fatalf("invalid overlay bounds: %+v", overlayBounds)
	}
	// Shell-less Windows runners fall back to minimizing the window.
	for _, closeWindow := range []func(){
		func() { click("close", sidebarWidth+405, 25) },
		func() { send(panel, 0x0010, 0, 0) },
	} {
		closeWindow()
		if findChild(appTitle) != panel {
			t.Fatal("close destroyed the running listener")
		}
		shown, _, _ := visible.Call(panel)
		mini, _, _ := isIconic.Call(panel)
		if shown != 0 && mini == 0 {
			t.Fatal("close neither hid nor minimized the window")
		}
		t.Logf("closed to tray=%v, minimized fallback=%v", shown == 0, mini != 0)
		send(panel, wmTray, 1, wmLButtonUp)
		if shown, _, _ := visible.Call(panel); shown == 0 {
			t.Fatal("tray click failed to restore app")
		}
	}
	postMessage.Call(panel, wmExit, 0, 0)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("app failed to close")
	}
}

// Exercise the real popup and its input handler on one thread. Keep both
// windows hidden and pass RAWMOUSE flags directly. Only opt-in CI runners
// also check the lifetime of the Win32 mouse subscription.
func TestOverlayClickDismissal(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := registerPanelClass(); err != nil {
		t.Fatal(err)
	}
	instance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	defer func() {
		if ok, _, err := user32.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(wide(panelClass))), instance); ok == 0 {
			t.Errorf("unregister panel class: %v", err)
		}
	}()
	dummy, _, err := createWindow.Call(exToolWindow|exNoActivate, uintptr(unsafe.Pointer(wide("STATIC"))),
		0, wsPopup, 0, 0, 1, 1, 0, 0, 0, 0)
	if dummy == 0 {
		t.Fatal(err)
	}
	defer destroyWindow.Call(dummy)
	oldMain, oldOverlay, oldAnimation := mainWindow, overlayWindow, animation
	oldListening, oldButtons := listeningForClick, heldMouseButtons
	oldListener := listener
	checkRegistration := os.Getenv("GITHUB_ACTIONS") == "true" && os.Getenv("POECHECK_UI_TEST") == "1"
	mainWindow, overlayWindow = dummy, 0
	listeningForClick = false
	animation.hwnd, animation.owner = 0, 0
	defer func() {
		watchCraftClicks(false)
		closeOverlay()
		listener = oldListener
		listeningForClick, heldMouseButtons = oldListening, oldButtons
		mainWindow, overlayWindow, animation = oldMain, oldOverlay, oldAnimation
	}()
	isWindow := user32.NewProc("IsWindow")
	getStyle := user32.NewProc("GetWindowLongW")
	send := user32.NewProc("SendMessageW")
	// A 150% panel on a secondary display left of and above the primary.
	frame := image.NewRGBA(image.Rect(0, 0, panelWidth*3/2, panelHeight*3/2))
	pos := winPoint{-880, -920}
	// Left, right, middle, X1, X2, and left-down alongside right-up.
	for i, down := range []uint16{0x01, 0x04, 0x10, 0x40, 0x100, 0x09} {
		overlayWindow = newOverlay()
		hwnd := overlayWindow
		if alive, _, _ := isWindow.Call(hwnd); alive == 0 {
			t.Fatalf("failed to create overlay for button flags %#x", down)
		}
		style, _, _ := getStyle.Call(hwnd, ^uintptr(19)) // GWL_EXSTYLE
		hit, _, _ := send.Call(hwnd, wmNCHitTest, 0, 0)
		if style&testOverlayStyle != testOverlayStyle || int32(hit) != -1 {
			t.Fatalf("overlay is not a passive topmost window: style=%#x hit=%d", style, int32(hit))
		}
		if err := drawLayer(hwnd, frame, &pos); err != nil {
			t.Fatal(err)
		}
		var r winRect
		if ok, _, err := getWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
			t.Fatal(err)
		}
		inside := []winPoint{{r.left, r.top}, {r.right - 1, r.bottom - 1}, {(r.left + r.right) / 2, (r.top + r.bottom) / 2}}
		outside := []winPoint{{r.left - 1, r.top}, {r.right, r.top}, {r.left, r.top - 1}, {r.left, r.bottom}}
		point := outside[i%len(outside)]
		if checkRegistration {
			beginClickWatch(hwnd)
			if !listeningForClick || !mouseRegisteredFor(t, hwnd) {
				t.Fatal("mouse registration failed")
			}
			if i == 0 {
				listener = copyListener{consumed: 21, sequence: 22, press: copyPress{mode: craftCopy}, deferred: true}
				if !watchCraftClicks(true) || !mouseRegisteredFor(t, mainWindow) || mouseRegisteredFor(t, hwnd) {
					t.Fatal("counter did not take over the overlay's mouse subscription")
				}
				if listener.press != (copyPress{}) || listener.deferred || listener.consumed != 21 {
					t.Fatal("pre-existing shortcut survived opt-in")
				}
				if !watchCraftClicks(false) || !mouseRegisteredFor(t, hwnd) || mouseRegisteredFor(t, mainWindow) {
					t.Fatal("pausing the counter did not restore the overlay's subscription")
				}
			}
		}
		send.Call(hwnd, 0x0008, 0, 0)         // WM_KILLFOCUS
		windowProc(mainWindow, wmTimer, 1, 0) // legacy expiry timer
		for _, p := range inside {
			overlayMouseInput(down, p)
			if alive, _, _ := isWindow.Call(hwnd); alive == 0 || overlayWindow != hwnd {
				t.Fatalf("inside press at %+v dismissed panel %+v", p, r)
			}
		}
		// Movement, vertical/horizontal wheel and each button release.
		for _, flags := range []uint16{0, 0x400, 0x800, 0x02, 0x08, 0x20, 0x80, 0x200} {
			overlayMouseInput(flags, point)
			if alive, _, _ := isWindow.Call(hwnd); alive == 0 || overlayWindow != hwnd {
				t.Fatalf("non-click flags %#x dismissed the overlay", flags)
			}
		}
		overlayMouseInput(down, point)
		if alive, _, _ := isWindow.Call(hwnd); alive != 0 || overlayWindow != 0 {
			t.Fatalf("outside click %#x at %+v left the overlay alive or its state uncleared", down, point)
		}
		if checkRegistration && (listeningForClick || mouseRegisteredFor(t, hwnd)) {
			t.Fatal("mouse subscription survived overlay dismissal")
		}
	}
	if checkRegistration {
		if !watchCraftClicks(true) || !mouseRegisteredFor(t, mainWindow) {
			t.Fatal("counter failed to start without an overlay")
		}
		overlayWindow = newOverlay()
		if overlayWindow == 0 {
			t.Fatal("failed to create overlay")
		}
		beginClickWatch(overlayWindow)
		if !mouseRegisteredFor(t, mainWindow) {
			t.Fatal("opening an overlay displaced the counter")
		}
		closeOverlay()
		if !mouseRegisteredFor(t, mainWindow) {
			t.Fatal("closing an overlay disabled the counter")
		}
		if !watchCraftClicks(false) || mouseRegisteredFor(t, mainWindow) {
			t.Fatal("counter subscription survived pause")
		}
	}
}

func mouseRegisteredFor(t *testing.T, hwnd uintptr) bool {
	t.Helper()
	var devices [16]struct {
		page, usage uint16
		flags       uint32
		target      uintptr
	}
	count := uint32(len(devices))
	n, _, err := user32.NewProc("GetRegisteredRawInputDevices").Call(
		uintptr(unsafe.Pointer(&devices[0])), uintptr(unsafe.Pointer(&count)), unsafe.Sizeof(devices[0]))
	if n > uintptr(len(devices)) {
		t.Fatalf("enumerate raw input registrations: %v", err)
	}
	for _, device := range devices[:n] {
		if device.page == 1 && device.usage == 2 && device.target == hwnd {
			return true
		}
	}
	return false
}

// Never overwrite existing clipboard contents, even on a CI worker.
func putTestItem(t *testing.T, owner uintptr, text string) bool {
	t.Helper()
	if ok, _, _ := openClipboard.Call(owner); ok == 0 {
		t.Log("clipboard unavailable, skipping paste")
		return false
	}
	defer closeClipboard.Call()
	currentOwner, _, _ := getClipboardOwner.Call()
	if count, _, _ := user32.NewProc("CountClipboardFormats").Call(); count != 0 && currentOwner != owner {
		t.Log("clipboard in use, skipping paste")
		return false
	}
	if ok, _, err := user32.NewProc("EmptyClipboard").Call(); ok == 0 {
		t.Fatal(err)
	}
	buf, err := syscall.UTF16FromString(text)
	if err != nil {
		t.Fatal(err)
	}
	size := uintptr(len(buf)) * 2
	handle, _, err := kernel32.NewProc("GlobalAlloc").Call(2, size) // GMEM_MOVEABLE
	if handle == 0 {
		t.Fatal(err)
	}
	dst, _, err := globalLock.Call(handle)
	if dst == 0 {
		kernel32.NewProc("GlobalFree").Call(handle)
		t.Fatal(err)
	}
	moveMemory.Call(dst, uintptr(unsafe.Pointer(&buf[0])), size)
	globalUnlock.Call(handle)
	if ok, _, err := user32.NewProc("SetClipboardData").Call(13, handle); ok == 0 {
		kernel32.NewProc("GlobalFree").Call(handle)
		t.Fatal(err)
	}
	return true // system owns the handle
}

func TestManualCopyGate(t *testing.T) {
	for _, test := range []struct {
		label         string
		press, change copyEvent
		want          bool
	}{
		{"no press", copyEvent{}, copyEvent{1, 100}, false},
		{"no change", copyEvent{1, 100}, copyEvent{}, false},
		{"other window", copyEvent{1, 100}, copyEvent{2, 110}, false},
		{"stale copy", copyEvent{1, 100}, copyEvent{1, 99}, false},
		{"late update", copyEvent{1, 100}, copyEvent{1, 1101}, false},
		{"same tick", copyEvent{1, 100}, copyEvent{1, 100}, true},
		{"new item", copyEvent{1, 100}, copyEvent{1, 250}, true},
		{"clock wrapped", copyEvent{1, ^uint32(1)}, copyEvent{1, 3}, true},
	} {
		t.Run(test.label, func(t *testing.T) {
			c := copyListener{change: test.change, press: copyPress{copyEvent: test.press, mode: dpsCopy}, sequence: 1}
			if (c.consume(1, false) == dpsCopy) != test.want || c.consume(1, false) != noCopy {
				t.Error("wrong number of allowed reads")
			}
		})
	}
}

func TestCopyShortcutMode(t *testing.T) {
	const ctrl, alt, release, right = 0x11, 0x12, 1, 2
	for _, tc := range []struct {
		name                               string
		craft, tracking, notificationFirst bool
		want                               copyMode
	}{
		{"ordinary", false, false, false, dpsCopy},
		{"ordinary clipboard first", false, false, true, dpsCopy},
		{"tracked result", false, true, false, dpsCopy},
		{"tracked result clipboard first", false, true, true, dpsCopy},
		{"craft", true, false, false, craftCopy},
		{"craft clipboard first", true, false, true, craftCopy},
		{"craft while tracking", true, true, false, craftCopy},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := craftWatch.enabled
			craftWatch.enabled = tc.tracking
			defer func() { craftWatch.enabled = old }()
			var c copyListener
			if tc.notificationFirst {
				c.change, c.sequence = copyEvent{1, 110}, 21
				if c.consume(1, false) != noCopy {
					t.Fatal("clipboard notification alone triggered a read")
				}
			}
			c.key(copyEvent{1, 95}, ctrl, 0)
			if tc.craft {
				c.key(copyEvent{1, 96}, alt, right)
			}
			wantSlot := tc.craft || tc.tracking
			if capture := c.key(copyEvent{1, 100}, 'C', 0); capture != wantSlot {
				t.Fatalf("capture cursor = %v, want %v", capture, wantSlot)
			}
			var slot gameSlot
			if wantSlot {
				slot = gameSlot{X: 100, Y: 200, W: 1280, H: 720}
				c.press.slot = slot
			}
			// A modifier change and keyboard auto-repeat can't alter the
			// mode captured at C-down, even if all keys are now released.
			if tc.craft {
				c.key(copyEvent{1, 101}, alt, right|release)
			} else {
				c.key(copyEvent{1, 101}, alt, 0)
			}
			if c.key(copyEvent{1, 102}, 'C', 0) {
				t.Fatal("auto-repeat moved the mark")
			}
			c.key(copyEvent{1, 103}, 'C', release)
			c.key(copyEvent{1, 104}, ctrl, release)
			if !tc.notificationFirst {
				if c.consume(1, false) != noCopy {
					t.Fatal("shortcut alone triggered a read")
				}
				c.change, c.sequence = copyEvent{1, 110}, 21
			}
			if c.press.slot != slot {
				t.Fatal("lost original C-down position before pairing")
			}
			if got := c.consume(1, false); got != tc.want || c.consume(1, false) != noCopy {
				t.Fatalf("got mode %d, want one read in mode %d", got, tc.want)
			}
			if c.press.slot != (gameSlot{}) {
				t.Fatal("position survived a completed copy")
			}
		})
	}
}

func TestOverlappingCopies(t *testing.T) {
	var c copyListener
	c.key(copyEvent{1, 90}, 0xA3, 0) // right Ctrl
	c.key(copyEvent{1, 91}, 0xA4, 0) // left Alt
	c.key(copyEvent{1, 100}, 'C', 0)
	c.press.slot = gameSlot{X: 20, Y: 10, W: 800, H: 600}
	c.key(copyEvent{1, 101}, 'C', 1)
	c.key(copyEvent{1, 102}, 0xA4, 1)
	// No item was copied by the first shortcut. Windows dispatches the next
	// item's notification while its own C press is still queued.
	c.change, c.sequence = copyEvent{1, 210}, 41
	if c.consume(1, true) != noCopy {
		t.Fatal("new item incorrectly paired with previous craft shortcut")
	}
	c.key(copyEvent{1, 200}, 'C', 0)
	if c.press.slot != (gameSlot{}) {
		t.Fatal("superseded mark leaked into a later shortcut")
	}
	if c.consume(1, false) != dpsCopy {
		t.Fatal("latest Ctrl+C did not select DPS mode")
	}
	c.key(copyEvent{1, 211}, 'C', 1)
	c.key(copyEvent{1, 220}, 0x12, 0)
	c.key(copyEvent{1, 225}, 'C', 0)
	c.change = copyEvent{1, 225}
	if c.consume(1, false) != noCopy {
		t.Fatal("duplicate clipboard sequence reused for a different shortcut")
	}
	c.change, c.sequence = copyEvent{1, 230}, 42
	if c.consume(1, false) != craftCopy {
		t.Fatal("new item did not select craft mode")
	}
	c.key(copyEvent{1, 235}, 'C', 1)
	c.key(copyEvent{1, 240}, 0xA3, 1)
	c.key(copyEvent{1, 245}, 'C', 0)
	c.change, c.sequence = copyEvent{1, 250}, 43
	if c.consume(1, false) != noCopy {
		t.Fatal("Alt+C without Ctrl must not read the clipboard")
	}
}

func TestCheckShortcut(t *testing.T) {
	if checkMode(dpsCopy, true, demoItem) != noCopy || checkMode(craftCopy, true, demoItem) != dpsCopy || checkMode(craftCopy, true, eventStack("Divine Orb", 5)) != craftCopy || checkMode(craftCopy, false, demoItem) != craftCopy || checkMode(dpsCopy, false, demoItem) != dpsCopy {
		t.Fatal("check shortcut conflicts with crafting")
	}
}
