package baseui

import (
	xdraw "golang.org/x/image/draw"
	"image"
	"image/color"
	"image/draw"
	"math"
)

// Snapshot copies already painted pixels into a logical-resolution image.
// It is bounded and independent of this transient Painter's lifetime.
func (p *Painter) Snapshot(r Rect) *image.NRGBA {
	if !finite(r.X) || !finite(r.Y) || !finite(r.W) || !finite(r.H) || r.W <= 0 || r.H <= 0 || r.W > 4096 || r.H > 4096 || r.W*r.H > 4194304 {
		return nil
	}
	if p.batch != nil {
		p.batch.barrier()
	}
	out := image.NewNRGBA(image.Rect(0, 0, int(math.Ceil(r.W)), int(math.Ceil(r.H))))
	scale := p.scale
	if scale == 0 {
		scale = 1
	}
	for y := 0; y < out.Bounds().Dy(); y++ {
		for x := 0; x < out.Bounds().Dx(); x++ {
			lx, ly := r.X+float64(x)+.5, r.Y+float64(y)+.5
			if lx < p.clip.X || ly < p.clip.Y || lx >= p.clip.X+p.clip.W || ly >= p.clip.Y+p.clip.H {
				continue
			}
			pixel := p.image.RGBAAt(int(lx*scale), int(ly*scale))
			if pixel.A == 255 {
				out.SetNRGBA(x, y, color.NRGBA(pixel))
			} else if pixel.A != 0 {
				out.Set(x, y, pixel)
			}
		}
	}
	return out
}

// Image paints an application-owned bitmap with clipping and rounded edges.
func (p *Painter) Image(r Rect, src image.Image, radius float64) {
	if src == nil || r.W <= 0 || r.H <= 0 || !finite(r.W) || !finite(r.H) || !finite(r.X) || !finite(r.Y) || !finite(radius) {
		return
	}
	b := src.Bounds()
	if b.Empty() {
		return
	}
	direct, _ := src.(*image.NRGBA)
	premultiplied, _ := src.(*image.RGBA)
	radius = max(0, min(radius, min(r.W, r.H)/2))
	if p.batch != nil && p.drawBitmap(r, src, radius) {
		return
	}
	// Blit the fully covered interior of pixel-aligned opaque bitmaps.
	// Fractional clips and the rounded silhouette use the usual coverage rules.
	var interior image.Rectangle
	scale := p.scale
	if scale == 0 {
		scale = 1
	}
	left, top, width, height := r.X*scale, r.Y*scale, r.W*scale, r.H*scale
	if (direct != nil || premultiplied != nil) && left == math.Trunc(left) && top == math.Trunc(top) &&
		width == math.Trunc(width) && height == math.Trunc(height) &&
		width <= 16384 && height <= 16384 && width*height >= 4096 &&
		math.Mod(width, float64(b.Dx())) == 0 && math.Mod(height, float64(b.Dy())) == 0 {
		covered := p.wholePixels(r.inset(radius))
		if !covered.Empty() && ((direct != nil && direct.Opaque()) || (premultiplied != nil && premultiplied.Opaque())) {
			interior = covered
			dest := image.Rect(int(left), int(top), int(left+width), int(top+height))
			if dest.Size() == b.Size() {
				draw.Draw(p.image, interior, src, b.Min.Add(interior.Min.Sub(dest.Min)), draw.Src)
			} else {
				xdraw.NearestNeighbor.Scale(p.image.SubImage(interior).(*image.RGBA), dest, src, b, draw.Src, nil)
			}
		}
	}
	p.rasterShadeOutside(r, func(x, y float64) float64 {
		qx := math.Abs(x-(r.X+r.W/2)) - (r.W/2 - radius)
		qy := math.Abs(y-(r.Y+r.H/2)) - (r.H/2 - radius)
		return math.Hypot(max(qx, 0), max(qy, 0)) + min(max(qx, qy), 0) - radius
	}, func(x, y float64) color.NRGBA {
		sx := b.Min.X + min(b.Dx()-1, max(0, int((x-r.X)/r.W*float64(b.Dx()))))
		sy := b.Min.Y + min(b.Dy()-1, max(0, int((y-r.Y)/r.H*float64(b.Dy()))))
		if direct != nil {
			return direct.NRGBAAt(sx, sy)
		}
		return color.NRGBAModel.Convert(src.At(sx, sy)).(color.NRGBA)
	}, interior)
}
