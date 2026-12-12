//go:build windows && (amd64 || arm64)

package nativewindow

import (
	"context"
	"fmt"
	"image"
	"os"
	"testing"
	"time"
	"unsafe"

	"github.com/herlanai/omnigo/omniwindow"
)

// This checks IMM's saved geometry, independently of how an installed IME
// chooses to display a particular candidate list.
func TestNativeWin32CaretAndResize(t *testing.T) {
	if os.Getenv("OMNIGO_NATIVE_TEST") != "1" {
		t.Skip("requires an interactive Windows desktop with IMM")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var win *Window
	var checked int
	caret := image.Rect(33, 41, 35, 61)
	const width, height = 423, 217
	w, err := New(Options{
		Window: omniwindow.WindowOptions{Width: 360, Height: 180},
		Ready: func(w *Window) error {
			win = w
			call("SetFocus", w.HWND())
			if call("GetFocus") != w.HWND() {
				return fmt.Errorf("window failed to acquire focus")
			}
			return nil
		},
		TextInputRect: func() image.Rectangle { return caret },
		Paint: func(x, y int) (*image.RGBA, error) {
			frame := image.NewRGBA(image.Rect(0, 0, x, y))
			switch {
			case checked == 0:
				checked++
				_, err := win.Post(ctx, func() error {
					checkIMMPosition(t, win.HWND(), caret)
					call("SetFocus", 0)
					if call("GetFocus") == win.HWND() {
						t.Error("window still focused")
					}
					caret = image.Rect(132, 83, 134, 106)
					_, err := win.SetContentBounds(ctx, Bounds{X: 80, Y: 100, Width: width, Height: height})
					return err
				})
				return frame, err
			case checked == 1 && x == width && y == height:
				checked++
				_, err := win.Post(ctx, func() error {
					hwnd := win.HWND()
					var client winRect
					if call("GetClientRect", hwnd, uintptr(unsafe.Pointer(&client))) == 0 || client != (winRect{0, 0, width, height}) {
						t.Errorf("unexpected client geometry %+v", client)
					}
					call("SetFocus", hwnd)
					if call("GetFocus") != hwnd {
						t.Error("focus was not restored")
					}
					checkIMMPosition(t, hwnd, caret)
					t.Logf("client %dx%d, window DPI %d", x, y, call("GetDpiForWindow", hwnd))
					checked++
					_, err := win.Close(ctx)
					return err
				})
				return frame, err
			}
			return frame, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Run(ctx); err != nil || checked != 3 {
		t.Fatal(err, checked)
	}
}

func checkIMMPosition(t *testing.T, hwnd uintptr, r image.Rectangle) {
	t.Helper()
	ic := immcall("ImmGetContext", hwnd)
	if ic == 0 {
		t.Error("missing IMM context")
		return
	}
	defer immcall("ImmReleaseContext", hwnd, ic)
	var composition struct {
		Style uint32
		Point winPoint
		Area  winRect
	}
	var candidate struct {
		Index, Style uint32
		Point        winPoint
		Area         winRect
	}
	expect := winRect{int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y)}
	if immcall("ImmGetCompositionWindow", ic, uintptr(unsafe.Pointer(&composition))) == 0 || composition.Style != 2 || composition.Point != (winPoint{expect.L, expect.T}) {
		t.Errorf("composition %+v, caret %v", composition, r)
	}
	if immcall("ImmGetCandidateWindow", ic, 0, uintptr(unsafe.Pointer(&candidate))) == 0 || candidate.Style != 0x80 || candidate.Point != (winPoint{expect.L, expect.B}) || candidate.Area != expect {
		t.Errorf("candidate %+v, caret %v", candidate, r)
	}
}
