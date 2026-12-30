package baseui

import (
	"image"
	"image/draw"
	"math"
	"time"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

// Paint an entering panel at its final size. A growing rectangular clip cuts
// through the curved face, row highlights and shadow at different positions.
// Transform the finished, premultiplied layer once instead. Its layout, focus
// and hit targets stay fixed, including when the panel flips above its anchor.
type overlayLayer struct {
	id        string
	pixels    *image.RGBA
	transform f64.Aff3
	opacity   uint32
}

func arrivalTime(e *Element) time.Duration {
	if e.kind == PopupKind {
		return 320 * time.Millisecond
	}
	return arrivalDuration
}

func (s *Surface) enteringLayer(item entry, viewport image.Rectangle, scale float64) *overlayLayer {
	e, r := item.element, item.bounds
	start, ok := s.arrivals[e.id]
	if !ok || (!overlay(e) && e.toast == nil) || r.W <= 0 || r.H <= 0 {
		return nil
	}
	u := float64(s.now-start) / float64(arrivalTime(e))
	if u >= 1 {
		return nil
	}
	// Include the maximum custom decoration extent. A very large surface
	// paints directly at rest instead of reserving another window-size image.
	area := r.inset(-128)
	b := image.Rect(int(math.Floor(area.X*scale)), int(math.Floor(area.Y*scale)),
		int(math.Ceil((area.X+area.W)*scale)), int(math.Ceil((area.Y+area.H)*scale))).Intersect(viewport)
	if b.Empty() || b.Dx()*b.Dy() > snapshotArea {
		return nil
	}
	ox, oy := r.X+r.W/2, r.Y+r.H/2
	rest := (1 - u) * (1 - u) * (1 - u)
	sx, sy, dy := 1-.06*rest, 1-.06*rest, 6*rest
	if e.kind == PopupKind {
		// Damped spring. Keep the edge nearest the anchor stationary and
		// clamp only the opacity so the shape can settle naturally.
		rest *= math.Cos(6 * u)
		sx, sy, dy = 1-.06*rest, 1-.18*rest, 0
		anchor := s.entries[s.index[e.anchor]].bounds
		oy = r.Y
		if anchor.Y >= r.Y+r.H {
			oy += r.H
		}
		if e.placement == Beside {
			ox, oy = r.X, r.Y+r.H/2
			if anchor.X >= r.X+r.W {
				ox += r.W
			}
		}
	}
	return &overlayLayer{
		id: e.id, pixels: image.NewRGBA(b),
		transform: f64.Aff3{sx, 0, ox * scale * (1 - sx), 0, sy, (oy*(1-sy) + dy) * scale},
		opacity:   uint32(255*min(1., 1-rest) + .5),
	}
}

func (l *overlayLayer) composite(dst *image.RGBA) {
	if l.opacity == 0 {
		return
	}
	if l.opacity < 255 {
		for i, v := range l.pixels.Pix {
			l.pixels.Pix[i] = uint8((uint32(v)*l.opacity + 127) / 255)
		}
	}
	xdraw.ApproxBiLinear.Transform(dst, l.transform, l.pixels, l.pixels.Rect, draw.Over, nil)
}
