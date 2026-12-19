package main

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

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
	var panel, overlay uintptr
	for {
		panel, overlay = findChild(appTitle), findChild("")
		shown, _, _ := visible.Call(panel)
		if panel != 0 && overlay != 0 && shown != 0 {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("app exited during startup: %v", err)
		case <-ctx.Done():
			t.Fatalf("startup timed out, main=%#x overlay=%#x", panel, overlay)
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
	if shown, _, _ := visible.Call(overlay); shown != 0 {
		t.Fatal("overlay shown without a copy")
	}
	const wantStyle = exLayered | exTransparent | exToolWindow | exTopmost | exNoActivate
	style, _, _ := user32.NewProc("GetWindowLongW").Call(overlay, ^uintptr(19)) // GWL_EXSTYLE
	if style&wantStyle != wantStyle || int32(send(overlay, wmNCHitTest, 0, 0)) != -1 {
		t.Fatalf("overlay is not a passive topmost window: %#x", style)
	}
	var bounds winRect
	if ok, _, _ := getWindowRect.Call(panel, uintptr(unsafe.Pointer(&bounds))); ok == 0 || bounds.right <= bounds.left || bounds.bottom <= bounds.top {
		t.Fatalf("invalid main window bounds: %+v", bounds)
	}
	pack := func(x, y int32) uintptr { return uintptr(uint16(x)) | uintptr(uint16(y))<<16 }
	if send(panel, wmNCHitTest, 0, pack((bounds.right+bounds.left)/2, bounds.top+10)) != 2 {
		t.Fatal("main window is not draggable")
	}
	click := func(action string, x, y int) {
		t.Helper()
		if hitTest(x, y) != action {
			t.Fatalf("missing %s button at %d,%d", action, x, y)
		}
		point := pack(int32(x)*(bounds.right-bounds.left)/panelWidth, int32(y)*(bounds.bottom-bounds.top)/panelHeight)
		send(panel, wmMouseMove, 0, point)
		send(panel, wmLButtonDown, 1, point)
		send(panel, wmLButtonUp, 0, point)
	}
	click("demo", 96, 488)
	if findChild(celebrationTitle) != 0 {
		t.Fatal("unexpected celebration for the ordinary example")
	}
	click("demo", 96, 488)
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
	click("demo", 96, 488)
	if findChild(celebrationTitle) != 0 {
		t.Fatal("celebration survived the next result")
	}
	click("demo", 96, 488)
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

	// Smoke-test the native clipboard and the exact layered rendering path on
	// a hidden surrogate. CI workers need not have an interactive input desktop.
	fake, _, err := createWindow.Call(wantStyle, uintptr(unsafe.Pointer(wide("STATIC"))),
		uintptr(unsafe.Pointer(wide("Divine DPS test surface"))), wsPopup, 0, 0, 1, 1, 0, 0, 0, 0)
	if fake == 0 {
		t.Fatal(err)
	}
	defer destroyWindow.Call(fake)
	text := sample(t, "tempest-thirst")
	if putTestItem(t, fake, text) {
		if copied := readClipboard(0, 0); copied != text {
			t.Fatal("clipboard round-trip did not preserve the sample")
		}
		click("paste", 308, 488)
	}
	onClipboard(text)
	area, scale := panelArea(fake)
	frame := render(scale, true, "")
	pos := panelPosition(area, frame, false)
	if err := drawLayer(fake, frame, &pos); err != nil {
		t.Fatal(err)
	}
	if ok, _, _ := getWindowRect.Call(fake, uintptr(unsafe.Pointer(&bounds))); ok == 0 ||
		int(bounds.right-bounds.left) != frame.Rect.Dx() || int(bounds.bottom-bounds.top) != frame.Rect.Dy() {
		t.Fatalf("invalid overlay bounds: %+v", bounds)
	}
	postMessage.Call(panel, 0x0010, 0, 0) // WM_CLOSE
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("app failed to close")
	}
}

// Never overwrite existing clipboard contents, even on a CI worker.
func putTestItem(t *testing.T, owner uintptr, text string) bool {
	t.Helper()
	if ok, _, _ := openClipboard.Call(owner); ok == 0 {
		t.Log("clipboard unavailable, skipping paste")
		return false
	}
	defer closeClipboard.Call()
	if count, _, _ := user32.NewProc("CountClipboardFormats").Call(); count != 0 {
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
			c := copyListener{change: test.change, press: test.press}
			if c.consume(1) != test.want || c.consume(1) {
				t.Error("wrong number of allowed reads")
			}
		})
	}
}
