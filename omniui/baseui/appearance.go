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
	// Selection follows the animated check or switch position. For controls
	// using AnimateSurface, Pressure follows a press, PointerX is the pointer
	// position in DIP and Indicator tracks the selected child of a row.
	Selection, Pressure, PointerX float64
	Indicator                     Rect
	// HoverWithin and PressWithin include interactive descendants.
	FocusWithin bool
	HoverWithin bool
	PressWithin float64
	// Arrival progresses from 0 to 1 when an animated surface opens or changes.
	Arrival                     float64
	First, Disclosure, Expanded bool

	Part                                                                      SurfacePart
	Kind                                                                      Kind
	Bounds                                                                    Rect
	Radius                                                                    float64
	Fill, Border                                                              color.NRGBA
	Variant                                                                   Variant
	Hovered, Pressed, Focused, Disabled, ReadOnly, Checked, Selected, Invalid bool
}

// AnimateSurface opts a custom surface into press transitions, pointer
// tracking, sliding row selection, overlay entry and validation feedback.
// Descendant painters pass motion to buttons, fields and overlays.
// Only paint changes, never hit testing.
func (e *Element) AnimateSurface(enabled bool) *Element {
	e.animateSurface = enabled
	return e
}

// SurfaceTransition restarts Arrival when key changes across mounts.
func (e *Element) SurfaceTransition(key string) *Element {
	e.transitionKey = key
	return e.AnimateSurface(true)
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
