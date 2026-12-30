package glasskit

import (
	"math"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// spring follows the owning Surface's monotonic clock, including on remount.
// There is no polling between gestures.
type spring struct {
	from, to, value float64
	started, now    time.Duration
	moving          bool
}

func (s *spring) set(x float64) { s.value, s.to, s.moving = x, x, false }
func (s *spring) aim(x float64) {
	if s.moving && x == s.to {
		return
	}
	s.from, s.to, s.started, s.moving = s.value, x, s.now, s.value != x
}
func (s *spring) advance(now time.Duration, active, reduced bool) {
	s.now = now
	if !s.moving {
		return
	}
	u := float64(now-s.started) / float64(280*time.Millisecond)
	if reduced || !active || u >= 1 || u < 0 {
		s.set(s.to)
		return
	}
	sin, cos := math.Sincos(8 * u)
	s.value = s.to + (s.from-s.to)*math.Exp(-6*u)*(cos+.75*sin)
}
func (s *spring) sample(p *ui.Painter) float64 {
	if p.Theme().ReduceMotion {
		return s.to
	}
	return s.value
}
func (s *spring) bind(e *ui.Element) *ui.Element {
	return e.ObserveFrame(s.advance).AnimateWhile(func() bool { return s.moving })
}
