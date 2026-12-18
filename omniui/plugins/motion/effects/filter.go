// Package effects applies blur and color adjustments after shutter sampling.
package effects

import (
	"context"
	"errors"
	"image"
	"math"
)

// Settings are applied after shutter sampling. Blur is a radius in physical pixels.
// Exposure is measured in stops. Saturation is an adjustment (-1 for grayscale).
type Settings struct {
	Blur                           int
	Exposure, Saturation, Vignette float64
}

func (e Settings) Validate() error {
	if !(e.Blur >= 0 && e.Blur <= 128 && e.Exposure >= -8 && e.Exposure <= 8 && e.Saturation >= -1 && e.Saturation <= 3 && e.Vignette >= 0 && e.Vignette <= 1) {
		return errors.New("motion: invalid effects")
	}
	return nil
}

// Processor reuses a scratch buffer across frames. Own one per render goroutine.
type Processor struct{ scratch *image.RGBA }

// A separable box filter with edge replication. Work is linear in pixel count.
func blurPass(ctx context.Context, dst, src []byte, lines, length, srcLine, srcStep, dstLine, dstStep, radius int) error {
	for line := range lines {
		if err := ctx.Err(); err != nil {
			return err
		}
		base := line * srcLine
		for ch := range 4 {
			at := func(i int) int { return base + min(length-1, max(0, i))*srcStep + ch }
			sum := 0
			for j := -radius; j <= radius; j++ {
				sum += int(src[at(j)])
			}
			for x := range length {
				dst[line*dstLine+x*dstStep+ch] = byte((sum + radius) / (radius*2 + 1))
				sum += int(src[at(x+radius+1)]) - int(src[at(x-radius)])
			}
		}
	}
	return nil
}

// Apply filters dst in place, including non-contiguous RGBA subimages.
func (r *Processor) Apply(ctx context.Context, dst *image.RGBA, e Settings) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := e.Validate(); err != nil {
		return err
	}
	if dst == nil || dst.Rect.Empty() {
		return errors.New("motion: missing effect image")
	}
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	if e.Blur > 0 {
		if r.scratch == nil || r.scratch.Rect.Size() != dst.Rect.Size() {
			r.scratch = image.NewRGBA(dst.Rect)
		}
		if err := blurPass(ctx, r.scratch.Pix, dst.Pix, h, w, dst.Stride, 4, r.scratch.Stride, 4, e.Blur); err != nil {
			return err
		}
		if err := blurPass(ctx, dst.Pix, r.scratch.Pix, w, h, 4, r.scratch.Stride, 4, dst.Stride, e.Blur); err != nil {
			return err
		}
	}
	if e.Saturation == 0 && e.Exposure == 0 && e.Vignette == 0 {
		return nil
	}
	gain := math.Exp2(e.Exposure)
	for y := range h {
		if err := ctx.Err(); err != nil {
			return err
		}
		dy := float64(2*y+1)/float64(h) - 1
		for x := range w {
			px := dst.Pix[y*dst.Stride+x*4:][:4]
			dx := float64(2*x+1)/float64(w) - 1
			brightness := gain * (1 - e.Vignette*(dx*dx+dy*dy)/2)
			luma := .2126*float64(px[0]) + .7152*float64(px[1]) + .0722*float64(px[2])
			for i := range 3 {
				v := float64(px[i])
				px[i] = byte(min(float64(px[3]), max(0, (v+(v-luma)*e.Saturation)*brightness+.5)))
			}
		}
	}
	return nil
}
