package optics

import (
	"image"
	"image/draw"
)

// Blur computes a box blur in premultiplied color space. The result owns
// its pixels. Rolling column sums need only one scanline of scratch storage.
func Blur(src image.Image, radius int) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 || w*h > 4194304 {
		return image.NewNRGBA(image.Rectangle{})
	}
	radius = max(0, min(32, radius))
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	in, ok := src.(*image.NRGBA)
	if !ok {
		in = image.NewNRGBA(out.Rect)
		draw.Draw(in, in.Rect, src, b.Min, draw.Src)
	}
	blurInto(out, in, radius, make([]sums, w))
	return out
}

// BlurPasses consumes a private snapshot, alternating between it and one
// scratch image. The returned image may alias the input.
func BlurPasses(src *image.NRGBA, radii ...int) *image.NRGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 || w*h > 4194304 {
		return nil
	}
	dst := image.NewNRGBA(src.Rect)
	cols := make([]sums, w)
	for _, radius := range radii {
		if radius > 0 {
			clear(cols)
			blurInto(dst, src, min(radius, 32), cols)
			src, dst = dst, src
		}
	}
	return src
}

type sums struct{ r, g, b, a int }

func blurInto(out, in *image.NRGBA, radius int, cols []sums) {
	w, h := in.Rect.Dx(), in.Rect.Dy()
	// The largest kernel contains 65*65 samples. Even an all-white
	// red*alpha sum fits in 32 bits. Divide only once after both passes.
	addRow := func(y, sign int) {
		row := in.Pix[y*in.Stride:][:w*4]
		for x := range cols {
			c := row[x*4:][:4]
			a := int(c[3]) * sign
			cols[x].r += int(c[0]) * a
			cols[x].g += int(c[1]) * a
			cols[x].b += int(c[2]) * a
			cols[x].a += a
		}
	}
	for y := 0; y < min(h, radius); y++ {
		addRow(y, 1)
	}
	for y := 0; y < h; y++ {
		if y > radius {
			addRow(y-radius-1, -1)
		}
		if y+radius < h {
			addRow(y+radius, 1)
		}
		rows := min(y+radius+1, h) - max(0, y-radius)
		row := out.Pix[y*out.Stride:][:w*4]
		var sum sums
		for x := -radius; x < w; x++ {
			if x > radius {
				v := cols[x-radius-1]
				sum.r -= v.r
				sum.g -= v.g
				sum.b -= v.b
				sum.a -= v.a
			}
			if x+radius < w {
				v := cols[x+radius]
				sum.r += v.r
				sum.g += v.g
				sum.b += v.b
				sum.a += v.a
			}
			if x < 0 {
				continue
			}
			c := row[x*4:][:4]
			if sum.a == 0 {
				clear(c)
				continue
			}
			n := rows * (min(x+radius+1, w) - max(0, x-radius))
			c[0] = uint8((sum.r + sum.a/2) / sum.a)
			c[1] = uint8((sum.g + sum.a/2) / sum.a)
			c[2] = uint8((sum.b + sum.a/2) / sum.a)
			c[3] = uint8((sum.a + n/2) / n)
		}
	}
}
