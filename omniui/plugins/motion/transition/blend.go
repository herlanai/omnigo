// Package transition blends consecutive scenes in premultiplied RGBA.
package transition

import (
	"errors"
	"image"
)

type Kind int

const (
	Fade Kind = iota
	Wipe
	Slide
	Dissolve
)

func (k Kind) Valid() bool { return k >= Fade && k <= Dissolve }

// Blend replaces incoming with a blend from previous at progress 0 to incoming
// at progress 1. Both images must have the same size and disjoint storage.
func (k Kind) Blend(incoming, previous *image.RGBA, progress float64) error {
	if !k.Valid() || !(progress >= 0 && progress <= 1) || incoming == nil || previous == nil || incoming.Rect.Size() != previous.Rect.Size() {
		return errors.New("motion: invalid transition")
	}
	w, h := incoming.Rect.Dx(), incoming.Rect.Dy()
	x := int(progress*float64(w)) * 4
	a := int(progress*256 + .5)
	for y := range h {
		dst := incoming.Pix[y*incoming.Stride:][:w*4]
		src := previous.Pix[y*previous.Stride:][:w*4]
		switch k {
		case Slide:
			copy(dst[len(dst)-x:], dst[:x])
			copy(dst[:len(dst)-x], src[x:])
		case Dissolve:
			for j := 0; j < len(dst); j += 4 {
				n := uint32(y*w+j/4) * 0x9e3779b9
				n = (n ^ (n >> 16)) * 0x85ebca6b
				if float64(n)/4294967296 >= progress {
					copy(dst[j:j+4], src[j:j+4])
				}
			}
		case Wipe:
			copy(dst[x:], src[x:])
		case Fade:
			for j, v := range dst {
				dst[j] = byte((int(v)*a + int(src[j])*(256-a) + 128) >> 8)
			}
		}
	}
	return nil
}
