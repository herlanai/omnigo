package game

import (
	"image/color"
	"time"
)

type Particle struct {
	Position, Velocity Point
	Life               time.Duration
	Radius             float64
	Color              color.NRGBA
}

// Particles is a bounded, stable-order emitter. Live elements are borrowed.
type Particles struct {
	Limit   int
	Gravity Point
	live    []Particle
}

func (p *Particles) Emit(v Particle) bool {
	if v.Life <= 0 || v.Radius <= 0 || len(p.live) >= p.Limit {
		return false
	}
	p.live = append(p.live, v)
	return true
}
func (p *Particles) Live() []Particle { return p.live }
func (p *Particles) Step(dt time.Duration) {
	if dt <= 0 {
		return
	}
	out := p.live[:0]
	t := dt.Seconds()
	for _, v := range p.live {
		if dt >= v.Life {
			continue
		}
		v.Life -= dt
		v.Position.X += (v.Velocity.X + .5*p.Gravity.X*t) * t
		v.Position.Y += (v.Velocity.Y + .5*p.Gravity.Y*t) * t
		v.Velocity = v.Velocity.Add(Point{p.Gravity.X * t, p.Gravity.Y * t})
		out = append(out, v)
	}
	p.live = out
}

type Trail struct {
	points      []Point
	head, count int
}

func NewTrail(capacity int) *Trail {
	return &Trail{points: make([]Point, max(0, min(65536, capacity)))}
}
func (t *Trail) Push(p Point) {
	if len(t.points) == 0 {
		return
	}
	t.points[t.head] = p
	t.head = (t.head + 1) % len(t.points)
	t.count = min(t.count+1, len(t.points))
}
func (t *Trail) Reset() { t.head = 0; t.count = 0 }
func (t *Trail) Segments(draw func(a, b Point, strength float64)) {
	for i := 1; i < t.count; i++ {
		j := (t.head + len(t.points) - t.count + i - 1) % len(t.points)
		draw(t.points[j], t.points[(j+1)%len(t.points)], float64(i)/float64(t.count-1))
	}
}
