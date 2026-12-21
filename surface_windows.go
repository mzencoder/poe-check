package main

import (
	"image"
	"syscall"
	"unsafe"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = systemDLL("user32.dll")
	gdi32    = systemDLL("gdi32.dll")
	shcore   = systemDLL("shcore.dll")

	setDPIContext       = user32.NewProc("SetProcessDpiAwarenessContext")
	monitorFromWindow   = user32.NewProc("MonitorFromWindow")
	getMonitorInfo      = user32.NewProc("GetMonitorInfoW")
	getMonitorDPI       = shcore.NewProc("GetDpiForMonitor")
	getCursorPos        = user32.NewProc("GetCursorPos")
	getWindowRect       = user32.NewProc("GetWindowRect")
	updateLayeredWindow = user32.NewProc("UpdateLayeredWindow")
	createCompatibleDC  = gdi32.NewProc("CreateCompatibleDC")
	deleteDC            = gdi32.NewProc("DeleteDC")
	createDIBSection    = gdi32.NewProc("CreateDIBSection")
	selectObject        = gdi32.NewProc("SelectObject")
	deleteObject        = gdi32.NewProc("DeleteObject")
)

// Keep DLL resolution independent of where the portable executable is unpacked.
func systemDLL(name string) *syscall.LazyDLL {
	var dir [32768]uint16
	n, _, _ := kernel32.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&dir[0])), uintptr(len(dir)))
	if n == 0 || n >= uintptr(len(dir)) {
		panic("Не удалось определить системную папку Windows")
	}
	return syscall.NewLazyDLL(syscall.UTF16ToString(dir[:n]) + "\\" + name)
}

type winPoint struct{ x, y int32 }
type winRect struct{ left, top, right, bottom int32 }

func enableDPI() {
	if setDPIContext.Find() == nil {
		if ok, _, _ := setDPIContext.Call(^uintptr(3)); ok != 0 { // PER_MONITOR_AWARE_V2
			return
		}
	}
	user32.NewProc("SetProcessDPIAware").Call()
}

// All positions are signed physical pixels on the virtual desktop. In
// particular, the monitor to the left of the primary has negative X.
func panelArea(hwnd uintptr) (winRect, float64) {
	width := panelWidth
	if hwnd != 0 && hwnd == mainWindow {
		width = mainWidth
	}
	monitor, _, _ := monitorFromWindow.Call(hwnd, 2) // MONITOR_DEFAULTTONEAREST
	var info struct {
		size         uint32
		screen, work winRect
		flags        uint32
	}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return winRect{0, 0, int32(width), panelHeight}, 1
	}
	var dpiX, dpiY uint32
	if hr, _, _ := getMonitorDPI.Call(monitor, 0, uintptr(unsafe.Pointer(&dpiX)), uintptr(unsafe.Pointer(&dpiY))); hr != 0 || dpiX == 0 {
		dpiX = 96
	}
	w := info.work
	scale := min(float64(dpiX)/96, float64(w.right-w.left-20)/float64(width), float64(w.bottom-w.top-20)/panelHeight)
	return w, max(0.25, scale)
}

func panelPosition(area winRect, frame *image.RGBA, centered bool) winPoint {
	w, h := int32(frame.Rect.Dx()), int32(frame.Rect.Dy())
	pos := winPoint{(area.left + area.right - w) / 2, (area.top + area.bottom - h) / 2}
	if !centered {
		var mouse winPoint
		getCursorPos.Call(uintptr(unsafe.Pointer(&mouse)))
		margin := min(w/14, (area.right-area.left-w)/2)
		pos.x = area.left + margin
		if mouse.x < (area.left+area.right)/2 {
			pos.x = area.right - margin - w
		}
	}
	return pos
}

// image.RGBA is already premultiplied. A top-down 32-bit DIB uses BGRA
// instead, so only swap the red and blue bytes, without scaling alpha twice.
func drawLayer(hwnd uintptr, frame *image.RGBA, pos *winPoint) error {
	dc, _, err := createCompatibleDC.Call(0)
	if dc == 0 {
		return err
	}
	defer deleteDC.Call(dc)
	size := winPoint{int32(frame.Rect.Dx()), int32(frame.Rect.Dy())}
	header := struct {
		length        uint32
		width, height int32
		planes, bits  uint16
		rest          [6]uint32 // BI_RGB, image size, pixel density, palette counts
	}{length: 40, width: size.x, height: -size.y, planes: 1, bits: 32}
	var pixels unsafe.Pointer
	bitmap, _, err := createDIBSection.Call(dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&pixels)), 0, 0)
	if bitmap == 0 {
		return err
	}
	defer deleteObject.Call(bitmap)
	row := int(size.x) * 4
	dst := unsafe.Slice((*byte)(pixels), row*int(size.y))
	for y := range int(size.y) {
		src := frame.Pix[y*frame.Stride:][:row]
		line := dst[y*row:][:row]
		for i := 0; i < row; i += 4 {
			line[i], line[i+1], line[i+2], line[i+3] = src[i+2], src[i+1], src[i], src[i+3]
		}
	}
	prev, _, err := selectObject.Call(dc, bitmap)
	if prev == 0 {
		return err
	}
	defer selectObject.Call(dc, prev)
	var origin winPoint
	blend := [4]byte{0, 0, 255, 1} // AC_SRC_OVER, AC_SRC_ALPHA
	ok, _, err := updateLayeredWindow.Call(hwnd, 0, uintptr(unsafe.Pointer(pos)), uintptr(unsafe.Pointer(&size)),
		dc, uintptr(unsafe.Pointer(&origin)), 0, uintptr(unsafe.Pointer(&blend)), 2) // ULW_ALPHA
	if ok == 0 {
		return err
	}
	return nil
}
