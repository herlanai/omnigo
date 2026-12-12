//go:build windows && (amd64 || arm64)

package nativewindow

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"runtime"
	"unsafe"
)

func (w *winHost) setIcon(src image.Image) error {
	for i, metric := range []uintptr{49, 11} { // SM_CXSMICON, SM_CXICON
		size := int(call("GetSystemMetrics", metric))
		if w.dpi != 0 {
			size = int(call("GetSystemMetricsForDpi", metric, uintptr(w.dpi)))
		}
		if size < 1 || size > 256 {
			size = 16 << i
		}
		var encoded bytes.Buffer
		if err := png.Encode(&encoded, iconAt(src, size)); err != nil {
			return err
		}
		data := encoded.Bytes()
		icon := call("CreateIconFromResourceEx", uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 1, 0x30000, uintptr(size), uintptr(size), 0)
		runtime.KeepAlive(data)
		if icon == 0 {
			return fmt.Errorf("nativewindow: cannot create %dpx window icon", size)
		}
		old := w.icons[i]
		w.icons[i] = icon
		call("SendMessageW", w.hwnd, 0x80, uintptr(i), icon) // WM_SETICON
		if old != 0 {
			call("DestroyIcon", old)
		}
	}
	if w.dpi != 0 && w.iconSource == nil {
		// Options.Icon is borrowed only during creation. Keep a bounded copy
		// for subsequent monitor changes.
		w.iconSource = iconAt(src, min(256, max(src.Bounds().Dx(), src.Bounds().Dy())))
	}
	return nil
}
