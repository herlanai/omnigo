package liquidclass_test

import (
	"image/color"
	"math"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	lc "github.com/herlanai/omnigo/omniui/plugins/liquidclass"
)

// Exercise a real open transition. An already-open initial tree skips arrival.
// Measure the visible edges in the rendered frame, not the final layout box:
// an expanding rectangular clip can look perfect once the last frame settles.
func TestListboxRoundedThroughoutArrival(t *testing.T) {
	for _, tc := range []struct {
		dark, above bool
		scale       float64
	}{
		{false, false, 1}, {true, true, 1.25}, {false, true, 2},
	} {
		s := newOverlayScene(t, tc.dark)
		bg := color.NRGBA{R: 12, G: 108, B: 192, A: 255}
		if tc.dark {
			bg.R = 246
		}
		state := ui.SelectState{Value: "a"}
		opts := []ui.Option{{ID: "a", Label: "Paris"}, {ID: "b", Label: "London"}, {ID: "c", Label: "Oslo"}}
		mount := func() {
			field := lc.Select("city", "City", &state, opts).Width(238)
			root := ui.Column("root", field).Padding(36)
			if tc.above {
				root.BoxLayout(ui.BoxLayout{Justify: ui.BoxEnd, AlignItems: ui.BoxEnd})
			}
			s.check(s.Mount(root.PaintSurface(func(p *ui.Painter, r ui.Rect) { p.Fill(r, bg, 0) })))
		}
		mount()
		s.check(s.Advance(time.Second))
		s.key("city/trigger", "Down")
		mount()
		panel, field := s.box("city/popup"), s.box("city")
		gap := panel.Y - field.Y - field.H
		if tc.above {
			gap = field.Y - panel.Y - panel.H
		}
		if panel.W != field.W || panel.X != field.X || gap != 7 {
			t.Fatalf("panel %+v does not match field %+v, gap %.1f", panel, field, gap)
		}
		for _, ms := range []int{0, 16, 32, 64, 112, 220, 320} {
			s.check(s.Advance(time.Second + time.Duration(ms)*time.Millisecond))
			im, err := s.RenderScaled(tc.scale, nil)
			s.check(err)
			delta := func(x, y float64) float64 {
				c := im.RGBAAt(int(x*tc.scale), int(y*tc.scale))
				return math.Abs(float64(c.R) - float64(bg.R))
			}
			if ms == 0 {
				if delta(panel.X+panel.W/2, panel.Y+5) != 0 || delta(panel.X+panel.W/2, panel.Y+panel.H-5) != 0 {
					t.Fatal("visible strip before the fade started")
				}
				continue
			}
			x, y := panel.X+panel.W/2, panel.Y+panel.H/2
			contrast := delta(x, y)
			if contrast < 20 {
				t.Fatalf("missing panel at %dms, contrast %.0f", ms, contrast)
			}
			// Scan from outside, avoiding the 7 DIP gap to the trigger.
			l, r := panel.X-3, panel.X+panel.W+3
			top, bottom := panel.Y-4, panel.Y+panel.H+4
			for l < x && delta(l, y) < contrast*.5 {
				l++
			}
			for r > x && delta(r, y) < contrast*.5 {
				r--
			}
			for top < y && delta(x, top) < contrast*.5 {
				top++
			}
			for bottom > y && delta(x, bottom) < contrast*.5 {
				bottom--
			}
			if r-l < panel.W*.91 || bottom-top < panel.H*.8 {
				t.Fatalf("cut panel at %dms: %.0fx%.0f, layout %+v", ms, r-l, bottom-top, panel)
			}
			for _, cx := range []float64{l + 3, r - 3} {
				for _, cy := range []float64{top + 3, bottom - 3} {
					if d := delta(cx, cy); d > contrast*.36 {
						t.Fatalf("square corner (%.1f,%.1f) at %dms, scale %.2f: %.1f/%.1f", cx, cy, ms, tc.scale, d, contrast)
					}
				}
			}
			if s.box("city/popup") != panel || s.Focused() != "city/option/a" {
				t.Fatal("paint animation changed the input targets")
			}
		}
		if s.NeedsAnimation() {
			t.Fatal("popup did not settle")
		}
	}
}

// A forwarded editor keeps its caret and focus, but the composite field
// paints the only outline. The clear/toggle button still has its own cue.
func TestComboboxSingleOutlineAndInterruptedOpen(t *testing.T) {
	s := newOverlayScene(t, true)
	state := &ui.ComboboxState{}
	items := []ui.Option{{ID: "a", Label: "Amsterdam"}, {ID: "b", Label: "Barcelona"}}
	mount := func() { s.mount(lc.Combobox("city", "City", state, items, nil).Width(238)) }
	mount()
	s.key("city/field/input", "Down")
	mount()
	panel, field := s.box("city/field/popup"), s.box("city")
	if panel.X != field.X || panel.W != field.W || panel.Y != field.Y+field.H+7 {
		t.Fatalf("popup %+v is not aligned to the whole field %+v", panel, field)
	}
	s.check(s.Advance(32 * time.Millisecond))
	im, err := s.RenderScaled(2, nil)
	s.check(err)
	// The focus color should appear only on the 1.5 DIP outer lip and
	// never between the text field and the separate disclosure button.
	focus := lc.Theme(true).Focus
	blue := func(x, y int) bool {
		c := im.RGBAAt(x, y)
		return c.B == focus.B && c.R == focus.R && c.G == focus.G
	}
	x := int((field.X + field.W/2) * 2)
	if !blue(x, int(field.Y*2)+1) {
		t.Fatal("missing outer focus indicator")
	}
	for y := int((field.Y + 2) * 2); y < int((field.Y+field.H-2)*2); y++ {
		if blue(x, y) {
			t.Fatal("second focus indicator inside the field")
		}
	}
	s.check(s.Key(ui.KeyEvent{Key: "Escape"}))
	mount()
	if _, open := s.Bounds("city/field/popup"); open || state.Open || s.Focused() != "city/field/input" {
		t.Fatal("interrupted popup retained a layer or lost the editor")
	}
	s.key("city/field/input", "Down")
	mount()
	s.check(s.Advance(64 * time.Millisecond))
	s.render()
	s.check(s.Key(ui.KeyEvent{Key: "Enter"}))
	mount()
	if state.Open || state.Value != "a" {
		t.Fatal("reopened popup could not select during entry")
	}
}
