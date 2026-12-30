package baseui

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"

	xdraw "golang.org/x/image/draw"
)

const (
	snapshotSide = 4096
	snapshotArea = 4194304
)

// Snapshot copies already painted pixels into a logical-resolution image.
// It is bounded and independent of this transient Painter's lifetime.
func (p *Painter) Snapshot(r Rect) *image.NRGBA {
	if !finite(r.X) || !finite(r.Y) || !finite(r.W) || !finite(r.H) || r.W <= 0 || r.H <= 0 || r.W > snapshotSide || r.H > snapshotSide || r.W*r.H > snapshotArea {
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
			px, py := int(lx*scale), int(ly*scale)
			pixel := p.image.RGBAAt(px, py)
			// A translucent overlay samples the stationary scene, without
			// copying that scene into its moving shadow or transparent corners.
			if p.backdrop != nil && pixel.A < 255 {
				back := p.backdrop.RGBAAt(px, py)
				remain := uint32(255 - pixel.A)
				pixel.R += uint8((uint32(back.R)*remain + 127) / 255)
				pixel.G += uint8((uint32(back.G)*remain + 127) / 255)
				pixel.B += uint8((uint32(back.B)*remain + 127) / 255)
				pixel.A += uint8((uint32(back.A)*remain + 127) / 255)
			}
			if pixel.A == 255 {
				out.SetNRGBA(x, y, color.NRGBA(pixel))
			} else if pixel.A != 0 {
				out.Set(x, y, pixel)
			}
		}
	}
	return out
}

// FilterBackdrop filters already painted pixels within the current clip.
// The callback receives a private image and its sampling step in DIP (1, 2
// or 4). It may modify the image and must return an image of the same size,
// or nil to skip the effect. Large areas use a bounded reduced image.
func (p *Painter) FilterBackdrop(r Rect, filter func(*image.NRGBA, int) *image.NRGBA) {
	if filter == nil || !finite(r.X) || !finite(r.Y) || !finite(r.W) || !finite(r.H) || r.W <= 0 || r.H <= 0 {
		return
	}
	r = intersect(r, p.clip)
	if r.W <= 0 || r.H <= 0 {
		return
	}
	step := 1
	w, h := int(math.Ceil(r.W)), int(math.Ceil(r.H))
	for w > snapshotSide || h > snapshotSide || w*h > snapshotArea {
		step *= 2
		w, h = (w+1)/2, (h+1)/2
	}
	if step == 1 {
		if out := filter(p.Snapshot(r), 1); out != nil && out.Rect.Dx() == w && out.Rect.Dy() == h {
			p.Image(r, out, 0)
		}
		return
	}
	area := p.wholePixels(r)
	if area.Empty() {
		return
	}
	if p.batch != nil {
		p.batch.barrier()
		p.batch.snapshots++
	}
	// Scale directly between the framebuffer and the reduced image, so
	// neither the filter nor interpolation needs a full-size scratch image.
	out := filter(reduceBackdrop(p.image, area, w, h), step)
	if out == nil || out.Rect.Dx() != w || out.Rect.Dy() != h {
		return
	}
	if out.Opaque() {
		if area.Size() == out.Rect.Size().Mul(2) {
			expandBackdrop2x(p.image, area, out)
			return
		}
		opaque := &image.RGBA{Pix: out.Pix, Stride: out.Stride, Rect: out.Rect}
		xdraw.ApproxBiLinear.Scale(p.image, area, opaque, opaque.Rect, xdraw.Src, nil)
		return
	}
	xdraw.ApproxBiLinear.Scale(p.image, area, out, out.Rect, xdraw.Over, nil)
}

// At 2x, the two samples flanking each texel centre have weights 1/4
// and 3/4. Interpolate four opaque channels in parallel in 16-bit lanes,
// rounding only after both axes. Clamp the outer half-texels to the edge.
func expandBackdrop2x(dst *image.RGBA, area image.Rectangle, src *image.NRGBA) {
	unpack := func(p []byte) uint64 {
		v := binary.LittleEndian.Uint32(p)
		return uint64(v&0x00ff00ff) | uint64(v&0xff00ff00)<<24
	}
	store := func(p []byte, v uint64) {
		v = (v + 0x0008000800080008) >> 4
		binary.LittleEndian.PutUint32(p, uint32(v)&0x00ff00ff|uint32(v>>24)&0xff00ff00)
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	for y := range h * 2 {
		near := y / 2
		far := max(0, min(h-1, near+2*(y%2)-1))
		a, b := src.Pix[near*src.Stride:], src.Pix[far*src.Stride:]
		row := dst.Pix[dst.PixOffset(area.Min.X, area.Min.Y+y):][:w*8]
		prev := 3*unpack(a) + unpack(b)
		store(row, 4*prev)
		for x := 1; x < w; x++ {
			next := 3*unpack(a[x*4:]) + unpack(b[x*4:])
			store(row[x*8-4:], 3*prev+next)
			store(row[x*8:], prev+3*next)
			prev = next
		}
		store(row[w*8-4:], 4*prev)
	}
}

// Area-average in premultiplied space before unpremultiplying each block.
// Include every covered pixel even at high DPI or with odd-sized edges.
func reduceBackdrop(src *image.RGBA, area image.Rectangle, w, h int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		y0 := area.Min.Y + min(area.Dy()-1, (y*area.Dy()+h/2)/h)
		y1 := max(y0+1, area.Min.Y+((y+1)*area.Dy()+h/2)/h)
		row := dst.Pix[y*dst.Stride:][:w*4]
		for x := 0; x < w; x++ {
			x0 := area.Min.X + min(area.Dx()-1, (x*area.Dx()+w/2)/w)
			x1 := max(x0+1, area.Min.X+((x+1)*area.Dx()+w/2)/w)
			var r, g, b, a int
			for sy := y0; sy < y1; sy++ {
				samples := src.Pix[src.PixOffset(x0, sy):][:(x1-x0)*4]
				for len(samples) >= 4 {
					r += int(samples[0])
					g += int(samples[1])
					b += int(samples[2])
					a += int(samples[3])
					samples = samples[4:]
				}
			}
			if a != 0 {
				n := (x1 - x0) * (y1 - y0)
				pixel := row[x*4:][:4]
				pixel[0] = uint8((255*r + a/2) / a)
				pixel[1] = uint8((255*g + a/2) / a)
				pixel[2] = uint8((255*b + a/2) / a)
				pixel[3] = uint8((a + n/2) / n)
			}
		}
	}
	return dst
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
