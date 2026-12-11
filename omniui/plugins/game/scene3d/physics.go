package scene3d

import (
	"errors"
	"math"
	"time"
)

// Collider is an axis-aligned box around the body's center.
type Collider struct{ Half Vec3 }
type RigidBody struct {
	Collider
	Position, Velocity       Vec3
	InverseMass, Restitution float64 // zero inverse mass is static
	Grounded                 bool
}

func (b RigidBody) Bounds() Bounds { return Bounds{b.Position.Sub(b.Half), b.Position.Add(b.Half)} }

type Physics struct {
	Gravity Vec3
	Bodies  []RigidBody
}

// Step integrates one fixed step and solves box contacts in stable pair order.
// Use small steps relative to collider size. This is a discrete solver.
func (p *Physics) Step(dt time.Duration) error {
	if dt <= 0 || dt > time.Second/10 || !valid(p.Gravity) || len(p.Bodies) > 2048 {
		return errors.New("scene3d: invalid physics step")
	}
	for _, b := range p.Bodies {
		if !valid(b.Position) || !valid(b.Velocity) || !valid(b.Half) || min(b.Half.X, b.Half.Y, b.Half.Z) <= 0 || !finite(b.InverseMass) || b.InverseMass < 0 || !finite(b.Restitution) || b.Restitution < 0 || b.Restitution > 1 {
			return errors.New("scene3d: invalid body")
		}
	}
	for i := range p.Bodies {
		b := &p.Bodies[i]
		b.Grounded = false
		if b.InverseMass > 0 {
			b.Velocity = b.Velocity.Add(p.Gravity.Scale(dt.Seconds()))
			b.Position = b.Position.Add(b.Velocity.Scale(dt.Seconds()))
		}
	}
	for range 4 {
		for i := range p.Bodies {
			for j := i + 1; j < len(p.Bodies); j++ {
				resolve(&p.Bodies[i], &p.Bodies[j])
			}
		}
	}
	return nil
}
func resolve(a, b *RigidBody) {
	sum := a.InverseMass + b.InverseMass
	if sum == 0 {
		return
	}
	d := a.Position.Sub(b.Position)
	h := a.Half.Add(b.Half)
	x, y, z := h.X-math.Abs(d.X), h.Y-math.Abs(d.Y), h.Z-math.Abs(d.Z)
	penetration := min(x, y, z)
	if penetration < 0 {
		return
	}
	var n Vec3
	switch penetration {
	case y:
		n.Y = math.Copysign(1, d.Y)
	case x:
		n.X = math.Copysign(1, d.X)
	default:
		n.Z = math.Copysign(1, d.Z)
	}
	a.Position = a.Position.Add(n.Scale(penetration * a.InverseMass / sum))
	b.Position = b.Position.Sub(n.Scale(penetration * b.InverseMass / sum))
	speed := a.Velocity.Sub(b.Velocity).Dot(n)
	if speed <= 0 {
		impulse := -(1 + min(a.Restitution, b.Restitution)) * speed / sum
		a.Velocity = a.Velocity.Add(n.Scale(impulse * a.InverseMass))
		b.Velocity = b.Velocity.Sub(n.Scale(impulse * b.InverseMass))
		if n.Y > 0 && a.InverseMass > 0 {
			a.Grounded = true
		}
		if n.Y < 0 && b.InverseMass > 0 {
			b.Grounded = true
		}
	}
}

type CharacterController struct{ Speed, JumpSpeed float64 }

// Drive applies horizontal input and a grounded jump before Physics.Step.
func (c CharacterController) Drive(b *RigidBody, x, z float64, jump bool) {
	if b == nil || b.InverseMass <= 0 {
		return
	}
	k := c.Speed / max(1, math.Hypot(x, z))
	b.Velocity.X, b.Velocity.Z = x*k, z*k
	if jump && b.Grounded {
		b.Velocity.Y = c.JumpSpeed
		b.Grounded = false
	}
}
