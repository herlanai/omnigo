//go:build windows && (amd64 || arm64)

package nativewindow

import (
	"image"
	"unsafe"
)

func (w *winHost) setInputRect(r image.Rectangle) {
	if w.caret == r {
		return
	}
	w.caret = r
	w.positionIME()
}

func (w *winHost) positionIME() {
	if w.caret.Empty() || call("GetFocus") != w.hwnd {
		return
	}
	context := immcall("ImmGetContext", w.hwnd)
	if context == 0 {
		return
	}
	defer immcall("ImmReleaseContext", w.hwnd, context)
	r := w.caret
	area := winRect{int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y)}
	// CFS_POINT positions preedit. CFS_EXCLUDE keeps candidates off the text.
	composition := struct {
		Style uint32
		Point winPoint
		Area  winRect
	}{2, winPoint{area.L, area.T}, area}
	candidate := struct {
		Index, Style uint32
		Point        winPoint
		Area         winRect
	}{0, 0x80, winPoint{area.L, area.B}, area}
	immcall("ImmSetCompositionWindow", context, uintptr(unsafe.Pointer(&composition)))
	immcall("ImmSetCandidateWindow", context, uintptr(unsafe.Pointer(&candidate)))
}
