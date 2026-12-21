package rigid3d

import (
	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
	"testing"
	"time"
)

func TestDrop(t *testing.T) {
	for _, d := range []Body{{Radius: .5}, {Half: s.Vec3{X: .5, Y: .5, Z: .5}}} {
		w := World{Gravity: 9.81}
		d.Mass = 2
		d.Position.Y = 3
		if err := w.Add("floor", Body{Half: s.Vec3{X: 5, Y: .5, Z: 5}, Position: s.Vec3{Y: -.5}}); err != nil {
			t.Fatal(err)
		}
		if err := w.Add("fall", d); err != nil {
			t.Fatal(err)
		}
		for range 300 {
			if err := w.Step(time.Second / 120); err != nil {
				t.Fatal(err)
			}
		}
		p, ok := w.Pose("fall")
		if !ok || p.Origin.Y < .45 || p.Origin.Y > .58 {
			t.Fatal(d, p)
		}
	}
}
func TestTorque(t *testing.T) {
	var w World
	if w.Add("box", Body{Half: s.Vec3{X: 1, Y: 1, Z: 1}, Mass: 1}) != nil || !w.Force("box", s.Vec3{X: 1}, s.Vec3{Y: 50}) {
		t.Fatal("force")
	}
	if err := w.Step(time.Second / 60); err != nil {
		t.Fatal(err)
	}
	p, _ := w.Pose("box")
	if p.X.Y == 0 || p.Origin.Y <= 0 {
		t.Fatal(p)
	}
}

func TestImpulseAndRemoval(t *testing.T) {
	var w World
	if w.Add("anchor", Body{Radius: 1}) != nil || w.Add("ball", Body{Radius: 1, Mass: 2}) != nil {
		t.Fatal("add")
	}
	if w.Impulse("anchor", s.Vec3{X: 1}) || !w.Remove("anchor") || w.Remove("anchor") {
		t.Fatal("static or removal")
	}
	if !w.Impulse("ball", s.Vec3{X: 2}) {
		t.Fatal("impulse")
	}
	if err := w.Step(time.Second / 10); err != nil {
		t.Fatal(err)
	}
	p, ok := w.Pose("ball")
	if !ok || p.Origin.X < .099 || p.Origin.X > .101 {
		t.Fatal(p)
	}
}
