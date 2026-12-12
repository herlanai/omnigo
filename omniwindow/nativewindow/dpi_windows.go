//go:build windows && (amd64 || arm64)

package nativewindow

import (
	"fmt"
	"image"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The event loop is locked to one OS thread. Never alter process-wide
// awareness, including when a host embeds OmniGo alongside other toolkits.
func enterPerMonitorDPI() uintptr {
	for _, name := range []string{"SetThreadDpiAwarenessContext", "GetDpiForWindow", "AdjustWindowRectExForDpi", "GetSystemMetricsForDpi"} {
		if user.NewProc(name).Find() != nil {
			return 0
		}
	}
	return call("SetThreadDpiAwarenessContext", ^uintptr(3)) // PER_MONITOR_AWARE_V2
}

func restoreDPIContext(previous uintptr) {
	if previous != 0 {
		call("SetThreadDpiAwarenessContext", previous)
	}
}

func (w *winHost) physical(n int) int32 {
	if w.dpi == 0 {
		return int32(n)
	}
	return int32((n*w.dpi + 95) / 96)
}

func (w *winHost) adjustFrame(r *winRect, style, ex uintptr) bool {
	if w.dpi == 0 {
		return call("AdjustWindowRectEx", uintptr(unsafe.Pointer(r)), style, 0, ex) != 0
	}
	return call("AdjustWindowRectExForDpi", uintptr(unsafe.Pointer(r)), style, 0, ex, uintptr(w.dpi)) != 0
}

// Measure after creation, before showing. The system can place a window on
// a different monitor from the primary monitor or its owner.
func (w *winHost) sizeForDPI() error {
	w.dpi = int(call("GetDpiForWindow", w.hwnd))
	if w.dpi < 96 || w.dpi > 768 {
		return fmt.Errorf("nativewindow: unsupported window DPI %d", w.dpi)
	}
	r := winRect{R: w.physical(w.options.Width), B: w.physical(w.options.Height)}
	if !validSize(int(r.R), int(r.B)) {
		return fmt.Errorf("nativewindow: scaled client exceeds pixel budget")
	}
	if !w.adjustFrame(&r, 0xcf0000, 0) || call("SetWindowPos", w.hwnd, 0, 0, 0, uintptr(r.R-r.L), uintptr(r.B-r.T), 0x16) == 0 {
		return fmt.Errorf("nativewindow: failed to size DPI-aware window")
	}
	return nil
}

func (w *winHost) initialResize() Event {
	var client winRect
	if w.dpi == 0 || call("GetClientRect", w.hwnd, uintptr(unsafe.Pointer(&client))) == 0 {
		return Event{}
	}
	return Event{Kind: "resize", Width: int(client.R), Height: int(client.B), DPI: w.dpi}
}

func (w *winHost) changeDPI(dpi int, address uintptr) bool {
	if dpi < 96 || dpi > 768 || address == 0 {
		return false
	}
	var r winRect
	if windows.ReadProcessMemory(windows.CurrentProcess(), address, (*byte)(unsafe.Pointer(&r)), unsafe.Sizeof(r), nil) != nil || r.R <= r.L || r.B <= r.T {
		return false
	}
	// SetWindowPos can deliver WM_GETMINMAXINFO and WM_SIZE synchronously.
	w.dpi = dpi
	w.caret = image.Rectangle{}
	before := len(w.events)
	call("SetWindowPos", w.hwnd, 0, uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), 0x14)
	// A scale change can leave the client pixel count unchanged.
	if e := w.initialResize(); e.DPI != 0 && (len(w.events) == before || w.events[len(w.events)-1] != e) {
		w.events = append(w.events, e)
	}
	if w.iconSource != nil {
		_ = w.setIcon(w.iconSource)
	}
	return true
}
