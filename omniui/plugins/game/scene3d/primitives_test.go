package scene3d

import (
	"image/color"
	"math"
	"testing"
)

func TestPrimitiveMeshes(t *testing.T) {
	tint := color.NRGBA{43, 205, 193, 255}
	check := func(name string, m *Mesh, err error, vertices, faces int, half Vec3) {
		t.Helper()
		if err != nil || m.VertexCount() != vertices || m.FaceCount() != faces {
			t.Fatal(name, "geometry", err)
		}
		if b, ok := m.Bounds(); !ok || b.Min != half.Scale(-1) || b.Max != half {
			t.Fatal(name, b)
		}
		// Every oriented edge must have exactly one reversed neighbor,
		// including the last segment and cap seams.
		edges := map[[2]int]int{}
		for _, f := range m.faces {
			for i, a := range f.Vertices {
				edges[[2]int{a, f.Vertices[(i+1)%3]}]++
			}
		}
		for e, count := range edges {
			if count != 1 || edges[[2]int{e[1], e[0]}] != 1 {
				t.Fatal(name, "open or duplicate edge", e)
			}
		}
		for _, tri := range m.AppendTo(nil, Identity()) {
			n := tri.B.Sub(tri.A).Cross(tri.C.Sub(tri.A))
			out := tri.A.Add(tri.B).Add(tri.C).Scale(1.0 / 3)
			if name == "torus" {
				out = out.Sub(Vec3{X: out.X, Z: out.Z}.unit().Scale(2))
			}
			if n.Dot(out) <= 0 || tri.Color != tint {
				t.Fatal(name, "inverted or degenerate face", tri)
			}
		}
	}
	m, err := Cylinder(1, 4, 16, tint)
	check("cylinder", m, err, 34, 64, Vec3{1, 2, 1})
	m, err = Cone(1, 4, 16, tint)
	check("cone", m, err, 18, 32, Vec3{1, 2, 1})
	m, err = Torus(2, .5, 16, 8, tint)
	check("torus", m, err, 128, 256, Vec3{2.5, .5, 2.5})
}

func TestPrimitiveBudgets(t *testing.T) {
	for _, v := range []float64{math.NaN(), math.Inf(1), 0, -1} {
		if _, err := Cylinder(v, 1, 3, color.NRGBA{}); err == nil {
			t.Fatal(v)
		}
		if _, err := Cone(1, v, 3, color.NRGBA{}); err == nil {
			t.Fatal(v)
		}
		if _, err := Torus(2, v, 3, 3, color.NRGBA{}); err == nil {
			t.Fatal(v)
		}
	}
	for _, n := range []int{-1, 2, 4097, math.MaxInt} {
		if _, err := Cone(1, 1, n, color.NRGBA{}); err == nil {
			t.Fatal(n)
		}
		if _, err := Torus(2, .5, n, 3, color.NRGBA{}); err == nil {
			t.Fatal(n)
		}
	}
	if _, err := Torus(1, 1, 16, 8, color.NRGBA{}); err == nil {
		t.Fatal("self-intersecting ring")
	}
	if _, err := Torus(2, 1, 1000, 501, color.NRGBA{}); err == nil {
		t.Fatal("too many vertices")
	}
}

func TestRayAtY(t *testing.T) {
	c := DefaultCamera()
	c.Position = Vec3{X: -2, Y: 4, Z: 6}
	want := Vec3{X: .32, Y: 1, Z: -1}
	p, ok := c.Project(want, 800, 500)
	r, valid := c.ScreenRay(p.X, p.Y, 800, 500)
	got, hit := r.AtY(want.Y)
	d := got.Sub(want)
	if !ok || !valid || !hit || d.Dot(d) > 1e-24 || got.Y != want.Y {
		t.Fatal(p, r, got)
	}
	for _, plane := range []float64{math.NaN(), math.Inf(1), c.Position.Y + 1} {
		if _, hit := r.AtY(plane); hit {
			t.Fatal(plane)
		}
	}
	if _, hit := (Ray{Direction: Vec3{Z: 1}}).AtY(0); hit {
		t.Fatal("parallel ray")
	}
}
