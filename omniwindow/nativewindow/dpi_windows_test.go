//go:build windows && (amd64 || arm64)

package nativewindow

import (
	"context"
	"fmt"
	"image"
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/herlanai/omnigo/omniwindow"
)

// Exercise the real Win32 message procedure without changing display settings.
// The initial monitor is real. Subsequent WM_DPICHANGED messages are synthetic.
func TestNativeWin32DPI(t *testing.T) {
	if os.Getenv("OMNIGO_NATIVE_TEST") != "1" {
		t.Skip("requires Windows 10 1703 or later")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	before := call("GetThreadDpiAwarenessContext")
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	var parent *Window
	var dpi, step int
	var childPainted, waiting bool
	icon := image.NewRGBA(image.Rect(0, 0, 32, 32))
	const width, height = 361, 219
	scale := func(n, dpi int) int { return (n*dpi + 95) / 96 }
	next := []int{120, 144, 192, 96}
	w, err := New(Options{
		PerMonitorDPI: true, Icon: icon,
		Window: omniwindow.WindowOptions{Width: width, Height: height, MinWidth: 257, MinHeight: 133},
		Ready: func(p *Window) error {
			parent = p
			if call("AreDpiAwarenessContextsEqual", call("GetWindowDpiAwarenessContext", p.HWND()), ^uintptr(3)) == 0 {
				return fmt.Errorf("window is not per-monitor v2 aware")
			}
			t.Logf("initial monitor %d DPI", call("GetDpiForWindow", p.HWND()))
			var childDPI int
			_, err := p.NewChild(Options{Window: omniwindow.WindowOptions{Width: 260, Height: 133},
				Event: func(e Event) error {
					if e.Kind == "resize" {
						childDPI = e.DPI
					}
					return nil
				},
				Paint: func(x, y int) (*image.RGBA, error) {
					if childDPI == 0 || x != scale(260, childDPI) || y != scale(133, childDPI) {
						return nil, fmt.Errorf("child %dx%d at %d", x, y, childDPI)
					}
					childPainted = true
					return image.NewRGBA(image.Rect(0, 0, x, y)), nil
				},
			})
			return err
		},
		Event: func(e Event) error {
			if e.Kind == "resize" {
				dpi = e.DPI
				if waiting && dpi == next[step-1] {
					waiting = false
				}
			}
			return nil
		},
		Paint: func(x, y int) (*image.RGBA, error) {
			img := image.NewRGBA(image.Rect(0, 0, x, y))
			hwnd := parent.HWND()
			// Post invalidates the previous frame before queued WM_SIZE arrives.
			if waiting {
				return img, nil
			}
			if x != scale(width, dpi) || y != scale(height, dpi) {
				return nil, fmt.Errorf("client %dx%d at DPI %d", x, y, dpi)
			}
			for _, kind := range []uintptr{0, 1} {
				if call("SendMessageW", hwnd, 0x7f, kind, 0) == 0 {
					return nil, fmt.Errorf("missing icon %d", kind)
				}
			}
			var minimum [5]winPoint
			call("SendMessageW", hwnd, 0x24, 0, uintptr(unsafe.Pointer(&minimum)))
			padding := winRect{}
			call("AdjustWindowRectExForDpi", uintptr(unsafe.Pointer(&padding)), 0xcf0000, 0, 0, uintptr(dpi))
			if int(minimum[3].X-padding.R+padding.L) != scale(257, dpi) || int(minimum[3].Y-padding.B+padding.T) != scale(133, dpi) {
				return nil, fmt.Errorf("minimum size at %d: %v", dpi, minimum[3])
			}
			t.Logf("DPI %d client %dx%d", dpi, x, y)
			if step == len(next) {
				_, err := parent.Close(ctx)
				return img, err
			}
			target := next[step]
			step++
			waiting = true
			_, err := parent.Post(ctx, func() error {
				// Account for the actual monitor's non-client area, which
				// doesn't change when injecting a synthetic message.
				var frame, client winRect
				call("GetWindowRect", hwnd, uintptr(unsafe.Pointer(&frame)))
				call("GetClientRect", hwnd, uintptr(unsafe.Pointer(&client)))
				frame.R += int32(scale(width, target)) - client.R
				frame.B += int32(scale(height, target)) - client.B
				call("SendMessageW", hwnd, 0x2e0, uintptr(target|target<<16), uintptr(unsafe.Pointer(&frame)))
				return nil
			})
			return img, err
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Run(ctx); err != nil || step != len(next) || !childPainted {
		t.Fatal(err, step, childPainted)
	}
	if call("AreDpiAwarenessContextsEqual", before, call("GetThreadDpiAwarenessContext")) == 0 {
		t.Fatal("thread DPI context leaked")
	}
}
