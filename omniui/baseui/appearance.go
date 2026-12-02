package baseui

import "image/color"

// SurfacePart identifies the shape being painted. Text, checkmarks and focus
// indicators are drawn separately by the control.
type SurfacePart uint8

const (
	SurfaceBody SurfacePart = iota
	SurfaceTrack
	SurfaceValue
	SurfaceThumb
)

// SurfaceAppearance describes a control shape after resolving its current state.
type SurfaceAppearance struct {
	Part                                                                      SurfacePart
	Kind                                                                      Kind
	Bounds                                                                    Rect
	Radius                                                                    float64
	Fill, Border                                                              color.NRGBA
	Variant                                                                   Variant
	Hovered, Pressed, Focused, Disabled, ReadOnly, Checked, Selected, Invalid bool
}

// SurfacePainter replaces the default paint of individual control shapes.
// Return false to use default painting for the given shape. The Painter is
// clipped to the control and must not be retained.
type SurfacePainter func(*Painter, SurfaceAppearance) bool

// WithSurfacePainter changes the appearance of this control. Pass descendants
// for a composite whose internally constructed controls should share the paint.
func (e *Element) WithSurfacePainter(paint SurfacePainter, descendants bool) *Element {
	e.surfacePainter = paint
	e.surfacePainterDescendants = descendants
	return e
}

// ShadeRounded fills a clipped rounded rectangle using a per-pixel color.
// The shader receives normalized coordinates and signed distance to the rounded
// edge in DIP. Negative distance is inside the shape.
func (p *Painter) ShadeRounded(r Rect, radius float64, shade func(u, v, edge float64) color.NRGBA) {
	if !finite(radius) || shade == nil {
		return
	}
	distance := func(x, y float64) float64 { return roundedDistance(r, radius, x, y) }
	p.rasterShade(r, distance, func(x, y float64) color.NRGBA {
		return shade(max(0, min(1, (x-r.X)/r.W)), max(0, min(1, (y-r.Y)/r.H)), distance(x, y))
	})
}
