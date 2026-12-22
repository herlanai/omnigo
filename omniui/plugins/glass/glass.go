// Package glass implements an optional CPU backdrop material. Native AppKit
// materials, GPU shaders and merging pane groups are not yet implemented.
package glass

import (
	"image"
	"image/color"
	"math"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/internal/optics"
)

type Options struct {
	Radius     float64
	BlurRadius int
	Tint       color.NRGBA
	Refraction float64
	Opaque     bool
}

func Box(id string, o Options, children ...*ui.Element) *ui.Element {
	if o.BlurRadius == 0 {
		o.BlurRadius = 5
	}
	o.BlurRadius = max(0, min(32, o.BlurRadius))
	if o.Radius == 0 {
		o.Radius = 16
	}
	if math.IsNaN(o.Radius) || math.IsInf(o.Radius, 0) || o.Radius < 0 || math.IsNaN(o.Refraction) || math.IsInf(o.Refraction, 0) {
		panic("glass: invalid geometry")
	}
	o.Refraction = max(-16, min(16, o.Refraction))
	return ui.Column(id, children...).Padding(16).PaintSurface(func(p *ui.Painter, r ui.Rect) {
		if o.Opaque {
			p.Fill(r, p.Theme().Surface, o.Radius)
			return
		}
		tint := o.Tint
		if tint.A == 0 {
			tint = p.Theme().Surface
			tint.A = 70
		}
		optics.Lens{Radius: o.Radius, Blur: o.BlurRadius, Tint: tint, Bend: o.Refraction}.Paint(p, r)
	})
}

// Blur is a separable box blur in premultiplied color space. The result owns its pixels.
func Blur(src image.Image, radius int) *image.NRGBA {
	return optics.Blur(src, radius)
}
