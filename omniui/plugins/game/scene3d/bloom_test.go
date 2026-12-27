package scene3d

import (
	"bytes"
	"image"
	"math/rand/v2"
	"testing"
)

// A direct separable reference keeps the original precision, accumulation
// order and black border. Round-to-nearest can expose even a one-ulp change.
func referenceBloom(img *image.NRGBA, strength float64) {
	width, height := img.Rect.Dx(), img.Rect.Dy()
	horizontal := make([]float32, width*height)
	for ch := range 3 {
		for y := range height {
			for x := range width {
				var sum float32
				for k := max(0, x-2); k <= min(width-1, x+2); k++ {
					sum += max(0, float32(img.Pix[(y*width+k)*4+ch])-180)
				}
				horizontal[y*width+x] = sum / 5
			}
		}
		for y := range height {
			for x := range width {
				var sum float32
				for k := max(0, y-2); k <= min(height-1, y+2); k++ {
					sum += horizontal[k*width+x]
				}
				i := (y*width+x)*4 + ch
				img.Pix[i] = channel(float64(img.Pix[i]) + strength*float64(sum)/5)
			}
		}
	}
}

func TestBloomMatchesReference(t *testing.T) {
	var w WorldRenderer
	rng := rand.New(rand.NewPCG(7, 9))
	for _, width := range []int{1, 2, 3, 4, 5, 119, 8} {
		for _, height := range []int{1, 2, 3, 4, 5, 95, 7} {
			for _, strength := range []float64{0.7, 1, 2.5, 50} {
				got := image.NewNRGBA(image.Rect(0, 0, width, height))
				for i := range got.Pix {
					got.Pix[i] = byte(rng.Uint32())
				}
				want := *got
				want.Pix = bytes.Clone(got.Pix)
				referenceBloom(&want, strength)
				w.bloom(got, strength)
				if !bytes.Equal(want.Pix, got.Pix) {
					t.Fatalf("bloom mismatch at %dx%d, strength %g", width, height, strength)
				}
			}
		}
	}
}

// Reset the image inside the timed loop to keep the highlight distribution
// identical for each iteration. Include the copy in the cost of both versions.
func BenchmarkBloom720p(b *testing.B) {
	img := image.NewNRGBA(image.Rect(0, 0, 1280, 720))
	source := make([]byte, len(img.Pix))
	rng := rand.New(rand.NewPCG(7, 9))
	for i := range source {
		source[i] = byte(rng.Uint32())
	}
	var w WorldRenderer
	w.bloom(img, .7)
	b.ReportAllocs()
	for b.Loop() {
		copy(img.Pix, source)
		w.bloom(img, .7)
	}
}
