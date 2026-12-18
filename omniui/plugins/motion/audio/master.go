package audio

import (
	"context"
	"errors"
	"math"
	"time"
)

// MasterSettings is an offline stereo insert. Mixes and compression are 0..1.
// Peak is a linear sample peak target; zero only attenuates overloads.
type MasterSettings struct {
	Reverb, Echo, Compression, Peak float64
	Delay, FadeIn, FadeOut          time.Duration
}

type delayLine struct {
	data   []float64
	cursor int
	low    float64
}

func (d *delayLine) comb(x float64) float64 {
	v := d.data[d.cursor]
	d.low += .46 * (v - d.low)
	d.data[d.cursor] = x + .72*d.low
	d.cursor = (d.cursor + 1) % len(d.data)
	return v
}

// Master applies stereo room reflections, ping-pong delay, linked compression,
// fades and peak gain. Tail processing stays inside the original duration.
func Master(ctx context.Context, s Sound, m MasterSettings) (Sound, error) {
	if err := ctx.Err(); err != nil {
		return Sound{}, err
	}
	if s.Len() == 0 || len(s.Samples)%2 != 0 || s.Len() > 600*SampleRate {
		return Sound{}, errors.New("audio: invalid master input")
	}
	for _, x := range []float64{m.Reverb, m.Echo, m.Compression, m.Peak} {
		if !(x >= 0 && x <= 1) {
			return Sound{}, errors.New("audio: invalid master level")
		}
	}
	if m.Delay < 0 || m.Delay > 4*time.Second || m.FadeIn < 0 || m.FadeOut < 0 || m.FadeIn > 10*time.Minute || m.FadeOut > 10*time.Minute {
		return Sound{}, errors.New("audio: invalid master time")
	}
	if m.Delay == 0 {
		m.Delay = 375 * time.Millisecond
	}
	delay := make([][2]float64, max(1, samples(m.Delay)))
	var room [2][4]delayLine
	for ch := range room {
		for j, length := range []int{1423, 1601, 1867, 2053} {
			room[ch][j].data = make([]float64, length+ch*47)
		}
	}
	in, out := samples(m.FadeIn), samples(m.FadeOut)
	dst := make([]float32, len(s.Samples))
	var env, peak float64
	for i := range s.Len() {
		if i%4096 == 0 && ctx.Err() != nil {
			return Sound{}, ctx.Err()
		}
		v := [2]float64{float64(s.Samples[2*i]), float64(s.Samples[2*i+1])}
		mono := (v[0] + v[1]) * .5
		d := &delay[i%len(delay)]
		tap := *d
		for ch := range v {
			if m.Reverb > 0 {
				var wet float64
				for j := range room[ch] {
					wet += room[ch][j].comb(mono)
				}
				v[ch] += m.Reverb * wet * .24
			}
			if m.Echo > 0 {
				d[ch] = .41 * tap[1-ch]
				if ch == 0 {
					d[ch] += mono
				}
				v[ch] += m.Echo * tap[ch]
			}
		}
		gain := 1.
		if m.Compression > 0 {
			amp := max(math.Abs(v[0]), math.Abs(v[1]))
			k := .00022
			if amp > env {
				k = .005
			}
			env += k * (amp - env)
			if env > .16 {
				gain = math.Pow(.16/env, .75*m.Compression)
			}
		}
		if in > 0 {
			gain *= min(1, float64(i)/float64(in))
		}
		if out > 0 {
			gain *= min(1, float64(s.Len()-1-i)/float64(out))
		}
		for ch, x := range v {
			dst[2*i+ch] = float32(x * gain)
			peak = max(peak, math.Abs(float64(dst[2*i+ch])))
		}
	}
	if !(peak <= math.MaxFloat32) {
		return Sound{}, errors.New("audio: nonfinite master")
	}
	if peak > 0 && (m.Peak > 0 || peak > 1) {
		target := m.Peak
		if target == 0 {
			target = 1
		}
		for i, v := range dst {
			if i%8192 == 0 && ctx.Err() != nil {
				return Sound{}, ctx.Err()
			}
			dst[i] = float32(float64(v) * target / peak)
		}
	}
	return Sound{Samples: dst}, ctx.Err()
}
