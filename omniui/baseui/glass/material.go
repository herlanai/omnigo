package glass

import (
	optics "github.com/herlanai/omnigo/omniui/plugins/glass"
	"image"
	"image/color"
	"math"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

var (
	white = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	ink   = color.NRGBA{R: 9, G: 15, B: 34, A: 255}
)

func paint(p *ui.Painter, s ui.SurfaceAppearance) bool {
	return paintMaterial(p, s, Regular)
}

func paintMaterial(p *ui.Painter, s ui.SurfaceAppearance, material Material) bool {
	if s.Fill.A == 0 {
		return false // Unselected segments, ghost actions and links stay transparent.
	}
	t := p.Theme()
	dark := t.Background.R < t.Text.R
	input := s.Kind == ui.InputKind || s.Kind == ui.TextareaKind
	large := s.Kind == ui.CardKind || s.Kind == ui.ModalKind || s.Kind == ui.PopupKind
	filledAction := (s.Kind == ui.ButtonKind || s.Kind == ui.BadgeKind) && s.Variant == ui.Primary && !s.Selected
	checkedFill := s.Checked && s.Kind != ui.RadioKind
	accented := s.Part == ui.SurfaceValue || s.Part == ui.SurfaceBody && (checkedFill || filledAction)
	radius := s.Radius
	if s.Kind == ui.ButtonKind && radius == 0 {
		radius = 8 // Keep generated menu rows legible on square base themes.
	}
	top, bottom, rim := color.NRGBA{R: 255, G: 255, B: 255, A: 211},
		color.NRGBA{R: 220, G: 232, B: 252, A: 154}, .69
	if dark {
		top, bottom, rim = color.NRGBA{R: 69, G: 83, B: 116, A: 218},
			color.NRGBA{R: 24, G: 32, B: 53, A: 210}, .34
	}
	switch {
	case accented:
		// Leave the interior close to the theme's accent for label contrast.
		top, bottom = mix(t.Accent, t.AccentText, .10), t.Accent
		if s.Disabled {
			top, bottom = mix(top, t.Background, .45), mix(bottom, t.Background, .45)
		}
		rim = .34
	case s.Selected:
		top, bottom = mix(t.Surface, t.Focus, .09), mix(t.Surface, t.Focus, .17)
	case s.Part == ui.SurfaceThumb:
		top, bottom = white, color.NRGBA{R: 201, G: 216, B: 241, A: 255}
		if s.Kind == ui.SwitchKind && s.Checked && dark {
			top, bottom = mix(t.AccentText, white, .14), t.AccentText
		}
	case s.Part == ui.SurfaceTrack:
		top, bottom, rim = mix(bottom, ink, .22), top, rim*.55
	case s.Variant == ui.Destructive:
		top, bottom = mix(top, t.Danger, .12), mix(bottom, t.Danger, .16)
	case input || s.Kind == ui.PopupKind:
		top, bottom = mix(t.Surface, t.Text, .025), t.Surface
		top.A, bottom.A = 235, 216
	case large:
		top.A, bottom.A = 156, 100
		if dark {
			top.A, bottom.A = 168, 138
		}
	}
	if s.Pressed {
		top, bottom = mix(top, t.Text, .13), mix(bottom, t.Text, .13)
	} else if s.Focused && s.Kind == ui.ButtonKind && !accented {
		top, bottom = mix(top, t.Focus, .18), mix(bottom, t.Focus, .18)
	} else if s.Hovered {
		top, bottom = mix(top, t.Focus, .09), mix(bottom, t.Focus, .09)
	}
	if s.Disabled {
		top.A, bottom.A = top.A/2, bottom.A/2
		rim /= 2
	}
	// Take a single logical-resolution snapshot before painting. Frost large
	// surfaces once, then bend the samples toward the center at the rim.
	var backdrop *image.NRGBA
	if material == Opaque {
		top, bottom = t.Surface, mix(t.Surface, t.Text, .035)
		top.A, bottom.A = 255, 255
	}
	if large && material != Opaque && !s.Disabled {
		if src := p.Snapshot(s.Bounds); src != nil {
			if material == Clear {
				backdrop = src
				top.A, bottom.A = 100, 60
			} else {
				backdrop = optics.Blur(src, 4)
			}
		}
	}
	// Rasterization visits pixels row by row. Reuse the vertical tint across a scanline.
	lastV := -1.
	var rowTint color.NRGBA
	p.ShadeRounded(s.Bounds, radius, func(u, v, edge float64) color.NRGBA {
		if lastV != v {
			rowTint = mix(top, bottom, v)
			lastV = v
		}
		fill := rowTint
		if backdrop != nil && !backdrop.Bounds().Empty() {
			b := backdrop.Bounds()
			bend := 7 * max(0, 1+edge/12)
			x := max(0, min(b.Dx()-1, int(u*float64(b.Dx())+(1-2*u)*bend)))
			y := max(0, min(b.Dy()-1, int(v*float64(b.Dy())+(1-2*v)*bend)))
			sample := backdrop.NRGBAAt(x, y)
			if sample.A == 255 {
				fill = mix(sample, fill, float64(fill.A)/255)
				fill.A = 255
			}
		}
		// The highlight is strongest at the top left, with a reflected
		// highlight at the opposite edge. The band is measured in DIP.
		if edge <= -1.8 {
			return fill
		}
		rimWeight := min(1, max(0, 1+edge/1.8))
		light := rim * rimWeight * (.25 + .75*math.Abs(1-u-v))
		reflection := .32 * rim * rimWeight * u * v
		fill = mix(fill, white, light+reflection)
		return mix(fill, ink, .30*rimWeight*v*(1-.75*u))
	})
	if s.Invalid || input && s.Focused && !s.Disabled {
		p.Stroke(s.Bounds, s.Border, radius, 1)
	} else if input || s.Kind == ui.CheckboxKind || s.Kind == ui.RadioKind {
		border := t.Text
		border.A = 52
		if s.Disabled {
			border.A /= 2
		}
		p.Stroke(s.Bounds, border, radius, 1)
	}
	return true
}

func mix(a, b color.NRGBA, amount float64) color.NRGBA {
	channel := func(x, y uint8) uint8 {
		return uint8(math.Round(float64(x) + (float64(y)-float64(x))*amount))
	}
	return color.NRGBA{R: channel(a.R, b.R), G: channel(a.G, b.G), B: channel(a.B, b.B), A: channel(a.A, b.A)}
}
