package audio

import (
	"math"
	"math/cmplx"
	"time"
)

// Spectrum fills 1..128 logarithmic bands (47 Hz to 16 kHz) with linear
// amplitudes. A centered 2048-frame Hann window is zero padded at boundaries.
// Channels are measured independently so opposite phase does not cancel.
func (s Sound) Spectrum(at time.Duration, bands []float64) {
	clear(bands)
	if len(bands) == 0 || len(bands) > 128 || at < 0 || at >= s.Duration() {
		return
	}
	const n = 2048
	center := samples(at)
	var data [n]complex128
	for ch := range 2 {
		for i := range n {
			j := center + i - n/2
			data[i] = 0
			if j >= 0 && j < s.Len() {
				data[i] = complex(float64(s.Samples[2*j+ch])*(.5-.5*math.Cos(2*math.Pi*float64(i)/n)), 0)
			}
		}
		for i, j := 1, 0; i < n; i++ {
			mask := n >> 1
			for ; j&mask != 0; mask >>= 1 {
				j ^= mask
			}
			j |= mask
			if i < j {
				data[i], data[j] = data[j], data[i]
			}
		}
		for span := 2; span <= n; span *= 2 {
			root := cmplx.Rect(1, -2*math.Pi/float64(span))
			for start := 0; start < n; start += span {
				w := complex(1., 0)
				for j := start; j < start+span/2; j++ {
					u, v := data[j], w*data[j+span/2]
					data[j], data[j+span/2] = u+v, u-v
					w *= root
				}
			}
		}
		for i := range bands {
			edge := func(k int) int {
				return int(math.Round(2 * math.Pow(16000.*n/(2*SampleRate), float64(k)/float64(len(bands)))))
			}
			lo, hi := edge(i), edge(i+1)
			for j := lo; j < max(lo+1, hi); j++ {
				bands[i] = max(bands[i], cmplx.Abs(data[j])*4/n)
			}
		}
	}
}
