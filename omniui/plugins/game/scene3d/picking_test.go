package scene3d

import (
	"math"
	"testing"
)

func TestPicking(t *testing.T) {
	c := DefaultCamera()
	box := Bounds{Vec3{-1, -1, -1}, Vec3{1, 1, 1}}
	ray, ok := c.ScreenRay(400, 200, 800, 400)
	if !ok {
		t.Fatal(ray)
	}
	if d, hit := ray.Intersect(box); !hit || d != 2 {
		t.Fatal(d, hit)
	}
	ray.Origin.X = 2
	if _, hit := ray.Intersect(box); hit {
		t.Fatal("parallel miss")
	}
	ray.Origin = Vec3{}
	if d, hit := ray.Intersect(box); !hit || d != 0 {
		t.Fatal(d, hit)
	}
	c.Position = Vec3{2, 3, 5}
	p := Vec3{.3, .2, -.5}
	screen, ok := c.Project(p, 800, 400)
	if !ok {
		t.Fatal(screen)
	}
	ray, ok = c.ScreenRay(screen.X, screen.Y, 800, 400)
	if !ok || math.Abs(ray.Direction.Dot(p.Sub(c.Position).unit())-1) > 1e-12 {
		t.Fatal(ray)
	}
	if _, ok = c.Project(c.Position, 800, 400); ok {
		t.Fatal("eye visible")
	}
}
