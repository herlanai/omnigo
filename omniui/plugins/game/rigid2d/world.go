// Package rigid2d integrates the pure Go ByteArena port of Box2D.
// Use metres, radians and seconds. Each world belongs to a single goroutine.
package rigid2d

import (
	"errors"
	"math"
	"sync"
	"time"

	b "github.com/ByteArena/box2d"
	"github.com/herlanai/omnigo/omniui/plugins/game"
)

type Mode string

const (
	Static    Mode = "static"
	Dynamic   Mode = "dynamic"
	Kinematic Mode = "kinematic"
)

// Shape is a circle (Radius) or rectangle (Half) relative to the body.
// An omitted Filter accepts all layers. Dynamic shapes require positive density.
type Shape struct {
	Half                                  game.Point
	Radius                                float64
	Offset                                game.Point
	Angle, Density, Friction, Restitution float64
	Sensor                                bool
	Filter                                *b.B2Filter
}
type Body struct {
	Mode                                       Mode
	Position, Velocity                         game.Point
	Angle, Spin, LinearDamping, AngularDamping float64
	Bullet, FixedRotation                      bool
	Shapes                                     []Shape
}
type Contact struct {
	A, B          string
	Begin, Sensor bool
}

type World struct {
	engine b.B2World
	bodies map[string]*b.B2Body
	events []Contact
}

// The port maintains process-wide profiling counters and contact factories.
var solver sync.Mutex

func vec(p game.Point) b.B2Vec2 { return b.MakeB2Vec2(p.X, p.Y) }
func bounded(v ...float64) bool {
	for _, x := range v {
		if !(math.Abs(x) <= 1e6) {
			return false
		}
	}
	return true
}

func New(gravity game.Point) (*World, error) {
	if !bounded(gravity.X, gravity.Y) {
		return nil, errors.New("rigid2d: invalid gravity")
	}
	w := &World{engine: b.MakeB2World(vec(gravity)), bodies: make(map[string]*b.B2Body)}
	w.engine.SetContactFilter(&b.B2ContactFilter{})
	w.engine.SetContactListener(listener{w})
	return w, nil
}

func (d Body) Validate() error {
	if d.Mode != Static && d.Mode != Dynamic && d.Mode != Kinematic || len(d.Shapes) < 1 || len(d.Shapes) > 64 ||
		!bounded(d.Position.X, d.Position.Y, d.Velocity.X, d.Velocity.Y, d.Angle, d.Spin, d.LinearDamping, d.AngularDamping) || min(d.LinearDamping, d.AngularDamping) < 0 {
		return errors.New("rigid2d: invalid body")
	}
	for _, s := range d.Shapes {
		circle := s.Radius >= .005 && s.Half == (game.Point{})
		box := s.Radius == 0 && min(s.Half.X, s.Half.Y) >= .005
		if !(circle || box) || !bounded(s.Offset.X, s.Offset.Y, s.Half.X, s.Half.Y, s.Radius, s.Angle, s.Density, s.Friction, s.Restitution) || min(s.Density, s.Friction, s.Restitution) < 0 || s.Restitution > 1 || d.Mode == Dynamic && s.Density < .0001 {
			return errors.New("rigid2d: invalid shape or material")
		}
	}
	return nil
}

func (w *World) Add(id string, d Body) error {
	if id == "" || w.bodies[id] != nil {
		return errors.New("rigid2d: empty or duplicate body ID")
	}
	if err := d.Validate(); err != nil {
		return err
	}
	def := b.MakeB2BodyDef()
	if d.Mode == Dynamic {
		def.Type = b.B2BodyType.B2_dynamicBody
	} else if d.Mode == Kinematic {
		def.Type = b.B2BodyType.B2_kinematicBody
	}
	def.UserData = id
	def.Position, def.LinearVelocity = vec(d.Position), vec(d.Velocity)
	def.Angle, def.AngularVelocity = d.Angle, d.Spin
	def.LinearDamping, def.AngularDamping = d.LinearDamping, d.AngularDamping
	def.Bullet, def.FixedRotation = d.Bullet, d.FixedRotation
	body := w.engine.CreateBody(&def)
	for _, s := range d.Shapes {
		f := b.MakeB2FixtureDef()
		f.Friction, f.Restitution, f.Density, f.IsSensor = s.Friction, s.Restitution, s.Density, s.Sensor
		f.Filter = b.MakeB2Filter()
		if s.Filter != nil {
			f.Filter = *s.Filter
		}
		if s.Radius > 0 {
			shape := b.MakeB2CircleShape()
			shape.M_radius, shape.M_p = s.Radius, vec(s.Offset)
			f.Shape = &shape
		} else {
			shape := b.MakeB2PolygonShape()
			shape.SetAsBoxFromCenterAndAngle(s.Half.X, s.Half.Y, vec(s.Offset), s.Angle)
			f.Shape = &shape
		}
		body.CreateFixtureFromDef(&f)
	}
	w.bodies[id] = body
	return nil
}

// Body returns a borrowed Box2D body for forces, impulses and pose queries.
// Do not replace its user data, destroy it or use it after Remove.
func (w *World) Body(id string) *b.B2Body { return w.bodies[id] }
func (w *World) Remove(id string) bool {
	body := w.bodies[id]
	if body == nil {
		return false
	}
	w.engine.DestroyBody(body)
	delete(w.bodies, id)
	return true
}

// Joint accepts a Box2D joint definition initialized with bodies from this world.
func (w *World) Joint(d b.B2JointDefInterface) (b.B2JointInterface, error) {
	if d == nil || d.GetBodyA() == nil || d.GetBodyB() == nil || d.GetBodyA() == d.GetBodyB() || d.GetBodyA().GetWorld() != &w.engine || d.GetBodyB().GetWorld() != &w.engine {
		return nil, errors.New("rigid2d: invalid joint bodies")
	}
	for _, body := range []*b.B2Body{d.GetBodyA(), d.GetBodyB()} {
		id, _ := body.GetUserData().(string)
		if w.bodies[id] != body {
			return nil, errors.New("rigid2d: removed joint body")
		}
	}
	return w.engine.CreateJoint(d), nil
}

// Step advances one fixed tick and drains fixture transitions including
// removals since the previous tick. Keep dt small (typically 1/60 s).
func (w *World) Step(dt time.Duration) ([]Contact, error) {
	if dt <= 0 || dt > 100*time.Millisecond {
		return nil, errors.New("rigid2d: invalid timestep")
	}
	solver.Lock()
	defer solver.Unlock()
	w.engine.Step(dt.Seconds(), 8, 3)
	out := w.events
	w.events = nil
	return out, nil
}

type listener struct{ w *World }

func (l listener) record(c b.B2ContactInterface, begin bool) {
	a, z := c.GetFixtureA(), c.GetFixtureB()
	l.w.events = append(l.w.events, Contact{a.GetBody().GetUserData().(string), z.GetBody().GetUserData().(string), begin, a.IsSensor() || z.IsSensor()})
}
func (l listener) BeginContact(c b.B2ContactInterface)               { l.record(c, true) }
func (l listener) EndContact(c b.B2ContactInterface)                 { l.record(c, false) }
func (listener) PreSolve(b.B2ContactInterface, b.B2Manifold)         {}
func (listener) PostSolve(b.B2ContactInterface, *b.B2ContactImpulse) {}
