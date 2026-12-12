//go:build linux && (amd64 || arm64)

package nativewindow

import (
	"image"
	"runtime"
	"unsafe"
)

func (w *xhost) setIcon(src image.Image) error {
	// Xlib expects native longs for format 32, even on LP64.
	var pixels []uintptr
	for _, size := range []int{16, 32, 64, 128} {
		icon := iconAt(src, size)
		pixels = append(pixels, uintptr(size), uintptr(size))
		for i := 0; i < len(icon.Pix); i += 4 {
			p := icon.Pix[i : i+4]
			pixels = append(pixels, uintptr(p[3])<<24|uintptr(p[0])<<16|uintptr(p[1])<<8|uintptr(p[2]))
		}
	}
	w.api.property(w.display, w.window, w.atom("_NET_WM_ICON"), w.atom("CARDINAL"), 32, 0, unsafe.Pointer(&pixels[0]), int32(len(pixels)))
	w.api.flush(w.display)
	runtime.KeepAlive(pixels)
	return nil
}
