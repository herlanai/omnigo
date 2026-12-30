package liquidclass

import (
	"image/color"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon"
)

// Button's default finish has a shifting blue, violet and coral reflection.
// Use Variant(ui.Primary) for a solid action or ui.Secondary for a neutral one.
func Button(id, label string, action func()) *ui.Element {
	return ui.Button(id, label, action).Height(44).CornerRadius(28).ButtonPadding(20).
		FontWeight(600).FontSize(15).Variant(ui.Outline).AnimateSurface(true).
		WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool { return paintFace(p, a, true) }, false)
}
func IconButton(id, label string, source ui.IconSource, action func()) *ui.Element {
	return Frost(ui.IconButton(id, label, source, action).Width(44).Height(44).CornerRadius(22).Variant(ui.Outline))
}
func Switch(id, label string, checked bool, change func(bool)) *ui.Element {
	return Frost(ui.Switch(id, label, checked, change).CheckSize(56, 32).SwitchThumb(27, true).Height(38))
}
func Checkbox(id, label string, checked bool, change func(bool)) *ui.Element {
	return Frost(ui.Checkbox(id, label, checked, change).CheckSize(25, 25).Height(34))
}
func MixedCheckbox(id, label string, state ui.CheckState, change func(ui.CheckState)) *ui.Element {
	return Frost(ui.MixedCheckbox(id, label, state, change).CheckSize(25, 25).Height(34))
}
func Radio(id, label string, checked bool, action func()) *ui.Element {
	return Frost(ui.Radio(id, label, checked, action).CheckSize(22, 22).CheckMarkColor(rgb(0xffffff)).Height(34))
}
func Toggle(id, label string, pressed bool, change func(bool)) *ui.Element {
	return ui.Toggle(id, label, pressed, change).Height(44).CornerRadius(22).ButtonPadding(19).AnimateSurface(true).
		WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool { return paintFace(p, a, true) }, false)
}
func Slider(id, label string, value, low, high, step float64, change func(float64)) *ui.Element {
	return Frost(ui.Slider(id, label, value, low, high, step, change).Height(38).SliderThumb(35, 24))
}

// RangeSlider has two focusable, independently adjustable handles. The
// immutable positions below belong to this mount, as do the hit regions.
func RangeSlider(id, label string, state *ui.RangeSliderState, o ui.RangeSliderOptions) *ui.Element {
	e := ui.RangeSlider(id, label, state, o)
	lo, hi := (state.Low-o.Min)/(o.Max-o.Min), (state.High-o.Min)/(o.Max-o.Min)
	// Inset both hit regions and the rail by half a handle. A press on the
	// center of either end cap must still produce the exact endpoint value.
	const inset = 14
	return e.BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingLeft: inset, PaddingRight: inset}).
		PaintSurface(nil).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		r := a.Bounds
		r.X += inset
		r.W = max(0, r.W-2*inset)
		y := r.Y + r.H/2
		track := ui.Rect{X: a.Bounds.X, Y: y - 4, W: a.Bounds.W, H: 8}
		rail(p, track, false, a.Disabled)
		track.X += lo * a.Bounds.W
		track.W = (hi - lo) * a.Bounds.W
		rail(p, track, true, a.Disabled)
		for _, fraction := range []float64{lo, hi} {
			capFace(p, centerCap(r.X+fraction*r.W, y, 28, 24), a.Disabled, 0)
		}
		return true
	}, false)
}

var star = icon.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path fill="currentColor" d="M12 1.7 L15.2 8.1 L22.3 9.1 L17.2 14.2 L18.4 21.3 L12 17.9 L5.6 21.3 L6.8 14.2 L1.7 9.1 L8.8 8.1 Z"/></svg>`))

// Rating keeps baseui's single keyboard stop, clearing on a repeated click.
func Rating(id, label string, value, maximum int, onChange func(int)) *ui.Element {
	return ui.Rating(id, label, value, maximum, onChange).Height(44).Width(34*float64(maximum)).
		PaintSurface(nil).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		r := a.Bounds
		finish{fill: milk(p.Theme()), radius: r.H / 2, shadow: 4}.draw(p, r)
		cell := max(0, r.W-28) / float64(maximum)
		for i := range maximum {
			cx := r.X + 14 + (float64(i)+.5)*cell
			size := min(24, cell*.85, r.H*.66)
			c := alpha(rgb(0xffffff), 133)
			if i < value {
				c = rgb(0xf4a93a)
			}
			if a.Disabled {
				c.A /= 2
			}
			if err := p.Icon(star, centerCap(cx, r.Y+r.H/2, size, size), c, 0); err != nil {
				panic(err)
			}
		}
		return true
	}, false)
}

// RangeOptions configures a single adjustable value with a custom fill.
// The defaults are 0..100 in increments of one.
type RangeOptions struct {
	Min, Max, Step float64
	Color          color.NRGBA
	OnChange       func(float64)
}

// ValueSlider is the single-value equivalent of the original glass.RangeSlider.
// RangeSlider reserves both thumbs for independently adjustable endpoints.
func ValueSlider(id, label string, value float64, o RangeOptions) *ui.Element {
	if o.Min == 0 && o.Max == 0 {
		o.Max = 100
	}
	if o.Step == 0 {
		o.Step = 1
	}
	slider := Slider(id, label, value, o.Min, o.Max, o.Step, o.OnChange)
	if o.Color.A == 0 {
		return slider
	}
	return slider.WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		if a.Part != ui.SurfaceValue {
			return paint(p, a)
		}
		c, r := o.Color, a.Bounds
		if a.Disabled {
			c.A /= 2
		}
		h := min(8, r.H)
		r.Y += (r.H - h) / 2
		r.H = h
		p.Fill(r, c, h/2)
		return true
	}, false)
}
