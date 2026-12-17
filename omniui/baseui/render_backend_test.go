package baseui

import (
	"errors"
	"image"
	"image/color"
	"testing"

	"github.com/herlanai/omnigo/omniui/baseui/internal/paintcmd"
)

type testRenderer func(*image.RGBA, paintcmd.Frame) error

func (r testRenderer) RenderControls(dst *image.RGBA, frame paintcmd.Frame) error {
	return r(dst, frame)
}

type limitedRenderer struct{ testRenderer }

func (limitedRenderer) SupportsControlSize(w, h int) bool { return w <= 100 && h <= 100 }
func TestOversizeFrameUsesCPUAndRestoresRenderer(t *testing.T) {
	s, err := NewSurface(100, 80, NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	mount(t, s, Text("label", "hello"))
	calls := 0
	s.SetRenderer(limitedRenderer{func(*image.RGBA, paintcmd.Frame) error { calls++; return nil }})
	if _, err := s.RenderScaled(2, nil); err != nil || calls != 0 {
		t.Fatalf("oversized frame: calls=%d err=%v", calls, err)
	}
	if _, err := s.Render(); err != nil || calls != 1 {
		t.Fatalf("normal frame: calls=%d err=%v", calls, err)
	}
}

// Exercise the real Painter path on CI without a display or driver.
func TestRendererBatches(t *testing.T) {
	s, err := NewSurface(100, 80, NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	calls, passes := 0, 0
	source := image.NewRGBA(image.Rect(0, 0, 2, 1))
	if err = s.Mount(Canvas("art", "art", func(p *Painter, r Rect) {
		calls++
		p.Fill(r, p.Theme().Surface, 4)
		p.Line(2, 2, 8, 8, 1, p.Theme().Accent)
		p.Text(8, 18, "A", p.Theme().Text)
		if got := p.Snapshot(r).NRGBAAt(0, 0); got.G != 42 {
			t.Fatalf("snapshot %v", got)
		}
		source.SetRGBA(0, 0, color.RGBA{R: 77, A: 255})
		p.Image(r, source, 3)
		source.SetRGBA(0, 0, color.RGBA{})
	}).Width(100).Height(80)); err != nil {
		t.Fatal(err)
	}
	s.SetRenderer(testRenderer(func(dst *image.RGBA, f paintcmd.Frame) error {
		passes++
		if passes%2 == 1 {
			if len(f.Commands) != 3 || f.Commands[0].Kind != paintcmd.Shape || f.Commands[1].Kind != paintcmd.Segment || f.Commands[2].Kind != paintcmd.Glyph || len(f.Atlas) == 0 {
				t.Fatal("invalid drawing order", f.Commands)
			}
			dst.SetRGBA(0, 0, color.RGBA{G: 42, A: 255})
		} else {
			if len(f.Commands) != 2 || f.Commands[0].Kind != paintcmd.Bitmap || f.Commands[1].Kind != paintcmd.MappedBitmap || f.Atlas[1] != 42 || f.Atlas[f.Commands[1].Offset] != 77 {
				t.Fatal("unexpected texture lifetime")
			}
		}
		return nil
	}))
	for range 2 {
		if _, err = s.Render(); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 2 || passes != 4 {
		t.Fatal(calls, passes)
	}
}

func TestRendererFailureDoesNotReplayCanvas(t *testing.T) {
	s, err := NewSurface(64, 64, NewTheme(true))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	calls := 0
	if err = s.Mount(Canvas("art", "art", func(p *Painter, r Rect) { calls++; p.Fill(r, p.Theme().Accent, 2) })); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("device failure")
	s.SetRenderer(testRenderer(func(*image.RGBA, paintcmd.Frame) error { return failure }))
	if _, err = s.Render(); !errors.Is(err, failure) || calls != 1 {
		t.Fatalf("error %v calls %d", err, calls)
	}
	s.SetRenderer(nil)
	if _, err = s.Render(); err != nil || calls != 2 {
		t.Fatal(err, calls)
	}
}
