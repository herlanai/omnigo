package animation

import (
	"math"
	"testing"
)

func TestFrame(t *testing.T) {
	f := Frame{Position: 5, Index: 5, FPS: 30}
	if f.Interpolate([]float64{0, 10, 20}, []float64{0, 4, 0}) != 2 || f.Rand(42).Uint64() != f.Rand(42).Uint64() {
		t.Fatal("helpers")
	}
	for _, d := range []float64{12, 20, 40} {
		f.Position = 0
		if math.Abs(f.Spring(SpringConfig{Damping: d})) > 1e-9 {
			t.Fatal("spring initial")
		}
		f.Position = 300
		if math.Abs(f.Spring(SpringConfig{Damping: d})-1) > 1e-8 {
			t.Fatal("spring final")
		}
	}
}
