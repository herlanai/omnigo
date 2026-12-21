package scene3d

import (
	"image/color"
	"testing"
)

func TestNavMesh(t *testing.T) {
	m, _ := Terrain(4, 2, 1, []float64{0, 0, 1, 1, 0, 0, 1, 1}, color.NRGBA{})
	n, err := NewNavMesh(m, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, b := Vec3{-1.25, .1, 0}, Vec3{1.25, 1.1, 0}
	path := n.Path(a, b, .2)
	if len(path) < 5 || path[0].Y != 0 || path[len(path)-1].Y != 1 || n.Path(a, b, .01) != nil {
		t.Fatal(path)
	}
	for _, p := range path {
		if p.Y != min(1, max(0, p.X+.5)) {
			t.Fatal("off mesh", p)
		}
	}
	n, err = NewNavMesh(m, func(a, b, c Vec3) bool { return a.Y == b.Y && b.Y == c.Y })
	if err != nil || n.Path(a, b, .2) != nil {
		t.Fatal("disconnected")
	}
	if _, err = NewNavMesh(nil, nil); err == nil {
		t.Fatal("nil mesh")
	}
}
