package glass

import (
	"image/color"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/internal/optics"
)

// ButtonGroup shares one lens and one Tab stop between actions. The same
// arrow-key navigation skips disabled items in either orientation.
func ButtonGroup(id, label string, items []ui.ToolbarItem, vertical bool) *ui.Element {
	return ui.UniformToolbar(id, label, items, vertical).Gap(0).Padding(3).AnimateSurface(true).WithSurfacePainter(func(p *ui.Painter, s ui.SurfaceAppearance) bool {
		r, t := s.Bounds, p.Theme()
		if s.Kind == ui.ButtonKind {
			if s.Checked || s.Hovered || s.Pressed {
				c := tint(t.Text, 23)
				if s.Checked {
					c = tint(t.Accent, 76)
				}
				if s.Pressed {
					c.A += 25
				}
				p.Fill(r, c, min(14, r.H/2))
			}
			if !s.First {
				if vertical {
					p.Line(r.X+12, r.Y, r.X+r.W-12, r.Y, 1, tint(t.Text, 48))
				} else {
					p.Line(r.X, r.Y+8, r.X, r.Y+r.H-8, 1, tint(t.Text, 48))
				}
			}
			return true
		}
		inset := max(0, 1.25-s.PressWithin)
		r.X += inset
		r.Y += inset
		r.W -= 2 * inset
		r.H -= 2 * inset
		if r.W <= 0 || r.H <= 0 {
			return true
		}
		optics.Lens{Radius: min(21, r.H/2), Bend: 10, Elevation: 2, Blur: 1, Tint: controlTint(t), Lit: s.HoverWithin && !t.ReduceMotion, Light: (s.PointerX - r.X) / r.W}.Paint(p, r)
		return true
	}, true)
}

// RangeOptions describes a single adjustable value. Zero Max and Step
// default to 100 and 1 for a zero-based range. Color overrides the fill.
type RangeOptions struct {
	Min, Max, Step float64
	Color          color.NRGBA
	OnChange       func(float64)
}

func RangeSlider(id, label string, value float64, o RangeOptions) *ui.Element {
	if o.Min == 0 && o.Max == 0 {
		o.Max = 100
	}
	if o.Step == 0 {
		o.Step = 1
	}
	return Slider(id, label, value, o.Min, o.Max, o.Step, o.OnChange).WithSurfacePainter(func(p *ui.Painter, s ui.SurfaceAppearance) bool {
		if s.Part == ui.SurfaceValue && o.Color.A != 0 {
			return paintTrack(p, s, o.Color)
		}
		return paint(p, s)
	}, false)
}

func accordion(e *ui.Element) *ui.Element {
	return e.Gap(5).Padding(6).CornerRadius(22).AnimateSurface(true).WithSurfacePainter(func(p *ui.Painter, s ui.SurfaceAppearance) bool {
		if s.Kind == ui.ButtonKind && s.Disclosure {
			s.Radius = 16
			s.Fill = tint(p.Theme().Surface, 110)
			s.Selected = s.Expanded
		}
		return paint(p, s)
	}, true)
}
