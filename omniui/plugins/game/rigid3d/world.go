// Package rigid3d provides optional rotating box and sphere dynamics in
// scene3d world coordinates. This backend uses discrete contacts.
package rigid3d

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/gazed/vu/math/lin"
	"github.com/gazed/vu/physics"
	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
)

// Body has either Radius or Half set. Zero mass means static.
// Rotation is an XYZW unit quaternion, defaulting to identity.
type Body struct {
	Position, Velocity, Half s.Vec3
	Radius, Mass             float64
	Rotation                 [4]float64
}

// World is owned by one goroutine. Gravity is acceleration along negative Y.
type World struct {
	Gravity float64
	bodies  []physics.Body
	ids     map[string]int
	mass    []float64
	names   []string
	failed  error
}

func bounded(v ...float64) bool {
	for _, x := range v {
		if !(math.Abs(x) <= 1e6) {
			return false
		}
	}
	return true
}
func vector(v s.Vec3) bool { return bounded(v.X, v.Y, v.Z) }

func (w *World) Add(id string, d Body) error {
	_, exists := w.ids[id]
	sphere := d.Radius >= .005 && d.Half == (s.Vec3{})
	box := d.Radius == 0 && min(d.Half.X, d.Half.Y, d.Half.Z) >= .005
	q := d.Rotation
	if q == ([4]float64{}) {
		q[3] = 1
	}
	norm := q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3]
	if id == "" || exists || w.failed != nil || !(sphere || box) || !bounded(d.Radius, d.Mass) || d.Mass < 0 || (d.Mass != 0 && d.Mass < .0001) || !vector(d.Half) || !vector(d.Position) || !vector(d.Velocity) || !(math.Abs(norm-1) < 1e-6) || d.Mass == 0 && d.Velocity != (s.Vec3{}) {
		return errors.New("rigid3d: invalid body or duplicate ID")
	}
	var body *physics.Body
	if sphere {
		body = physics.NewSphere(d.Radius, d.Mass == 0)
	} else {
		body = physics.NewBox(d.Half.X, d.Half.Y, d.Half.Z, d.Mass == 0)
	}
	body.SetPosition(lin.V3(d.Position))
	body.SetScale(lin.V3{X: 1, Y: 1, Z: 1})
	body.SetRotation(lin.Q{X: q[0], Y: q[1], Z: q[2], W: q[3]})
	if d.Mass > 0 {
		body.SetMass(d.Mass)
		body.Push(d.Velocity.X, d.Velocity.Y, d.Velocity.Z)
	}
	if w.ids == nil {
		w.ids = make(map[string]int)
	}
	w.ids[id] = len(w.bodies)
	w.bodies = append(w.bodies, *body)
	w.names = append(w.names, id)
	w.mass = append(w.mass, d.Mass)
	return nil
}

// Remove retires a body and releases its collider data.
func (w *World) Remove(id string) bool {
	i, ok := w.ids[id]
	if !ok {
		return false
	}
	last := len(w.bodies) - 1
	w.bodies[i], w.names[i], w.mass[i] = w.bodies[last], w.names[last], w.mass[last]
	w.ids[w.names[i]] = i
	delete(w.ids, id)
	w.bodies[last] = physics.Body{}
	w.names[last] = ""
	w.bodies, w.names, w.mass = w.bodies[:last], w.names[:last], w.mass[:last]
	return true
}

// Impulse applies a linear impulse at the center of mass.
func (w *World) Impulse(id string, impulse s.Vec3) bool {
	i, ok := w.ids[id]
	if !ok || w.failed != nil || w.mass[i] == 0 || !vector(impulse) {
		return false
	}
	v := impulse.Scale(1 / w.mass[i])
	b := &w.bodies[i]
	if !vector(s.Vec3(*b.Velocity()).Add(v)) {
		return false
	}
	b.Activate(true)
	b.Push(v.X, v.Y, v.Z)
	return true
}

// Force applies a world-space force at an offset from the center for one tick.
func (w *World) Force(id string, offset, force s.Vec3) bool {
	i, ok := w.ids[id]
	if !ok || w.failed != nil || w.mass[i] == 0 || !vector(offset) || !vector(force) {
		return false
	}
	b := &w.bodies[i]
	b.Activate(true)
	b.AddForce(lin.V3(offset), lin.V3(force), false)
	return true
}

func (w *World) Pose(id string) (s.Transform, bool) {
	i, ok := w.ids[id]
	if !ok || w.failed != nil {
		return s.Transform{}, false
	}
	b := &w.bodies[i]
	q := b.Rotation()
	rot := func(v lin.V3) s.Vec3 { return s.Vec3(*v.MultQ(&v, q)) }
	return s.Transform{X: rot(lin.V3{X: 1}), Y: rot(lin.V3{Y: 1}), Z: rot(lin.V3{Z: 1}), Origin: s.Vec3(*b.Position())}, true
}

// The solver stores the active body slice globally. Serialize simulations
// across independent worlds and release that reference on return.
var solver sync.Mutex

// Step advances a fixed tick. Discard the world after a solver failure.
func (w *World) Step(dt time.Duration) (err error) {
	if w.failed != nil {
		return w.failed
	}
	if dt <= 0 || dt > 100*time.Millisecond || !bounded(w.Gravity) || w.Gravity < 0 {
		return errors.New("rigid3d: invalid timestep or gravity")
	}
	if len(w.bodies) == 0 {
		return nil
	}
	for i := range w.bodies {
		w.bodies[i].SetGravity(w.Gravity)
	}
	solver.Lock()
	defer solver.Unlock()
	defer func() {
		if v := recover(); v != nil {
			w.failed = fmt.Errorf("rigid3d: solver failure: %v", v)
			err = w.failed
		}
	}()
	defer physics.Simulate(nil, dt.Seconds())
	physics.Simulate(w.bodies, dt.Seconds())
	for i := range w.bodies {
		b := &w.bodies[i]
		q := b.Rotation()
		if !vector(s.Vec3(*b.Position())) || !vector(s.Vec3(*b.Velocity())) || !bounded(q.X, q.Y, q.Z, q.W) {
			w.failed = errors.New("rigid3d: solver outside world bounds")
			return w.failed
		}
	}
	return nil
}
