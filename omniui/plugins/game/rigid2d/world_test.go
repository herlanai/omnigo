package rigid2d

import (
	b "github.com/ByteArena/box2d"
	"github.com/herlanai/omnigo/omniui/plugins/game"
	"math"
	"testing"
	"time"
)

func TestWorld(t *testing.T) {
	w, _ := New(game.Point{Y: 10})
	ball := Body{Mode: Dynamic, Bullet: true, Shapes: []Shape{{Radius: .25, Density: 1, Friction: .3}}}
	for _, x := range []struct {
		id string
		d  Body
	}{
		{"ground", Body{Mode: Static, Position: game.Point{Y: 4}, Shapes: []Shape{{Half: game.Point{X: 10, Y: .05}, Friction: .5}}}},
		{"gate", Body{Mode: Static, Position: game.Point{Y: 2}, Shapes: []Shape{{Half: game.Point{X: 3, Y: .2}, Sensor: true}}}},
		{"ball", ball},
	} {
		if err := w.Add(x.id, x.d); err != nil {
			t.Fatal(err)
		}
	}
	var enter, exit int
	for range 180 {
		events, err := w.Step(time.Second / 60)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range events {
			if e.Sensor {
				if e.Begin {
					enter++
				} else {
					exit++
				}
			}
		}
	}
	p := w.Body("ball").GetPosition()
	if enter != 1 || exit != 1 || math.Abs(p.Y-3.7) > .03 || w.Body("ball").IsAwake() {
		t.Fatal(enter, exit, p)
	}
	if !w.Remove("ball") || w.Remove("ball") {
		t.Fatal("remove")
	}
	ball.Velocity.Y = 110
	ball.Position.Y = 3
	if err := w.Add("fast", ball); err != nil {
		t.Fatal(err)
	}
	w.Step(time.Second / 60)
	if w.Body("fast").GetPosition().Y >= 4 {
		t.Fatal("tunneled")
	}
}
func TestJoint(t *testing.T) {
	w, _ := New(game.Point{Y: 9})
	if w.Add("pivot", Body{Mode: Static, Shapes: []Shape{{Radius: .1}}}) != nil || w.Add("bob", Body{Mode: Dynamic, Position: game.Point{X: 2}, Shapes: []Shape{{Half: game.Point{X: .2, Y: .3}, Density: 1}}}) != nil {
		t.Fatal("add")
	}
	pivot, bob := w.Body("pivot"), w.Body("bob")
	j := b.MakeB2RevoluteJointDef()
	j.Initialize(pivot, bob, pivot.GetPosition())
	if _, err := w.Joint(&j); err != nil {
		t.Fatal(err)
	}
	bob.ApplyLinearImpulseToCenter(b.MakeB2Vec2(0, .2), true)
	for range 40 {
		w.Step(time.Second / 60)
	}
	p := bob.GetPosition()
	if math.Abs(math.Hypot(p.X, p.Y)-2) > .02 || math.Abs(bob.GetAngle()) < .1 {
		t.Fatal(p, bob.GetAngle())
	}
	if !w.Remove("pivot") {
		t.Fatal("remove")
	}
	if _, err := w.Joint(&j); err == nil {
		t.Fatal("removed joint accepted")
	}
}
