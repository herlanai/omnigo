package glass

import (
	"image/color"
	"math"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	optics "github.com/herlanai/omnigo/omniui/plugins/glass"
)

func paint(p *ui.Painter, s ui.SurfaceAppearance) bool {
	return paintMaterial(p, s, Regular)
}

func paintMaterial(p *ui.Painter, s ui.SurfaceAppearance, material Material) bool {
	if s.Fill.A == 0 {
		return false
	}
	t := p.Theme()
	input := s.Kind == ui.InputKind || s.Kind == ui.TextareaKind
	panel := s.Kind == ui.CardKind || s.Kind == ui.ModalKind || s.Kind == ui.PopupKind
	primary := (s.Kind == ui.ButtonKind || s.Kind == ui.BadgeKind) && s.Variant == ui.Primary && !s.Selected
	accented := s.Checked && s.Kind != ui.RadioKind || primary

	bounds, radius := s.Bounds, s.Radius
	fill := t.Surface
	fill.A = 190
	border := t.Text
	border.A = 34

	switch {
	case s.Part == ui.SurfaceValue || s.Part == ui.SurfaceTrack:
		height := min(bounds.H, 4)
		bounds.Y += (bounds.H - height) / 2
		bounds.H, radius = height, height/2
		fill = t.Accent
		if s.Part == ui.SurfaceTrack {
			fill = t.Text
			fill.A = 48
		}
		border.A = 0
	case s.Part == ui.SurfaceThumb:
		fill = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		if s.Kind == ui.SwitchKind && s.Checked {
			fill = t.AccentText
		}
		border = color.NRGBA{A: 48}
	case panel:
		fill.A = 198
		switch material {
		case Clear:
			fill.A = 76
		case Opaque:
			fill.A = 255
		case Regular:
			if !s.Disabled {
				if src := p.Snapshot(bounds); src != nil {
					p.Image(bounds, optics.Blur(src, 4), radius)
				}
			}
		}
	case accented:
		fill = t.Accent
		border.A = 0
	case s.Selected:
		fill = mix(t.Surface, t.Text, .025)
		if t.Background.R < t.Text.R {
			fill = mix(t.Surface, t.Text, .20)
		}
	case s.Kind == ui.SwitchKind:
		fill = t.Text
		fill.A = 65
	case input:
		fill.A = 216
		border.A = 52
	case s.Variant == ui.Destructive:
		fill = mix(t.Surface, t.Danger, .10)
	case s.Kind == ui.RowKind:
		fill = t.Text
		fill.A = 20
	}
	// Composite controls construct their own buttons and segmented backgrounds.
	if s.Kind == ui.ButtonKind || s.Kind == ui.RowKind {
		radius = min(radius, 7)
	}
	if s.Pressed {
		fill = mix(fill, t.Text, .13)
	} else if s.Hovered && !panel {
		fill = mix(fill, t.Focus, .10)
	}
	if s.Invalid || input && s.Focused {
		border = s.Border
	}
	if s.Disabled {
		fill.A /= 2
		border.A /= 2
	}
	p.Fill(bounds, fill, radius)
	if border.A != 0 {
		p.Stroke(bounds, border, radius, 1)
	}
	return true
}

func mix(a, b color.NRGBA, amount float64) color.NRGBA {
	channel := func(x, y uint8) uint8 {
		return uint8(math.Round(float64(x) + (float64(y)-float64(x))*amount))
	}
	return color.NRGBA{R: channel(a.R, b.R), G: channel(a.G, b.G), B: channel(a.B, b.B), A: channel(a.A, b.A)}
}
