//go:build linux && (amd64 || arm64)

package nativewindow

import (
	"context"
	"image"
	"os"
	"slices"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/herlanai/omnigo/omniwindow"
)

// Invoke the actual C ABI trampolines. No locale, DISPLAY or installed IME
// is needed to test incremental replacement, cancellation and stale callbacks.
func TestXIMPreedit(t *testing.T) {
	w := &xhost{window: 42}
	ximWindows.Store(w.window, w)
	defer ximWindows.Delete(w.window)
	f := ximFunctions()
	var start func(uintptr, uintptr, uintptr) int32
	var draw func(uintptr, uintptr, *ximDraw)
	var done func(uintptr, uintptr, uintptr)
	var caret func(uintptr, uintptr, *int32)
	purego.RegisterFunc(&start, f[0])
	purego.RegisterFunc(&draw, f[1])
	purego.RegisterFunc(&done, f[2])
	purego.RegisterFunc(&caret, f[3])
	if start(1, 42, 0) != maxPreedit {
		t.Fatal("start")
	}
	first := []byte("ni好😀")
	draw(1, 42, &ximDraw{text: &ximText{length: 4, data: unsafe.Pointer(&first[0])}})
	first[0] = 'x'
	wide := []rune("你")
	draw(1, 42, &ximDraw{remove: 2, text: &ximText{length: 1, wide: 1, data: unsafe.Pointer(&wide[0])}})
	wide[0] = 'x'
	var pos int32
	caret(1, 42, &pos)
	if pos != 3 {
		t.Fatal("caret", pos)
	}
	draw(1, 42, &ximDraw{first: 1, remove: 1, text: &ximText{length: 1}})
	draw(1, 42, &ximDraw{first: -1, remove: 1})
	draw(1, 42, &ximDraw{first: 1, remove: 99})
	draw(1, 42, &ximDraw{first: 2, remove: 1})
	done(1, 42, 0)
	done(1, 42, 0)
	ximWindows.Delete(w.window)
	draw(1, 42, &ximDraw{text: &ximText{length: 1, data: unsafe.Pointer(&first[0])}})
	var got []string
	for _, e := range w.events {
		if e.Kind != "composition" {
			t.Fatal("unexpected commit", e)
		}
		got = append(got, e.Text)
	}
	if !slices.Equal(got, []string{"ni好😀", "你好😀", "你好", ""}) {
		t.Fatal(got)
	}
}

// An X11 server alone cannot answer an EWMH resize request. Require a
// running window manager and observe the ConfigureNotify event it causes.
func TestNativeX11ManagedResize(t *testing.T) {
	if os.Getenv("OMNIGO_TEST_X11_WM") != "1" {
		t.Skip("requires an isolated X11 window manager")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	var window *Window
	var focused, requested, resized bool
	const width, height = 413, 227
	w, err := New(Options{
		Window: omniwindow.WindowOptions{Width: 360, Height: 180, MinWidth: 260, MinHeight: 130},
		Ready:  func(p *Window) error { window = p; return nil },
		Event: func(e Event) error {
			if e.Kind == "focus" {
				focused = true
			}
			if e.Kind == "resize" && e.Width == width && e.Height == height {
				resized = true
			}
			return nil
		},
		Paint: func(x, y int) (*image.RGBA, error) {
			img := image.NewRGBA(image.Rect(0, 0, x, y))
			if focused && !requested {
				requested = true
				_, err := window.SetContentBounds(ctx, Bounds{X: 100, Y: 100, Width: width, Height: height})
				return img, err
			}
			if resized && x == width && y == height {
				_, err := window.Close(ctx)
				return img, err
			}
			return img, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Run(ctx); err != nil || !focused || !requested || !resized {
		t.Fatal(err, focused, requested, resized)
	}
}
