package glass

import (
	"image/color"
	"math"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/internal/optics"
)

func paint(p *ui.Painter, s ui.SurfaceAppearance) bool {
	return paintMaterial(p, s, Regular)
}

func tint(c color.NRGBA, alpha uint8) color.NRGBA {
	c.A = alpha
	return c
}

// Use a light wash for raised controls on dark backgrounds. Stacking
// multiple opaque, near-black surface tints hides the underlying color.
func controlTint(t ui.Theme) color.NRGBA {
	if t.Surface.R < t.Text.R {
		return tint(t.Text, 22)
	}
	return tint(t.Surface, 72)
}

func paintMaterial(p *ui.Painter, s ui.SurfaceAppearance, material Material) bool {
	if s.Fill.A == 0 {
		return false
	}
	t := p.Theme()
	r := s.Bounds
	if r.W <= 0 || r.H <= 0 {
		return true
	}
	input := s.Kind == ui.InputKind || s.Kind == ui.TextareaKind
	panel := s.Kind == ui.CardKind || s.Kind == ui.ModalKind || s.Kind == ui.PopupKind
	primary := (s.Kind == ui.ButtonKind || s.Kind == ui.BadgeKind) && s.Variant == ui.Primary && !s.Selected
	lens := optics.Lens{Radius: s.Radius, Tint: controlTint(t), Bend: 8 + 4*s.Pressure}
	if panel && material == Opaque {
		p.Fill(r, tint(t.Surface, 255), s.Radius)
		p.Stroke(r, tint(t.Text, 34), s.Radius, 1)
		return true
	}

	switch {
	case s.Part == ui.SurfaceTrack || s.Part == ui.SurfaceValue:
		return paintTrack(p, s, t.Accent)
	case s.Part == ui.SurfaceThumb:
		// The track is already on the canvas, so the cap magnifies it.
		// Enlarge only the painted shape, retaining the original drag range.
		swell := max(0, s.Pressure)
		growX, growY := 1.5+6*swell, 1+2*swell
		if s.Kind == ui.SwitchKind {
			swell = max(swell, 4*s.Selection*(1-s.Selection))
			growX, growY = 2.8*swell, 1.2*swell
		}
		clip := p.Clip()
		growX = max(0, min(growX, r.X-clip.X, clip.X+clip.W-r.X-r.W))
		growY = max(0, min(growY, growX, r.Y-clip.Y, clip.Y+clip.H-r.Y-r.H))
		r.X, r.Y = r.X-growX, r.Y-growY
		r.W, r.H = r.W+2*growX, r.H+2*growY
		lens.Radius, lens.Bend = r.H/2, 4+3*swell
		// Keep a bright cap on saturated tracks, but retain theme
		// contrast when a switch uses a very light accent.
		capColor := s.Fill
		if s.Kind == ui.SwitchKind && 3*int(t.Accent.R)+6*int(t.Accent.G)+int(t.Accent.B) < 1840 {
			capColor = color.NRGBA{R: 255, G: 255, B: 255}
		}
		lens.Tint = tint(capColor, uint8(166-100*swell))
		lens.Magnification = 1.18 + .66*swell
		lens.Elevation = 1.8
	case panel:
		lens.Bend, lens.Blur, lens.Elevation = 23, 7, 2
		lens.Tint = tint(t.Surface, 68)
		if material == Clear {
			lens.Tint.A, lens.Blur = 28, 0
		}
		if s.Kind == ui.ModalKind || s.Kind == ui.PopupKind {
			lens.Tint.A, lens.Blur = 170, 9
			lens.Elevation = 0
		}
	case s.Kind == ui.SwitchKind || s.Kind == ui.CheckboxKind:
		base := controlTint(t)
		if s.Kind == ui.SwitchKind {
			base = tint(t.Text, 66)
		}
		lens.Tint = mix(base, tint(t.Accent, 240), s.Selection)
		lens.Bend = 3 + 1.5*s.Pressure
	case primary:
		lens.Tint = tint(t.Accent, 244)
	case s.Selected:
		lens.Tint = tint(mix(t.Surface, t.Accent, .20), 214)
	case input:
		lens.Tint, lens.Blur = tint(t.Surface, 94), 2
	case s.Variant == ui.Destructive:
		lens.Tint = tint(mix(t.Surface, t.Danger, .12), 185)
	}

	if s.Disabled {
		p.Fill(r, tint(lens.Tint, lens.Tint.A/2), lens.Radius)
		p.Stroke(r, tint(t.Text, 26), lens.Radius, 1)
		return true
	}
	if (s.Hovered || s.Pressed) && !panel && !s.ReadOnly {
		if !t.ReduceMotion {
			lens.Light = max(0, min(1, (s.PointerX-r.X)/r.W))
			lens.Lit = true
		}
		if s.Pressed {
			lens.Tint = mix(lens.Tint, t.Text, .10)
		} else if s.Part != ui.SurfaceThumb {
			lens.Tint = mix(lens.Tint, t.Focus, .075)
		}
	}
	if s.Kind == ui.ButtonKind {
		press := s.Pressure
		lens.Elevation = 2.5 - 1.4*press
		inset := min(r.H/10, 1.6) * press
		r.X, r.Y = r.X+inset, r.Y+inset
		r.W, r.H = r.W-2*inset, r.H-2*inset
	}
	if s.Invalid && s.Arrival < 1 {
		r.X += 3.5 * math.Sin(6*math.Pi*s.Arrival) * (1 - s.Arrival)
	}
	lens.Paint(p, r)
	if s.Invalid || input && s.Focused {
		p.Stroke(r, s.Border, lens.Radius, 1.5)
	}
	return true
}

