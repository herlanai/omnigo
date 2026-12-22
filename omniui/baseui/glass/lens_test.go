package glass_test

import (
	"bytes"
	"image"
	"image/color"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/baseui/glass"
)

func TestClearLensDisplacesOnlyTheBevel(t *testing.T) {
	for _, scale := range []float64{1, 1.25, 2} {
		s, err := ui.NewSurface(160, 100, ui.NewTheme(false))
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		stripe := false
		panel := glass.PanelWithMaterial("lens", glass.Clear).Height(80)
		if err := s.Mount(ui.Column("scene", panel).Padding(10).PaintSurface(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, color.NRGBA{A: 255}, 0)
			if stripe {
				p.Fill(ui.Rect{X: 10, Y: 20, W: 140, H: 10}, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, 0)
			}
		})); err != nil {
			t.Fatal(err)
		}
		before, err := s.RenderScaled(scale, nil)
		if err != nil {
			t.Fatal(err)
		}
		stripe = true
		after, err := s.RenderScaled(scale, nil)
		if err != nil {
			t.Fatal(err)
		}
		// The white stripe starts 10 DIP inside the pane. It must be visible
		// again in the top bevel, with a small RGB split at its boundary.
		at := func(img *image.RGBA, y float64) color.RGBA {
			return img.RGBAAt(int(80*scale), int(y*scale))
		}
		if int(at(after, 12).R)-int(at(before, 12).R) < 90 || at(after, 16) != at(before, 16) || at(after, 24).R < 240 {
			t.Fatalf("scale %g: displaced stripe %v, gap %v, face %v", scale, at(after, 12), at(after, 16), at(after, 24))
		}
		split := false
		for y := 10.; y < 16; y += .25 {
			c := at(after, y)
			split = split || max(c.R, c.G, c.B)-min(c.R, c.G, c.B) > 12
		}
		if !split {
			t.Fatalf("no dispersion along stripe at %gx", scale)
		}
	}
}

// On flat glass, a uniform scene must stay uniform just inside the highlight.
// Sample both sides so a reflection on one side cannot hide a shadow on the other.
func TestGlassRimRetainsBackdropColor(t *testing.T) {
	for _, dark := range []bool{true, false} {
		s, err := ui.NewSurface(160, 100, ui.NewTheme(dark))
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		for _, control := range []struct {
			name string
			view *ui.Element
		}{
			{"panel", glass.Panel("pane")},
			{"clear", glass.PanelWithMaterial("pane", glass.Clear)},
			{"button", glass.Button("pane", "", nil)},
			{"primary", glass.Button("pane", "", nil).Variant(ui.Primary)},
		} {
			root := ui.Column("scene", control.view.Height(80)).Padding(10).PaintSurface(func(p *ui.Painter, r ui.Rect) {
				p.Fill(r, color.NRGBA{R: 14, G: 74, B: 151, A: 255}, 0)
			})
			if err := s.Mount(root); err != nil {
				t.Fatal(err)
			}
			for _, scale := range []float64{1, 1.25, 2} {
				img, err := s.RenderScaled(scale, nil)
				if err != nil {
					t.Fatal(err)
				}
				at := func(y float64) color.RGBA { return img.RGBAAt(int(80*scale), int(y*scale)) }
				face := at(50)
				delta := 0
				for _, y := range []float64{12, 13, 14, 15, 16, 83, 84, 85, 86, 87} {
					c := at(y)
					for _, v := range []int{int(c.R) - int(face.R), int(c.G) - int(face.G), int(c.B) - int(face.B)} {
						delta = max(delta, v, -v)
					}
				}
				if delta > 5 || int(at(10.5).R)-int(face.R) < (255-int(face.R))/5 {
					t.Errorf("%s dark=%v scale=%g: rim %v face %v, max inner color shift %d", control.name, dark, scale, at(10.5), face, delta)
				}
			}
		}
	}
}

