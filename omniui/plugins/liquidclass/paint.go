package liquidclass

import (
	"image/color"
	"math"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func paint(p *ui.Painter, a ui.SurfaceAppearance) bool { return paintFace(p, a, false) }

func paintFace(p *ui.Painter, a ui.SurfaceAppearance, prism bool) bool {
	r, t := a.Bounds, p.Theme()
	if r.W <= 0 || r.H <= 0 {
		return true
	}
	if a.Part == ui.SurfaceTrack || a.Part == ui.SurfaceValue {
		if a.Kind == ui.SliderKind {
			r.Y += (r.H - 10) / 2
			r.H = 10
		}
		rail(p, r, a.Part == ui.SurfaceValue, a.Disabled)
		return true
	}
	lit := a.Hovered && !a.Disabled && !a.ReadOnly && !t.ReduceMotion
	f := finish{radius: a.Radius, fill: milk(t), shadow: 4, light: .5, lit: lit}
	if lit {
		f.light = max(0, min(1, (a.PointerX-r.X)/r.W))
	}
	if a.Part == ui.SurfaceThumb {
		pressure := max(0, a.Pressure)
		if a.Kind == ui.SliderKind {
			width, height := r.W, r.H
			if width <= 16 {
				width, height = 20, 20
			}
			width *= 1 + .19*pressure
			height *= 1 + .17*pressure
			r = centerCap(r.X+r.W/2, r.Y+r.H/2, width, height)
			capFace(p, r, a.Disabled, pressure)
		} else {
			pressure = max(pressure, 4*a.Selection*(1-a.Selection))
			r = centerCap(r.X+r.W/2, r.Y+r.H/2, r.W*(1.07+.18*pressure), r.H*(1+.07*pressure))
			c := alpha(rgb(0xffffff), uint8(236-140*min(1, pressure)))
			if a.Disabled {
				c.A = 155
			}
			finish{fill: c, cap: true, radius: r.H / 2, shadow: 2}.draw(p, r)
		}
		return true
	}
	field := a.Kind == ui.InputKind || a.Kind == ui.TextareaKind || a.Kind == ui.RowKind
	switch a.Kind {
	case ui.ModalKind, ui.PopupKind:
		f.popup = true
		f.shadow = 9
		f.fill = alpha(rgb(0xfafcff), 225)
		if darkTheme(t) {
			f.fill = alpha(rgb(0x1c1e25), 225)
		}
		if a.Fill == t.Text {
			f.fill = alpha(t.Text, 244)
		} // Tooltip text is drawn in reverse contrast.
	case ui.CardKind:
		f.shadow = 5
		f.lit = false
		if a.Variant == ui.Secondary {
			f.fill = alpha(t.Muted, 177)
		}
	case ui.SwitchKind, ui.CheckboxKind, ui.RadioKind:
		f.shadow = 2
		off := alpha(rgb(0x687a97), 87)
		switch a.Kind {
		case ui.SwitchKind:
			on := rgb(0x25d66c)
			if r.H >= 48 {
				on = alpha(rgb(0x1ae569), 238)
			}
			f.fill = mix(off, on, a.Selection)
		case ui.CheckboxKind:
			f.fill = mix(off, rgb(0x0a86ff), a.Selection)
		case ui.RadioKind:
			f.fill = mix(alpha(rgb(0xffffff), 48), rgb(0x1581ff), a.Selection)
			if a.Disabled {
				f.fill.A /= 2
			}
			f.castShadow(p, r, r.H/2)
			p.Fill(r, f.fill, r.H/2)
			p.Stroke(r, alpha(rgb(0xffffff), 145), r.H/2, 1)
			return true
		}
	case ui.ButtonKind, ui.BadgeKind:
		if a.Variant == ui.Link {
			return true
		}
		if a.Variant == ui.Ghost && !a.Selected {
			if a.Fill.A != 0 {
				p.Fill(r, alpha(t.Text, 22), a.Radius)
			}
			return true
		}
		switch {
		case a.Selected:
			f.fill = alpha(t.Selection, 221)
			if a.Fill == t.Accent {
				f.fill = t.Accent
			}
		case a.Variant == ui.Primary:
			f.fill = t.Accent
		case a.Variant == ui.Destructive:
			f.fill = alpha(mix(t.Surface, t.Danger, .13), 223)
		case a.Variant == ui.Secondary:
			f.fill = alpha(t.Muted, 193)
		default:
			f.prism = prism && !a.Disabled
		}
		if a.Kind == ui.BadgeKind {
			f.shadow = 2
		}
		if a.Kind == ui.ButtonKind {
			inset := max(0, a.Pressure) * min(1.7, r.H*.07)
			r.X += inset
			r.Y += inset
			r.W -= 2 * inset
			r.H -= 2 * inset
			f.shadow = max(1, 5-2*inset)
		}
	case ui.RowKind, ui.InputKind, ui.TextareaKind:
		if a.Fill.A == 0 {
			return false
		}
		f.shadow = 3
	default:
		return false
	}
	if a.Disabled {
		f.fill = mix(f.fill, t.Background, .50)
		f.shadow = 0
	} else if !a.ReadOnly && a.Pressed {
		f.fill = mix(f.fill, t.Text, .07)
	}
	if a.Invalid && field && a.Arrival < 1 && !t.ReduceMotion {
		r.X += math.Sin(6*math.Pi*a.Arrival) * 2 * (1 - a.Arrival)
	}
	f.draw(p, r)
	switch {
	case a.Invalid:
		p.Stroke(r, t.Danger, f.radius, 1.5)
	case field && (a.Focused || a.FocusWithin):
		p.Stroke(r, t.Focus, f.radius, 1.5)
	}
	return true
}

func centerCap(cx, cy, w, h float64) ui.Rect {
	return ui.Rect{X: cx - w/2, Y: cy - h/2, W: w, H: h}
}
func capFace(p *ui.Painter, r ui.Rect, disabled bool, pressure float64) {
	c := alpha(rgb(0xffffff), uint8(183-117*min(1, pressure)))
	if disabled {
		c.A = 136
	}
	finish{fill: c, cap: true, radius: r.H / 2, shadow: 3}.draw(p, r)
}

func rail(p *ui.Painter, r ui.Rect, active, disabled bool) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	height := min(10, r.H)
	r.Y += (r.H - height) * .5
	r.H = height
	c := alpha(rgb(0x566c9b), 45)
	if darkTheme(p.Theme()) {
		c = alpha(rgb(0xffffff), 69)
	}
	if active {
		c = rgb(0x627ecf)
		if darkTheme(p.Theme()) {
			c = rgb(0xb4c9ff)
		}
	}
	if disabled {
		c.A /= 2
	}
	p.Fill(r, c, height/2)
	if !active {
		p.ShadeStroke(r, height/2, 1, func(_, v float64) color.NRGBA {
			if v < .5 {
				return alpha(rgb(0x001533), uint8(27*(1-2*v)))
			}
			return alpha(rgb(0xffffff), uint8(58*(2*v-1)))
		})
	}
}
