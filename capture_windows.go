package main

import (
	"errors"
	"image"
	"math"
	"runtime"
	"unsafe"
)

var (
	clientToScreen   = user32.NewProc("ClientToScreen")
	isWindowVisible  = user32.NewProc("IsWindowVisible")
	getSystemMetrics = user32.NewProc("GetSystemMetrics")
	getDC            = user32.NewProc("GetDC")
	releaseDC        = user32.NewProc("ReleaseDC")
	bitBlt           = gdi32.NewProc("BitBlt")
	gdiFlush         = gdi32.NewProc("GdiFlush")
	errClickCapture  = errors.New("не удалось получить видимый фрагмент игры")
)

// Keep the game client origin. The recognizer can index a pixel by the
// original click even when cropping against one of the four window edges.
func clickBounds(p gameSlot) image.Rectangle {
	if !p.valid() || p.W > math.MaxInt32 || p.H > math.MaxInt32 {
		return image.Rectangle{}
	}
	// A click at either end still needs the far edge of a four-cell item.
	rx, ry := p.H*16/100, p.H*26/100
	return image.Rect(p.X-rx, p.Y-ry, p.X+rx, p.Y+ry).Intersect(image.Rect(0, 0, p.W, p.H))
}

func virtualScreen() image.Rectangle {
	metric := func(index uintptr) int {
		value, _, _ := getSystemMetrics.Call(index)
		return int(int32(value))
	}
	x, y := metric(76), metric(77) // SM_XVIRTUALSCREEN, SM_YVIRTUALSCREEN
	return image.Rect(x, y, x+metric(78), y+metric(79))
}

// GetDC(0) uses signed virtual-desktop pixels. Reject a changed geometry,
// an off-screen crop or a click covered by another application.
func clickSource(game uintptr, p gameSlot, bounds image.Rectangle) (image.Point, bool) {
	if game == 0 || gameWindow() != game {
		return image.Point{}, false
	}
	if visible, _, _ := isWindowVisible.Call(game); visible == 0 {
		return image.Point{}, false
	}
	if minimized, _, _ := isIconic.Call(game); minimized != 0 {
		return image.Point{}, false
	}
	var client winRect
	if ok, _, _ := getClientRect.Call(game, uintptr(unsafe.Pointer(&client))); ok == 0 ||
		client != (winRect{right: int32(p.W), bottom: int32(p.H)}) {
		return image.Point{}, false
	}
	var origin winPoint
	if ok, _, _ := clientToScreen.Call(game, uintptr(unsafe.Pointer(&origin))); ok == 0 {
		return image.Point{}, false
	}
	offset := image.Pt(int(origin.x), int(origin.y))
	region := bounds.Add(offset)
	if !region.In(virtualScreen()) {
		return image.Point{}, false
	}
	for _, pt := range [...]image.Point{
		image.Pt(p.X, p.Y).Add(offset),
		region.Min, {X: region.Max.X - 1, Y: region.Min.Y},
		{X: region.Min.X, Y: region.Max.Y - 1}, region.Max.Sub(image.Pt(1, 1)),
	} {
		if !overGame(game, winPoint{int32(pt.X), int32(pt.Y)}) {
			return image.Point{}, false
		}
	}
	return region.Min, true
}

// Called synchronously for a single opted-in physical click. No retries,
// background capture, storage or interaction with the game process.
func captureClick(game uintptr, p gameSlot) (*image.RGBA, error) {
	bounds := clickBounds(p)
	if bounds.Empty() || game == 0 {
		return nil, errClickCapture
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	source, ok := clickSource(game, p, bounds)
	if !ok {
		return nil, errClickCapture
	}
	desktop, _, _ := getDC.Call(0)
	if desktop == 0 {
		return nil, errClickCapture
	}
	defer releaseDC.Call(0, desktop)
	frame, err := copyClickRegion(desktop, source, bounds)
	if err != nil {
		return nil, err
	}
	if current, ok := clickSource(game, p, bounds); !ok || current != source {
		clear(frame.Pix)
		return nil, errClickCapture
	}
	return frame, nil
}

func copyClickRegion(src uintptr, source image.Point, bounds image.Rectangle) (*image.RGBA, error) {
	w, h := bounds.Dx(), bounds.Dy()
	if src == 0 || bounds.Empty() || w > 4096 || h > 4096 {
		return nil, errClickCapture
	}
	dc, _, _ := createCompatibleDC.Call(src)
	if dc == 0 {
		return nil, errClickCapture
	}
	defer deleteDC.Call(dc)
	header := struct {
		length        uint32
		width, height int32
		planes, bits  uint16
		rest          [6]uint32
	}{40, int32(w), -int32(h), 1, 32, [6]uint32{}} // top-down BI_RGB
	var pixels unsafe.Pointer
	bitmap, _, _ := createDIBSection.Call(dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&pixels)), 0, 0)
	if bitmap == 0 {
		return nil, errClickCapture
	}
	defer deleteObject.Call(bitmap)
	if pixels == nil {
		return nil, errClickCapture
	}
	raw := unsafe.Slice((*byte)(pixels), w*h*4)
	defer clear(raw)
	prev, _, _ := selectObject.Call(dc, bitmap)
	if prev == 0 || prev == ^uintptr(0) {
		return nil, errClickCapture
	}
	defer selectObject.Call(dc, prev)
	// SRCCOPY only. Flush before touching DIB pixels from the CPU.
	ok, _, _ := bitBlt.Call(dc, 0, 0, uintptr(w), uintptr(h), src, uintptr(source.X), uintptr(source.Y), 0x00CC0020)
	flushed, _, _ := gdiFlush.Call()
	if ok == 0 || flushed == 0 {
		return nil, errClickCapture
	}
	return clickRGBA(bounds, raw)
}

func clickRGBA(bounds image.Rectangle, raw []byte) (*image.RGBA, error) {
	if bounds.Empty() || len(raw) != bounds.Dx()*bounds.Dy()*4 {
		return nil, errClickCapture
	}
	frame := image.NewRGBA(bounds)
	var light byte
	for i := 0; i < len(raw); i += 4 {
		b, g, r := raw[i], raw[i+1], raw[i+2]
		light |= r | g | b
		// BI_RGB leaves the fourth byte undefined. Return opaque pixels.
		frame.Pix[i], frame.Pix[i+1], frame.Pix[i+2], frame.Pix[i+3] = r, g, b, 255
	}
	if light < 4 { // black or near-black output from an unavailable surface
		return nil, errClickCapture
	}
	return frame, nil
}
