//go:build !android && (windows || linux) && (amd64 || arm64)

package gpu

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniwindow/nativewindow"
)

func TestNativeDirect(t *testing.T) {
	if os.Getenv("OMNIGO_TEST_DIRECT") != "1" {
		t.Skip("requires a native display")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var d *Device
	var n *nativewindow.Window
	count := 0
	w, err := nativewindow.New(nativewindow.Options{Direct: true, Ready: func(win *nativewindow.Window) error {
		n = win
		r, err := openNative(n.NativeHandle())
		if err != nil {
			return err
		}
		d = &Device{backend: r}
		checkNativePixels(t, d)
		return nil
	}, Closing: func() {
		if d != nil {
			d.Close()
		}
	}, Paint: func(width, height int) (*image.RGBA, error) {
		s, err := ui.NewSurface(width, height, ui.NewTheme(false))
		if err != nil {
			return nil, err
		}
		defer s.Close()
		s.SetRenderer(d)
		panel := ui.Canvas("pane", "Glass", func(p *ui.Painter, r ui.Rect) {
			if !p.TryGlass(r, ui.GlassMaterial{Radius: 9, Blur: 3, Bend: 2}) {
				t.Error("no device backdrop for window")
			}
		}).Width(96).Height(48)
		if err = s.Mount(ui.Column("root", ui.Text("test", fmt.Sprintf("Frame %d", count)), panel)); err != nil {
			return nil, err
		}
		direct, err := d.WithWindowFrame(width, height, func() error { _, err := s.Render(); return err })
		if err != nil {
			return nil, err
		}
		if !direct {
			return nil, errors.New("no direct frame")
		}
		count++
		if count == 2 {
			d.Trim()
		}
		if count >= 4 {
			cancel()
		} else {
			n.Invalidate()
		}
		return nil, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err = w.Run(ctx); !errors.Is(err, context.Canceled) || count < 4 {
		t.Fatal(count, err)
	}
}
