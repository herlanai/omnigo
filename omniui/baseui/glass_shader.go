package baseui

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"

	"github.com/herlanai/omnigo/omniui/baseui/internal/paintcmd"
)

// GlassMaterial describes an opaque-scene backdrop pass in logical pixels.
// Applications normally use the glass package, which also handles CPU frames.
type GlassMaterial struct {
	Radius, Bend, Magnification, Elevation float64
	Blur                                   int
	Tint                                   color.NRGBA
	Light                                  float64
	Lit                                    bool
}

// TryGlass draws the material on a compatible backend. False means the
// original frame is untouched and the caller should use its CPU painter.
func (p *Painter) TryGlass(r Rect, l GlassMaterial) bool {
	b := p.batch
	if b == nil || p.theme.Background.A != 255 || l.Blur < 0 || l.Blur > 8 || l.Lit && (l.Light < 0 || l.Light > 1) {
		return false
	}
	device, ok := b.renderer.(interface{ SupportsBackdrop() bool })
	if !ok || !device.SupportsBackdrop() {
		return false
	}
	for _, x := range []float64{r.X, r.Y, r.W, r.H, l.Radius, l.Bend, l.Magnification, l.Elevation, l.Light} {
		if !finite(x) {
			return false
		}
	}
	scale := p.Scale()
	w, h := b.dst.Bounds().Dx(), b.dst.Bounds().Dy()
	if r.W < 1 || r.H < 1 || r.W > 4096 || r.H > 4096 || r.W*r.H > 4194304 ||
		r.W != math.Trunc(r.W) || r.H != math.Trunc(r.H) || intersect(r, p.clip) != r ||
		r.X < 0 || r.Y < 0 || (r.X+r.W)*scale > float64(w) || (r.Y+r.H)*scale > float64(h) {
		return false
	}
	// Limit the number of taps dispatched for a single pane. Unsupported
	// sizes use the CPU's sliding window with O(area) work instead.
	if r.W*r.H*scale*scale*float64((2*l.Blur+1)*(2*l.Blur+1)) > 256_000_000 {
		return false
	}
	if !b.canReuseBackdrop(physicalClip(r, scale)) {
		b.begin()
		b.frame.SaveBackdrop = true
		b.barrier()
		b.resume = false
		b.frame.Backdrop = true
	}
	radius := max(0, min(r.W/2, r.H/2, l.Radius))
	if l.Elevation > 0 {
		p.RaisedShadow(r, radius, l.Elevation, l.Elevation*.5, 14)
	}
	limit := min(r.W, r.H) * .5
	light := -1.
	if l.Lit {
		light = l.Light
	}
	op := p.command(r, [4]float64{}, l.Tint)
	op.Kind = paintcmd.Glass
	op.Width = float32(scale)
	op.Blur = float32(l.Blur)
	op.Stride, op.Rows = w, h
	op.Radii = [4]float32{float32(radius * scale), float32(max(-limit, min(limit, l.Bend))), float32(1 - 1/max(1, l.Magnification)), float32(light)}
	// Nearest-neighbour ties must agree with Image's float64 DIP division.
	// Two short index tables avoid an output-sized texture at fractional DPI.
	if scale != math.Trunc(scale) || r.X != math.Trunc(r.X) || r.Y != math.Trunc(r.Y) {
		a := image.Rect(int(math.Floor(r.X*scale))-1, int(math.Floor(r.Y*scale))-1, int(math.Ceil((r.X+r.W)*scale))+1, int(math.Ceil((r.Y+r.H)*scale))+1).Intersect(b.dst.Rect)
		op.Samples = a
		op.Offset = len(b.frame.Atlas)
		b.allocate((a.Dx() + a.Dy()) * 4)
		at := op.Offset
		axis := func(start, end int, origin, extent float64) {
			for i := start; i < end; i++ {
				pixel := (float64(i) + .5) / scale
				sample := int((pixel - origin) / extent * extent)
				binary.LittleEndian.PutUint32(b.frame.Atlas[at:], uint32(max(0, min(int(extent)-1, sample))))
				at += 4
			}
		}
		axis(a.Min.X, a.Max.X, r.X, r.W)
		axis(a.Min.Y, a.Max.Y, r.Y, r.H)
	}
	b.add(op)
	op.Kind = paintcmd.Reflection
	op.Samples = image.Rectangle{}
	op.Offset = 0
	b.add(op)
	return true
}

// Separate clipped panels can share the previous scene. Account for partial
// pixel coverage on both edges. Any potentially overlapping ink starts a pass.
func (b *paintBatch) canReuseBackdrop(bounds [4]float32) bool {
	// Bound the scan on a canvas containing many small, disjoint regions.
	if !b.frame.Backdrop || len(b.frame.Commands) > 512 {
		return false
	}
	for _, op := range b.frame.Commands {
		c := op.Clip
		if c[0] < bounds[2]+1 && c[1] < bounds[3]+1 && c[2] > bounds[0]-1 && c[3] > bounds[1]-1 {
			return false
		}
	}
	return true
}
