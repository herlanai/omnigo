package glass

import (
	"image/color"
	"math"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/internal/optics"
)

// Material controls transmission through a panel's background.
type Material uint8

const (
	Regular Material = iota // Frosted background for controls and text.
	Clear                   // More of the underlying scene remains visible.
	Opaque                  // Solid theme surface for reduced transparency.
)

// Card draws a frosted, live backdrop behind arbitrary children.
func Card(id string, children ...*ui.Element) *ui.Element {
	return PanelWithMaterial(id, Regular, children...)
}

// Panel retains the original Card layout and styling.
func Panel(id string, children ...*ui.Element) *ui.Element { return Card(id, children...) }

func PanelWithMaterial(id string, material Material, children ...*ui.Element) *ui.Element {
	if material > Opaque {
		panic("glass: unknown panel material")
	}
	return ui.Card(id, children...).Padding(20).Gap(14).CornerRadius(24).WithSurfacePainter(func(p *ui.Painter, s ui.SurfaceAppearance) bool {
		return paintMaterial(p, s, material)
	}, false)
}

// LensOptions configures a custom glass surface. Dimensions are in DIP.
// A zero tint uses the current theme. Magnification defaults to one.
type LensOptions struct {
	Radius, Bend, Magnification float64
	Blur                        int
	Tint                        color.NRGBA
}

// Lens gives application-owned content a live refracting background
// without adding card padding or changing child interaction.
func Lens(id string, o LensOptions, children ...*ui.Element) *ui.Element {
	for _, v := range []float64{o.Radius, o.Bend, o.Magnification} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			panic("glass: invalid lens geometry")
		}
	}
	if o.Radius < 0 || o.Magnification < 0 {
		panic("glass: invalid lens geometry")
	}
	if o.Radius == 0 {
		o.Radius = 18
	}
	if o.Bend == 0 {
		o.Bend = 12
	}
	return ui.Column(id, children...).PaintSurface(func(p *ui.Painter, r ui.Rect) {
		c := o.Tint
		if c.A == 0 {
			c = tint(p.Theme().Surface, 70)
		}
		optics.Lens{Radius: o.Radius, Bend: o.Bend, Magnification: o.Magnification, Blur: o.Blur, Tint: c}.Paint(p, r)
	})
}
