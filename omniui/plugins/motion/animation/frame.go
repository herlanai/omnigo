// Package animation samples local frame time, keyframes and damped springs.
package animation

import (
	"math"
	"math/rand/v2"
	"sort"
	"time"
)

// Frame is local to the active scene. Position includes fractional blur samples.
// Width and Height are logical points, Time is measured from the scene start.
type Frame struct {
	Index, Frames, FPS, Width, Height int
	Position                          float64
	Time                              time.Duration
}

func (f Frame) Progress() float64           { return min(1, f.Position/float64(max(1, f.Frames-1))) }
func (f Frame) Rand(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, uint64(f.Index))) }

// Interpolate samples a clamped piecewise linear curve at the local frame.
// Invalid keyframe tables are programming errors.
func (f Frame) Interpolate(keys, values []float64) float64 {
	if len(keys) == 0 || len(keys) != len(values) {
		panic("motion: mismatched keyframes")
	}
	for i, k := range keys {
		if math.IsNaN(k) || math.IsInf(k, 0) || i > 0 && k <= keys[i-1] {
			panic("motion: keys must increase")
		}
	}
	i := sort.SearchFloat64s(keys, f.Position)
	if i == 0 {
		return values[0]
	}
	if i == len(keys) {
		return values[i-1]
	}
	t := (f.Position - keys[i-1]) / (keys[i] - keys[i-1])
	return values[i-1] + t*(values[i]-values[i-1])
}

func Smooth(t float64) float64 { t = max(0, min(1, t)); return t * t * (3 - 2*t) }

type SpringConfig struct{ Mass, Stiffness, Damping float64 }

// Spring solves a unit step from rest, including critical and overdamped cases.
// Zero parameters select mass 1, stiffness 100 and damping 12.
func (f Frame) Spring(c SpringConfig) float64 {
	if c.Mass == 0 {
		c.Mass = 1
	}
	if c.Stiffness == 0 {
		c.Stiffness = 100
	}
	if c.Damping == 0 {
		c.Damping = 12
	}
	if !(c.Mass > 0 && c.Stiffness > 0 && c.Damping > 0) {
		panic("motion: invalid spring")
	}
	t := f.Position / float64(f.FPS)
	a := c.Damping / (2 * c.Mass)
	d := c.Stiffness/c.Mass - a*a
	if math.Abs(d) < 1e-9 {
		return 1 - (1+a*t)*math.Exp(-a*t)
	}
	if d > 0 {
		w := math.Sqrt(d)
		return 1 - math.Exp(-a*t)*(math.Cos(w*t)+a/w*math.Sin(w*t))
	}
	w := math.Sqrt(-d)
	return 1 - ((a+w)*math.Exp((w-a)*t)-(a-w)*math.Exp((-a-w)*t))/(2*w)
}
