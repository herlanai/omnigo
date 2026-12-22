package baseui

import (
	"image"
	"testing"

	"github.com/herlanai/omnigo/omniui/baseui/internal/paintcmd"
)

type backdropTestRenderer struct{ testRenderer }

func (backdropTestRenderer) SupportsBackdrop() bool { return true }

func TestGlassSharesDisjointBackdrop(t *testing.T) {
	s, err := NewSurface(128, 64, NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	mount(t, s, Canvas("c", "c", func(p *Painter, r Rect) {
		p.Fill(r, p.Theme().Background, 0)
		pane := Rect{X: 4, Y: 5, W: 48, H: 52}
		for _, left := range []float64{4, 66, 36} {
			pane.X = left
			if !p.Clipped(pane).TryGlass(pane, GlassMaterial{Radius: 3, Blur: 4}) {
				t.Fatal("missing backdrop")
			}
		}
	}))
	var passes [][3]int
	d := backdropTestRenderer{func(_ *image.RGBA, f paintcmd.Frame) error {
		pass := [3]int{len(f.Commands)}
		if f.Backdrop {
			pass[1] = 1
		}
		if f.SaveBackdrop {
			pass[2] = 1
		}
		passes = append(passes, pass)
		if f.Backdrop {
			for i, c := range f.Commands {
				if c.Kind != paintcmd.Glass+paintcmd.Kind(i%2) {
					t.Fatal("wrong material order", i, c.Kind)
				}
			}
		}
		return nil
	}}
	s.SetRenderer(d)
	if _, err = s.Render(); err != nil {
		t.Fatal(err)
	}
	want := [3][3]int{{1, 0, 1}, {4, 1, 1}, {2, 1, 0}}
	if len(passes) != len(want) || [3][3]int(passes) != want {
		t.Fatalf("unexpected passes %v", passes)
	}
}

func TestGlassFallbackDoesNotChangeFrame(t *testing.T) {
	d := backdropTestRenderer{func(*image.RGBA, paintcmd.Frame) error { t.Fatal("unexpected command"); return nil }}
	b := &paintBatch{renderer: d, dst: image.NewRGBA(image.Rect(0, 0, 128, 64))}
	bounds := Rect{W: 128, H: 64}
	p := Painter{clip: bounds, scale: 1, theme: NewTheme(false), batch: b}
	if p.Clipped(Rect{W: 32, H: 30}).TryGlass(bounds, GlassMaterial{}) ||
		p.TryGlass(Rect{W: 10.5, H: 32}, GlassMaterial{}) ||
		p.TryGlass(bounds, GlassMaterial{Blur: 32}) ||
		p.TryGlass(bounds, GlassMaterial{Lit: true, Light: 2}) {
		t.Fatal("unsupported material drawn")
	}
	p.theme.Background.A = 100
	if p.TryGlass(bounds, GlassMaterial{}) {
		t.Fatal("transparent scene accepted")
	}
	p.theme = NewTheme(false)
	b.renderer = d.testRenderer
	if p.TryGlass(bounds, GlassMaterial{}) || len(b.frame.Commands) > 0 || b.resume || b.frame.SaveBackdrop || b.frame.Backdrop {
		t.Fatal("frame changed during fallback")
	}
}
