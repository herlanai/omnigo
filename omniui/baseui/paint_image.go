package baseui

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"

	xdraw "golang.org/x/image/draw"
)

// Snapshot copies already painted pixels into a logical-resolution image.
// It is bounded and independent of this transient Painter's lifetime.
func (p *Painter) Snapshot(r Rect) *image.NRGBA {
	if !finite(r.X) || !finite(r.Y) || !finite(r.W) || !finite(r.H) || r.W <= 0 || r.H <= 0 || r.W > 4096 || r.H > 4096 || r.W*r.H > 4194304 {
		return nil
	}
	if p.batch != nil {
		p.batch.barrier()
		p.batch.snapshots++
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
	var interior roundedSpan
	scale := p.scale
	if scale == 0 {
		scale = 1
	}
	left, top, width, height := r.X*scale, r.Y*scale, r.W*scale, r.H*scale
	if (direct != nil || premultiplied != nil) && left == math.Trunc(left) && top == math.Trunc(top) &&
		width == math.Trunc(width) && height == math.Trunc(height) &&
		width <= 16384 && height <= 16384 && width*height >= 4096 &&
		math.Mod(width, float64(b.Dx())) == 0 && math.Mod(height, float64(b.Dy())) == 0 {
		covered := p.interior(r, radius)
		if !covered.bounds.Empty() && ((direct != nil && direct.Opaque()) || (premultiplied != nil && premultiplied.Opaque())) {
			dest := image.Rect(int(left), int(top), int(left+width), int(top+height))
			if dest.Size() == b.Size() || dest.Size() == b.Size().Mul(2) {
				interior = covered
				if direct != nil {
					p.blitOpaque(interior, dest.Min, dest.Dx()/b.Dx(), direct.Pix, direct.Stride)
				} else {
					p.blitOpaque(interior, dest.Min, dest.Dx()/b.Dx(), premultiplied.Pix, premultiplied.Stride)
				}
			} else if area := p.wholePixels(r.inset(radius)); !area.Empty() {
				interior.bounds = area
				xdraw.NearestNeighbor.Scale(p.image.SubImage(area).(*image.RGBA), dest, src, b, xdraw.Src, nil)
			}
		}
	}
	p.rasterSpans(r, func(x, y float64) float64 {
		return roundedDistance(r, radius, x, y)
	}, func(x, y float64) color.NRGBA {
		sx := b.Min.X + min(b.Dx()-1, max(0, int((x-r.X)/r.W*float64(b.Dx()))))
		sy := b.Min.Y + min(b.Dy()-1, max(0, int((y-r.Y)/r.H*float64(b.Dy()))))
		if direct != nil {
			return direct.NRGBAAt(sx, sy)
		}
		return color.NRGBAModel.Convert(src.At(sx, sy)).(color.NRGBA)
	}, interior)
}

// Opaque RGBA and NRGBA have identical bytes. Copy the full scanline up
// to the rounded silhouette, including the flat portions of the bevel.
func (p *Painter) blitOpaque(span roundedSpan, origin image.Point, zoom int, pix []byte, stride int) {
	for y := span.bounds.Min.Y; y < span.bounds.Max.Y; y++ {
		left, right := span.row(y)
		if left >= right {
			continue
		}
		at := p.image.PixOffset(left, y)
		dst := p.image.Pix[at : at+4*(right-left)]
		src := pix[(y-origin.Y)/zoom*stride+4*((left-origin.X)/zoom):]
		if zoom == 1 {
			copy(dst, src)
			continue
		}
		// A clipped 2x span can start or end halfway through a pixel pair.
		if (left-origin.X)%2 != 0 {
			copy(dst[:4], src[:4])
			src, dst = src[4:], dst[4:]
		}
		for len(dst) >= 8 {
			pixel := binary.LittleEndian.Uint32(src)
			binary.LittleEndian.PutUint32(dst, pixel)
			binary.LittleEndian.PutUint32(dst[4:], pixel)
			src, dst = src[4:], dst[8:]
		}
		copy(dst, src)
	}
}