// The selection is a single moving lens underneath all the labels. A
// per-button painter would clip the moving part at each tab boundary.
func paintSegments(p *ui.Painter, s ui.SurfaceAppearance) bool {
	if s.Kind != ui.RowKind {
		if s.Selected || !s.Hovered {
			return true
		}
		p.Fill(s.Bounds, tint(p.Theme().Text, 16), s.Bounds.H/2)
		return true
	}
	// A tab list also requests its default filled track after the empty
	// row surface. Both Tabs and NavigationMenu draw on the row pass.
	if s.Fill.A != 0 {
		return true
	}
	t := p.Theme()
	track := optics.Lens{Radius: s.Bounds.H / 2, Bend: 6, Tint: tint(t.Surface, 78)}
	track.Paint(p, s.Bounds)
	if r := s.Indicator; r.W > 0 {
		fill := t.Surface
		if t.Background.R < t.Text.R {
			fill = mix(t.Surface, t.Text, .48)
		}
		optics.Lens{Radius: r.H / 2, Bend: 8, Elevation: 1.4, Tint: tint(fill, 126)}.Paint(p, r)
	}
	return true
}

func mix(a, b color.NRGBA, amount float64) color.NRGBA {
	channel := func(x, y uint8) uint8 {
		return uint8(math.Round(float64(x) + (float64(y)-float64(x))*amount))
	}
	return color.NRGBA{R: channel(a.R, b.R), G: channel(a.G, b.G), B: channel(a.B, b.B), A: channel(a.A, b.A)}
}

func paintTrack(p *ui.Painter, s ui.SurfaceAppearance, accent color.NRGBA) bool {
	r, t := s.Bounds, p.Theme()
	height := min(r.H, 4)
	r.Y += (r.H - height) / 2
	r.H = height
	fill := accent
	if s.Part == ui.SurfaceTrack {
		fill = tint(t.Text, 48)
	}
	if s.Disabled {
		fill.A /= 2
	}
	p.ShadeRounded(r, height/2, func(_, v, _ float64) color.NRGBA {
		if v < .5 {
			return mix(fill, color.NRGBA{R: 255, G: 255, B: 255, A: fill.A}, .30*(.5-v))
		}
		return mix(fill, color.NRGBA{A: fill.A}, .16*(v-.5))
	})
	return true

}
