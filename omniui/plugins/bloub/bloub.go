// Package bloub provides optional, animated Go avatars for OmniUI.
// All artwork, including the fibres of a plush body, is generated locally.
package bloub

import (
	"image"
	"image/color"
	"math"
	"slices"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

type Style uint8

const (
	Flat Style = iota
	Plush
)

type Shape uint8

const (
	Ghost Shape = iota
	Circle
	Pebble
	Squircle
	Capsule
	Triangle
	Hexagon
	Cloud
	Droplet
	Square
	Diamond
	Pentagon
	Jellyfish
	Octopus
)

type Expression uint8

const (
	Neutral Expression = iota
	Attentive
	Surprised
	Excited
	Happy
	Laughing
	Angry
	Sad
	Scared
	Wary
	Confused
	Curious
	Proud
	Shy
	Unimpressed
	Sleepy
)

type Mode uint8

const (
	Idle Mode = iota
	Thinking
	Wink
	Wide
	Notify
	Asleep
	Failed
	Orbit
	Burst
)

// Step is a single segment in a looping animation.
type Step struct {
	Mode     Mode
	Duration time.Duration
}

// Options are copied when building an element. Zero Size means 96 DIP.
// Zero colors select a violet body, contrasting eyes and a blue badge.
// A nonempty Cycle overrides Mode. Paused holds the current pose, including
// its gaze. FrozenAt samples a still frame without moving the live clock.
type Options struct {
	Shape              Shape
	Expression         Expression
	Mode               Mode
	Size               float64
	Color, Eyes, Badge color.NRGBA
	Follow, Paused     bool
	FrozenAt           *time.Duration
	Cycle              []Step
}

// State belongs to one mounted avatar on the UI goroutine. Keep it across
// View calls. Its zero value is ready to use. Only one body texture is kept.
type State struct {
	last, elapsed        time.Duration
	running, initialized bool
	mode                 Mode
	cycle                []Step
	gazeX, gazeY         float64
	body                 *image.NRGBA
	key                  bodyKey
}

// BloubBot shows a flat avatar. The supplied label is its accessible name.
func BloubBot(id, label string, s *State, o Options) *ui.Element {
	return bot(id, label, s, Flat, o)
}

// PlushBot shows a soft, textured avatar with raised eyes.
func PlushBot(id, label string, s *State, o Options) *ui.Element {
	return bot(id, label, s, Plush, o)
}

func (o Options) validate() time.Duration {
	if math.IsNaN(o.Size) || o.Size < 0 || o.Size > 1024 || o.Shape > Octopus || o.Expression > Sleepy || o.Mode > Burst {
		panic("bloub: invalid avatar options")
	}
	var total time.Duration
	for _, step := range o.Cycle {
		if step.Mode > Burst || step.Duration <= 0 || step.Duration > math.MaxInt64-total {
			panic("bloub: invalid animation cycle")
		}
		total += step.Duration
	}
	return total
}

func (o Options) pose(at, total time.Duration) (Mode, float64) {
	if total > 0 {
		at %= total
		for _, step := range o.Cycle {
			if at < step.Duration {
				return step.Mode, at.Seconds()
			}
			at -= step.Duration
		}
	}
	return o.Mode, at.Seconds()
}

func bot(id, label string, s *State, style Style, o Options) *ui.Element {
	if s == nil {
		panic("bloub: nil avatar state")
	}
	if o.Size == 0 {
		o.Size = 96
	}
	total := o.validate()
	o.Cycle = slices.Clone(o.Cycle)
	frozen := o.FrozenAt != nil
	var still time.Duration
	if frozen {
		still = max(0, *o.FrozenAt)
	}
	// A new gesture starts at zero even if the previous one ran for
	// several seconds. A View rebuild with the same sequence keeps time.
	selectPose := func(now time.Duration) {
		if !frozen && (s.mode != o.Mode || !slices.Equal(s.cycle, o.Cycle)) {
			s.mode, s.cycle, s.elapsed, s.last = o.Mode, o.Cycle, 0, now
		}
	}
	view := ui.Canvas(id, label, func(p *ui.Painter, r ui.Rect) {
		if p.Clip().W <= 0 || p.Clip().H <= 0 {
			return
		}
		reduced := p.Theme().ReduceMotion
		if !s.initialized {
			s.initialized, s.last, s.running = true, p.Now(), true
		}
		if o.Paused || frozen || reduced {
			s.running = false
		}
		selectPose(p.Now())
		at := s.elapsed
		if frozen {
			at = still
		} else if reduced {
			at = 0
		}
		x, y := 0., 0.
		if o.Follow && !reduced && !frozen {
			if !o.Paused {
				s.gazeX, s.gazeY = 0, 0
				if px, py, ok := p.PointerPosition(); ok {
					dx, dy := px-r.X-r.W/2, py-r.Y-r.H/2
					distance := math.Hypot(dx, dy)
					factor := 1 / math.Hypot(distance, max(16, min(r.W, r.H)*.5))
					s.gazeX, s.gazeY = dx*factor, dy*factor
				}
			}
			x, y = s.gazeX, s.gazeY
		}
		mode, sec := o.pose(at, total)
		s.draw(p, r, style, o, mode, sec, x, y)
	}).Width(o.Size).Height(o.Size)
	return view.ObserveFrame(func(now time.Duration, active, reduced bool) {
		if active {
			selectPose(now)
		}
		play := active && !reduced && !frozen && !o.Paused
		if play && s.running && now > s.last {
			s.elapsed += now - s.last
		}
		s.initialized, s.last, s.running = true, now, play
		if !active {
			s.gazeX, s.gazeY = 0, 0
		}
	}).AnimateWhile(func() bool { return !o.Paused && !frozen })
}

// Preview draws a fixed pose in a custom surface, for instance inside a
// selection button. The rectangle sets the size. It never advances playback.
func (s *State) Preview(p *ui.Painter, r ui.Rect, style Style, o Options, at time.Duration) {
	if style > Plush {
		panic("bloub: invalid style")
	}
	mode, sec := o.pose(max(0, at), o.validate())
	s.draw(p, r, style, o, mode, sec, 0, 0)
}
