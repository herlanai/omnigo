package scene3d

import (
	"math/rand"
	"testing"
)

// The scalar coverage test is independent of scanline trimming. Exercise
// both windings, flat edges, subpixel slivers and offscreen endpoints.
func TestScanSpanContainsCoveredSamples(t *testing.T) {
	rng := rand.New(rand.NewSource(19))
	edge := func(a, b Vec3, x, y float64) float64 { return (b.X-a.X)*(y-a.Y) - (b.Y-a.Y)*(x-a.X) }
	point := func() Vec3 { return Vec3{X: rng.Float64()*180 - 30, Y: rng.Float64()*110 - 25} }
	for i := range 200 {
		a, b, c := point(), point(), point()
		switch i % 4 {
		case 1:
			a.Y = 22.5
			b.Y = a.Y
		case 2:
			b.Y = a.Y + 1e-8
		case 3:
			c.X = b.X
		}
		for y := .5; y < 60; y++ {
			lo, hi := scanSpan(a, b, c, y, 0, 119)
			for x := range 120 {
				px := float64(x) + .5
				e, f, g := edge(a, b, px, y), edge(b, c, px, y), edge(c, a, px, y)
				inside := min(e, f, g) >= 0 || max(e, f, g) <= 0
				if inside && (x < lo || x > hi) {
					t.Fatalf("missed (%d,%v) in triangle %v %v %v", x, y, a, b, c)
				}
			}
		}
	}
}

func TestFrustumPlaneMasks(t *testing.T) {
	f := clipVolume{near: 1, far: 5, tangent: 1, aspect: 2}
	for plane, p := range []Vec3{{Z: .5}, {Z: 6}, {X: -5, Z: 2}, {X: 5, Z: 2}, {Y: -3, Z: 2}, {Y: 3, Z: 2}} {
		if f.outside(p) != 1<<plane || f.distance(p, plane) >= 0 {
			t.Fatal(plane, p)
		}
	}
	if f.outside(Vec3{X: 2, Y: -1, Z: 1}) != 0 {
		t.Fatal("boundary excluded")
	}
}

func TestSteadyStateRenderAllocations(t *testing.T) {
	var r Renderer
	s := Scene{Triangles: []Triangle{{A: Vec3{X: -9}, B: Vec3{Y: 12}, C: Vec3{X: 1, Y: -1}}}}
	render := func() {
		_, stats, err := r.Render(s, DefaultCamera(), 96, 64)
		if err != nil || stats.Pixels == 0 {
			t.Fatal(stats, err)
		}
	}
	render()
	if n := testing.AllocsPerRun(20, render); n != 0 {
		t.Fatalf("allocated %.1f times per frame", n)
	}
}
