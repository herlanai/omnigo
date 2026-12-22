package host

import ui "github.com/herlanai/omnigo/omniui/baseui"

// Use disjoint, half-open rectangles so overlapping popovers cannot punch
// through each other. Hide the native layer for pathological amounts of work.
func visiblePageRects(clip ui.Rect, holes []ui.Rect) []ui.Rect {
	visible := []ui.Rect{clip}
	var next []ui.Rect
	for _, h := range holes {
		next = next[:0]
		for _, r := range visible {
			x, y := max(r.X, h.X), max(r.Y, h.Y)
			right, bottom := r.X+r.W, r.Y+r.H
			x2, y2 := min(right, h.X+h.W), min(bottom, h.Y+h.H)
			if x >= x2 || y >= y2 {
				next = append(next, r)
				continue
			}
			if r.Y < y {
				next = append(next, ui.Rect{X: r.X, Y: r.Y, W: r.W, H: y - r.Y})
			}
			if bottom > y2 {
				next = append(next, ui.Rect{X: r.X, Y: y2, W: r.W, H: bottom - y2})
			}
			if r.X < x {
				next = append(next, ui.Rect{X: r.X, Y: y, W: x - r.X, H: y2 - y})
			}
			if right > x2 {
				next = append(next, ui.Rect{X: x2, Y: y, W: right - x2, H: y2 - y})
			}
			if len(next) > 256 {
				return nil
			}
		}
		visible, next = next, visible
		if len(visible) == 0 {
			return nil
		}
	}
	return visible
}
