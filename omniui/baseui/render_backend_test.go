package baseui

import (
	"bytes"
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

func TestShadeStrokeMatchesClippedStrokeAndAtlas(t *testing.T) {
	for _, scale := range []float64{1, 1.25, 2, 3} {
		for _, radius := range []float64{0, 10.5, 64} {
			r := Rect{X: 3.5, Y: 4, W: 180, H: 92}
			rect := image.Rect(0, 0, int(200*scale), int(100*scale))
			p := Painter{clip: Rect{X: 3.75, Y: 6.3, W: 179, H: 93}, scale: scale}
			plain := image.NewRGBA(rect)
			p.image = plain
			c := color.NRGBA{R: 255, G: 220, B: 112, A: 151}
			p.Stroke(r, c, radius, .95)
			p.image = image.NewRGBA(rect)
			p.ShadeStroke(r, radius, .95, func(_, _ float64) color.NRGBA { return c })
			if !bytes.Equal(plain.Pix, p.image.Pix) {
				t.Fatalf("different border coverage at scale %g radius %g", scale, radius)
			}
			shade := func(u, v float64) color.NRGBA {
				if u < 0 || u > 1 || v < 0 || v > 1 {
					t.Fatal("invalid coordinates", u, v)
				}
				return color.NRGBA{R: uint8(255 * u), B: uint8(255 * v), A: 170}
			}
			target := image.NewRGBA(rect)
			p.image = target
			p.ShadeStroke(r, radius, .95, shade)
			got := image.NewRGBA(rect)
			p.image, p.batch = got, &paintBatch{dst: got}
			p.ShadeStroke(r, radius, .95, shade)
			frame := p.batch.frame
			if radius < 12 && len(frame.Atlas) >= len(got.Pix)/2 {
				t.Fatal("thin stroke reserved the full panel")
			}
			for _, op := range frame.Commands {
				if op.Kind != paintcmd.Bitmap {
					t.Fatal("unexpected stroke command", op.Kind)
				}
				for y := 0; y < op.Rows; y++ {
					dst := got.PixOffset(int(op.Box[0]), int(op.Box[1])+y)
					stride := 4 * op.Stride
					src := op.Offset + y*stride
					copy(got.Pix[dst:dst+stride], frame.Atlas[src:src+stride])
				}
			}
			for i, want := range target.Pix {
				if got.Pix[i] != want {
					t.Fatalf("atlas seam at scale %g radius %g pixel (%d,%d): got %d, want %d", scale, radius, i%target.Stride/4, i/target.Stride, got.Pix[i], want)
				}
			}
		}
	}
}

func TestStackedBackdropReadbackAndFinalPresentation(t *testing.T) {
	s, err := NewSurface(80, 80, NewTheme(true))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	passes, calls := 0, 0
	// Simulate the initial background, then require every resume to start
	// with that buffer. The final upload must include subsequent CPU paint.
	s.SetRenderer(testRenderer(func(dst *image.RGBA, f paintcmd.Frame) error {
		passes++
		if passes == 1 {
			dst.SetRGBA(4, 4, color.RGBA{R: 1, A: 255})
		} else {
			if len(f.Commands) == 0 || f.Commands[0].Kind != paintcmd.Bitmap {
				t.Fatal("missing preceding layers")
			}
			copy(dst.Pix, f.Atlas[:len(dst.Pix)])
		}
		if f.Final && (dst.RGBAAt(4, 74).R != 9 || dst.RGBAAt(4, 4).R != 1) {
			t.Fatal("final upload lost software paint")
		}
		return nil
	}))
	var children []*Element
	for i := 0; i < 8; i++ {
		children = append(children, Canvas(string(rune('a'+i)), "", func(p *Painter, r Rect) {
			calls++
			// Each entry samples a different strip of the composited frame.
			if p.Snapshot(r) == nil {
				t.Fatal("missing snapshot")
			}
			if i == 7 {
				p.Fill(r, color.NRGBA{R: 9, A: 255}, 0)
			}
		}).Height(10))
	}
	mount(t, s, Column("root", children...).Gap(0))
	dst, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	if calls != 8 || passes > 4 || dst.RGBAAt(4, 74).R != 9 {
		t.Fatalf("calls %d passes %d final %v", calls, passes, dst.RGBAAt(4, 74))
	}
}