func TestGlassPointerLightAndPressLifecycle(t *testing.T) {
	s, err := ui.NewSurface(180, 64, ui.NewTheme(true))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	clicks := 0
	mount := func(disabled, readOnly bool) {
		t.Helper()
		b := glass.Button("press", "", func() { clicks++ }).Disabled(disabled).ReadOnly(readOnly).Height(40)
		if err := s.Mount(ui.Column("root", b).Padding(12)); err != nil {
			t.Fatal(err)
		}
	}
	render := func() *image.RGBA {
		t.Helper()
		img, err := s.RenderScaled(2, nil)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	event := func(kind string, x float64) {
		t.Helper()
		if err := s.Pointer(ui.PointerEvent{Kind: kind, X: x, Y: 32}); err != nil {
			t.Fatal(err)
		}
	}
	advance := func(ms time.Duration) {
		t.Helper()
		if err := s.Advance(ms * time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
	mount(false, false)
	initial := render()
	event("move", 40)
	left := render()
	s.TakeDirty()
	event("move", 140)
	if !s.TakeDirty() || left.RGBAAt(80, 25).R <= render().RGBAAt(80, 25).R {
		t.Fatal("highlight did not follow the pointer across the same button")
	}
	before, _ := s.Bounds("press")
	event("down", 140)
	pressed := render()
	advance(75)
	mount(false, false)
	if !s.NeedsAnimation() || bytes.Equal(pressed.Pix, render().Pix) {
		t.Fatal("press did not deform the lens across remount")
	}
	if after, _ := s.Bounds("press"); before != after {
		t.Fatal("press moved hit target")
	}
	event("cancel", 140)
	if s.NeedsAnimation() || clicks != 0 || !bytes.Equal(initial.Pix, render().Pix) {
		t.Fatal("cancel left a press or highlight behind")
	}
	event("down", 60)
	advance(350)
	if s.NeedsAnimation() {
		t.Fatal("held press kept scheduling frames")
	}
	event("up", 60)
	if !s.NeedsAnimation() || clicks != 1 {
		t.Fatal("release did not spring back and invoke exactly once")
	}
	advance(650)
	if s.NeedsAnimation() {
		t.Fatal("release did not settle")
	}
	event("down", 40)
	mount(true, false)
	if s.NeedsAnimation() {
		t.Fatal("animation after disable")
	}
	event("up", 40)
	mount(false, true)
	event("down", 40)
	event("up", 40)
	if clicks != 1 || s.NeedsAnimation() {
		t.Fatal("read-only press")
	}
	mount(false, false)
	event("down", 40)
	s.SetActive(false)
	s.SetActive(true)
	if s.NeedsAnimation() {
		t.Fatal("animation resumed after suspension")
	}
	event("cancel", 40)
	mount(false, false)
	event("down", 40)
	if err := s.Mount(ui.Text("other", "")); err != nil {
		t.Fatal(err)
	}
	if s.NeedsAnimation() {
		t.Fatal("animation survived unmount")
	}
}

func TestGlassReducedMotion(t *testing.T) {
	theme := ui.NewTheme(true)
	theme.ReduceMotion = true
	s, err := ui.NewSurface(320, 120, theme)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, id := range []string{"one", "two"} {
		err = s.Mount(ui.Column("root",
			glass.SegmentedControl("modes", "Mode", id, []ui.Option{{ID: "one", Label: "One"}, {ID: "two", Label: "Two"}}, nil),
			glass.Switch("switch", "On", id == "one", nil),
			glass.Slider("slider", "Intensity", 50, 0, 100, 1, nil)))
		if err != nil {
			t.Fatal(err)
		}
		r, _ := s.Bounds("slider")
		for _, kind := range []string{"down", "up"} {
			if err := s.Pointer(ui.PointerEvent{Kind: kind, X: r.X + r.W/2, Y: r.Y + r.H/2}); err != nil {
				t.Fatal(err)
			}
			if _, ok := s.NextWakeup(); ok {
				t.Fatal("decorative animation despite reduced motion")
			}
		}
	}
}
