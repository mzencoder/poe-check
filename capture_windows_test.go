package main

import (
	"image"
	"image/color"
	"runtime"
	"testing"
	"unsafe"
)

func TestClickBounds(t *testing.T) {
	for _, tt := range []struct {
		p    gameSlot
		want image.Rectangle
	}{
		{gameSlot{960, 540, 1920, 1080}, image.Rect(788, 260, 1132, 820)},
		{gameSlot{1, 2, 1920, 1080}, image.Rect(0, 0, 173, 282)},
		{gameSlot{1919, 1079, 1920, 1080}, image.Rect(1747, 799, 1920, 1080)},
		{gameSlot{150, 1500, 320, 3000}, image.Rect(0, 720, 320, 2280)},
		{gameSlot{50, 20, 1280, 720}, image.Rect(0, 0, 165, 207)},
		{gameSlot{885, 366, 1280, 605}, image.Rect(789, 209, 981, 523)},
		{gameSlot{943, 505, 1280, 605}, image.Rect(847, 348, 1039, 605)},
		{gameSlot{0, 0, 319, 720}, image.Rectangle{}},
		{gameSlot{-1, 50, 1280, 720}, image.Rectangle{}},
		{gameSlot{100, 720, 1280, 720}, image.Rectangle{}},
	} {
		if got := clickBounds(tt.p); got != tt.want {
			t.Errorf("bounds for %+v: %v, want %v", tt.p, got, tt.want)
		}
	}
}

func TestClickRGBA(t *testing.T) {
	r := image.Rect(812, 250, 814, 252)
	raw := []byte{30, 20, 10, 0, 60, 50, 40, 77, 90, 80, 70, 255, 120, 110, 100, 0}
	frame, err := clickRGBA(r, raw)
	if err != nil {
		t.Fatal(err)
	}
	clear(raw) // the native DIB may be freed before the caller uses the image
	if frame.Bounds() != r || frame.RGBAAt(812, 250) != (color.RGBA{10, 20, 30, 255}) ||
		frame.RGBAAt(813, 250) != (color.RGBA{40, 50, 60, 255}) ||
		frame.RGBAAt(812, 251) != (color.RGBA{70, 80, 90, 255}) ||
		frame.RGBAAt(813, 251) != (color.RGBA{100, 110, 120, 255}) {
		t.Fatal("wrong client origin, scanline order, color channels or alpha")
	}
	for i := 3; i < len(raw); i += 4 {
		raw[i] = 255
	}
	for _, blank := range [][]byte{nil, raw[:12], raw} {
		if got, err := clickRGBA(r, blank); err == nil || got != nil {
			t.Fatal("accepted a black or incomplete capture")
		}
	}
}

func TestCaptureClickRejectsNonGame(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// Hidden and deliberately not titled like the game. Neither call can
	// reach the desktop capture path, even on an interactive machine.
	window, _, err := createWindow.Call(exToolWindow|exNoActivate, uintptr(unsafe.Pointer(wide("STATIC"))),
		0, wsPopup, 0, 0, 640, 480, 0, 0, 0, 0)
	if window == 0 {
		t.Fatal(err)
	}
	defer destroyWindow.Call(window)
	for _, hwnd := range []uintptr{0, window} {
		if frame, err := captureClick(hwnd, gameSlot{100, 100, 640, 480}); err == nil || frame != nil {
			t.Fatal("accepted a non-game window")
		}
	}
}

// Use a four-by-four memory bitmap as the only source. The test exercises
// the actual Windows transfer and DIB lifetime without reading the screen.
func TestCopyClickRegionMemoryDC(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	src, _, err := createCompatibleDC.Call(0)
	if src == 0 {
		t.Fatal(err)
	}
	defer deleteDC.Call(src)
	header := [10]uint32{40, 4, ^uint32(3), 1 | 32<<16} // four top-down rows
	var pixels unsafe.Pointer
	bitmap, _, err := createDIBSection.Call(src, uintptr(unsafe.Pointer(&header[0])), 0, uintptr(unsafe.Pointer(&pixels)), 0, 0)
	if bitmap == 0 {
		t.Fatal(err)
	}
	defer deleteObject.Call(bitmap)
	if pixels == nil {
		t.Fatal("missing source bitmap pixels")
	}
	raw := unsafe.Slice((*byte)(pixels), 4*4*4)
	clear(raw)
	copy(raw[(1*4+1)*4:], []byte{20, 100, 255, 0})
	copy(raw[(2*4+2)*4:], []byte{210, 80, 30, 0})
	old, _, err := selectObject.Call(src, bitmap)
	if old == 0 || old == ^uintptr(0) {
		t.Fatal(err)
	}
	defer selectObject.Call(src, old)
	r := image.Rect(75, 120, 77, 122)
	frame, err := copyClickRegion(src, image.Pt(1, 1), r)
	if err != nil {
		t.Fatal(err)
	}
	if frame.Bounds() != r || frame.RGBAAt(75, 120) != (color.RGBA{255, 100, 20, 255}) ||
		frame.RGBAAt(76, 121) != (color.RGBA{30, 80, 210, 255}) {
		t.Fatal("memory transfer did not preserve the requested crop")
	}
}
