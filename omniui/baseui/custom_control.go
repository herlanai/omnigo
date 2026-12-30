package baseui

import (
	"image/color"
	"math"

	"golang.org/x/image/font"
)

// OnHover observes pointer movement over an interactive element, including
// leave and cancel (disabled, read-only or unmounted). It does not capture.
func (e *Element) OnHover(fn func(PointerEvent, Rect)) *Element {
	e.onHover = fn
	return e
}

// FocusGroup gives related controls one Tab stop. Focus takes precedence over
// selection. Use OnKey and RequestFocus for the group's arrow-key policy.
func (e *Element) FocusGroup(group string, selected bool) *Element {
	e.focusGroup, e.selected = group, selected
	return e
}

// ButtonPadding sets the horizontal inset used to measure a button or badge.
// A zero value uses the default inset.
func (e *Element) ButtonPadding(padding float64) *Element {
	if !finite(padding) || padding < 0 {
		panic("baseui: invalid button padding")
	}
	e.controlPadding = padding
	return e
}

// CheckSize sets the dimensions of the mark, independent of the hit area.
// For radio buttons and checkboxes use equal width and height.
func (e *Element) CheckSize(width, height float64) *Element {
	if !finite(width) || !finite(height) || width < height || height <= 0 || (e.kind != SwitchKind && width != height) {
		panic("baseui: invalid check size")
	}
	e.checkWidth, e.checkHeight = width, height
	return e
}

// SwitchThumb sets the thumb diameter and optionally enables pointer dragging.
// A short press remains a click. Dragging commits only on release.
func (e *Element) SwitchThumb(diameter float64, draggable bool) *Element {
	if e.kind != SwitchKind || !finite(diameter) || diameter <= 0 {
		panic("baseui: invalid switch thumb")
	}
	e.switchThumb, e.switchDraggable = diameter, draggable
	return e
}

// SliderThumb sizes the handle and uses half its width as the end inset
// for both dragging and drawing. The rail spans the full control width.
func (e *Element) SliderThumb(width, height float64) *Element {
	if e.kind != SliderKind || !finite(width) || !finite(height) || width <= 0 || height <= 0 {
		panic("baseui: invalid slider thumb")
	}
	e.sliderThumbWidth, e.sliderThumbHeight = width, height
	return e
}

// CheckMarkColor overrides the check or radio dot without changing the label.
func (e *Element) CheckMarkColor(c color.NRGBA) *Element {
	e.checkMarkColor = &c
	return e
}

// WithFont selects a cached proportional face for custom drawing. As for
// Element.FontSize, size is quantized to half a DIP. Do not retain q.
func (p *Painter) WithFont(size float64, weight int, draw func(q *Painter)) {
	if draw == nil || p.surface == nil {
		return
	}
	e := (&Element{}).FontSize(size).FontWeight(weight)
	q := *p
	if p.surface.ownedFace {
		q.face = p.surface.rasterFace(textFaceKey{size: e.fontSize, weight: weight, family: p.theme.FontFamily}, p.Scale())
	}
	draw(&q)
}

// TextWidth measures an unwrapped line with the current painting face in DIP.
func (p *Painter) TextWidth(text string) float64 {
	return float64(font.MeasureString(p.face, text)) / 64 / p.Scale()
}

// ShadeShadow paints around a rounded opaque face that will be drawn next.
// The shader receives coordinates in DIP relative to the face's top left.
// Like RaisedShadow, the effect is clipped to the nearest clipping ancestor.
func (p *Painter) ShadeShadow(r Rect, radius, extent float64, shade func(x, y float64) color.NRGBA) {
	if shade == nil || !finite(radius) || !finite(extent) || extent <= 0 || extent > 128 || !finite(r.X) || !finite(r.Y) || !finite(r.W) || !finite(r.H) || r.W <= 0 || r.H <= 0 {
		return
	}
	q := *p
	if p.decorationClip.W > 0 && p.decorationClip.H > 0 && containsFace(p.clip, r) {
		q.clip = p.decorationClip
	}
	area := r.inset(-math.Ceil(extent))
	skip := q.interior(r, radius)
	distance := func(x, y float64) float64 { return -1 }
	sample := func(x, y float64) color.NRGBA { return shade(x-r.X, y-r.Y) }
	if q.batch != nil {
		q.shadeTexture(area, distance, sample, skip)
		return
	}
	q.rasterSpans(area, distance, sample, skip)
}
