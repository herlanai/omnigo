//go:build darwin && !ios && !omnigo_cpu && (amd64 || arm64)

package host

import (
	"image/color"
	"os"
	"runtime"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestDefaultMetalWindowRenderer(t *testing.T) {
	if os.Getenv("OMNIGO_NATIVE_TEST") != "1" {
		t.Skip("opt-in Metal device test")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t.Setenv("OMNIGO_GPU", "")
	s, err := ui.NewSurface(80, 60, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var c ContentWindowOptions
	c.configureRenderer(s, openWindowGPU)
	defer c.close()
	ink := color.NRGBA{R: 42, G: 100, B: 200, A: 255}
	accelerated := false
	if err := s.Mount(ui.Canvas("gpu", "gpu", func(p *ui.Painter, r ui.Rect) {
		accelerated = p.Accelerated()
		p.Fill(r, ink, 0)
	}).Width(80).Height(60)); err != nil {
		t.Fatal(err)
	}
	var frames frameRenderer
	for _, scale := range []float64{1, 2, 2} {
		accelerated = false
		img, err := frames.pixels(s, 80, 60, scale)
		if err != nil {
			t.Fatal(err)
		}
		if got := img.RGBAAt(10, 10); !accelerated || got != color.RGBA(ink) {
			t.Fatalf("scale=%v accelerated=%v pixel=%v", scale, accelerated, got)
		}
	}
}

func TestDisplayCadence(t *testing.T) {
	var c frameCadence
	start := time.Unix(0, 0)
	for _, hz := range []int{60, 120, 90} {
		period := time.Second / time.Duration(hz)
		if got := c.delay(start, start.Add(time.Millisecond), period); got != period-time.Millisecond {
			t.Fatal("initial", got)
		}
		late := start.Add(period + time.Millisecond)
		if got := c.delay(late, late, period); got != period-time.Millisecond {
			t.Fatal("accumulated jitter", got)
		}
		if got := c.delay(late, late.Add(period), period); got != time.Millisecond {
			t.Fatal("burst", got)
		}
		start = start.Add(time.Second)
	}
}
