// Package marbledrop is a small editable physics puzzle and game export example.
package marbledrop

import (
	_ "embed"
	"errors"
	"math"
	"time"

	"github.com/herlanai/omnigo/omniui/plugins/game"
	"github.com/herlanai/omnigo/omniui/plugins/game/rigid2d"
)

//go:embed level.json
var Default []byte

type level = game.PackedScene[rigid2d.Body]

var size = game.Point{X: 16, Y: 8}

type run struct {
	world   *rigid2d.World
	loop    game.Loop
	trail   *game.Trail
	last    game.Point
	elapsed time.Duration
	done    string
}

const hitGoal = "命中！"

func load(data []byte) (*level, error) {
	l, err := game.DecodeScene[rigid2d.Body](data)
	if err != nil {
		return nil, err
	}
	if len(l.Nodes) > 128 {
		return nil, errors.New("too many objects")
	}
	required := map[string]string{"ball": "marble", "ramp": "rail", "goal": "finish"}
	for name, b := range l.Resources {
		if err := b.Validate(); err != nil {
			return nil, err
		}
		if len(b.Shapes) != 1 || b.Position != (game.Point{}) || b.Angle != 0 {
			return nil, errors.New("expected one centered shape")
		}
		s := b.Shapes[0]
		if s.Offset != (game.Point{}) || s.Angle != 0 || s.Sensor != (name == "finish") || s.Radius > 1 || s.Half.X > 5 || s.Half.Y > 1 || s.Filter != nil ||
			(name == "marble" && (s.Radius == 0 || b.Mode != rigid2d.Dynamic)) || (name != "marble" && b.Mode != rigid2d.Static) || (name == "rail" || name == "finish") && s.Half.X == 0 {
			return nil, errors.New("incompatible marble resource")
		}
	}
	for _, n := range l.Nodes {
		if n.Parent != "" || n.Offset.X < 0 || n.Offset.Y < 0 || n.Offset.X > size.X || n.Offset.Y > size.Y || math.Abs(n.Angle) > 1000 {
			return nil, errors.New("invalid board placement")
		}
		if required[n.ID] == n.Resource {
			delete(required, n.ID)
		}
		if n.Resource == "marble" && n.ID != "ball" || n.Resource == "finish" && n.ID != "goal" {
			return nil, errors.New("duplicate ball or goal")
		}
	}
	if len(required) > 0 {
		return nil, errors.New("scene needs ball, ramp and goal")
	}
	return l, nil
}

// Validate is used by the export command before creating the release.
func Validate(data []byte) error { _, err := load(data); return err }

func launch(l *level) (*run, error) {
	instance, err := l.Instantiate()
	if err != nil {
		return nil, err
	}
	world, err := rigid2d.New(game.Point{Y: 14})
	if err != nil {
		return nil, err
	}
	for _, n := range instance.World {
		d := instance.Resources[n.Resource]
		d.Position, d.Angle = n.Offset, n.Angle
		if err := world.Add(n.ID, d); err != nil {
			return nil, err
		}
	}
	pos := world.Body("ball").GetPosition()
	r := &run{world: world, trail: game.NewTrail(128), last: game.Point{X: pos.X, Y: pos.Y}}
	r.trail.Push(r.last)
	return r, nil
}
func (r *run) tick(dt time.Duration) {
	if r.done != "" {
		return
	}
	events, err := r.world.Step(dt)
	if err != nil {
		r.done = err.Error()
		return
	}
	// Sample in world space on simulation steps. Slow rolls and sleeping
	// marbles should not replace a useful shot history with coincident points.
	pos := r.world.Body("ball").GetPosition()
	if math.Hypot(pos.X-r.last.X, pos.Y-r.last.Y) >= .22 {
		r.last = game.Point{X: pos.X, Y: pos.Y}
		r.trail.Push(r.last)
	}
	r.elapsed += dt
	for _, c := range events {
		if c.Begin && (c.A == "goal" && c.B == "ball" || c.B == "goal" && c.A == "ball") {
			r.done = hitGoal
			return
		}
	}
	if pos.Y > size.Y+.35 || pos.X < -.35 || pos.X > size.X+.35 || r.elapsed >= 8*time.Second {
		r.done = "未命中，调整斜坡再试"
	}
}
