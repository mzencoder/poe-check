package main

import (
	"runtime"
	"time"
	"unsafe"
)

var playSound = systemDLL("winmm.dll").NewProc("PlaySoundW")

func playGrunt() {
	// The embedded WAV stays alive for the lifetime of the app. A synchronous
	// call off the window thread avoids passing a Go pointer beyond the call.
	clip := soundClips[screen.Sound]
	go func() {
		if playSound.Find() == nil {
			const sndMemory, sndNoDefault = 4, 2
			playSound.Call(uintptr(unsafe.Pointer(&clip[0])), 0, sndMemory|sndNoDefault)
			runtime.KeepAlive(clip)
		}
	}()
}

const (
	celebrationTitle = "DivineDPS.Celebration"
	celebrationTimer = 2
)

var animation struct {
	hwnd, owner uintptr
	start       time.Time
	played      bool
}

// An owned popup follows its panel's z-order. Only the game overlay needs
// a topmost effect. On the desktop it stays behind other applications.
func startCelebration(owner uintptr) {
	stopCelebration()
	if !screen.result.celebrates(screen.threshold) {
		return
	}
	style := uintptr(exLayered | exTransparent | exToolWindow | exNoActivate)
	if owner == overlayWindow {
		style |= exTopmost
	}
	instance, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	hwnd, _, _ := createWindow.Call(style, uintptr(unsafe.Pointer(wide(panelClass))),
		uintptr(unsafe.Pointer(wide(celebrationTitle))), wsPopup, 0, 0, 1, 1, owner, 0, instance, 0)
	if hwnd == 0 {
		return
	}
	animation.hwnd, animation.owner, animation.start = hwnd, owner, time.Now()
	animation.played = false
	if timer, _, _ := setTimer.Call(mainWindow, celebrationTimer, 33, 0); timer == 0 {
		stopCelebration()
		return
	}
	paintCelebration()
	if animation.hwnd != 0 {
		showWindow.Call(hwnd, 4) // SW_SHOWNOACTIVATE
	}
}

func stopCelebration() {
	if hwnd := animation.hwnd; hwnd != 0 {
		animation.hwnd, animation.owner = 0, 0
		killTimer.Call(mainWindow, celebrationTimer)
		destroyWindow.Call(hwnd)
	}
}

func celebrationScale(panel, work winRect) float64 {
	full := float64(panel.right-panel.left) / panelWidth
	space := float64(panel.top - work.top)
	// With almost no space above, restrict the effect to the middle of
	// the header, clear of the right-hand controls and the DPS numbers.
	if space < 48*full {
		space = min(84*full, space+96*full)
	}
	// Keep the effect centered even if a panel straddles monitors.
	middle := (panel.left + panel.right) / 2
	width := 2 * min(middle-work.left, work.right-middle)
	return min(full, space/celebrationHeight, float64(width)/panelWidth)
}

func paintCelebration() {
	if animation.hwnd == 0 {
		return
	}
	seconds := time.Since(animation.start).Seconds()
	var panel winRect
	if ok, _, _ := getWindowRect.Call(animation.owner, uintptr(unsafe.Pointer(&panel))); ok == 0 || seconds >= celebrationDuration {
		stopCelebration()
		return
	}
	work, _ := panelArea(animation.owner)
	scale := celebrationScale(panel, work)
	if animation.owner == mainWindow {
		scale = min(scale, mainScale)
	}
	if scale < 0.1 {
		stopCelebration()
		return
	}
	frame := celebrationFrame(scale, seconds)
	pos := winPoint{
		x: panel.left + (panel.right-panel.left-int32(frame.Rect.Dx()))/2,
		y: max(work.top, panel.top-int32(frame.Rect.Dy())),
	}
	if err := drawLayer(animation.hwnd, frame, &pos); err != nil {
		stopCelebration()
		return
	}
	if !animation.played && seconds >= gruntDelay {
		animation.played = true
		playGrunt()
	}
}
