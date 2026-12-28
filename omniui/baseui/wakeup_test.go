package baseui

import (
	"testing"
	"time"
)

func TestObserveFrameBehavioralWakeup(t *testing.T) {
	s := surface(t)
	theme := NewTheme(false)
	theme.ReduceMotion = true
	s.SetTheme(theme)
	remaining := time.Second
	tick := func() *Element {
		return Canvas("clock", "Clock", nil).Height(50).
			ObserveFrame(func(now time.Duration, active, reduced bool) {
				if active {
					remaining = time.Second - now
				}
			}).WakeAfter(func(time.Duration) time.Duration { return remaining })
	}
	check := func(expect time.Duration) {
		t.Helper()
		delay, ok := s.NextWakeup()
		if delay != expect || ok != (expect > 0) {
			t.Fatalf("next (%v, %v), want %v", delay, ok, expect)
		}
	}
	mount(t, s, tick())
	check(time.Second)
	if err := s.Advance(time.Second - 1); err != nil {
		t.Fatal(err)
	}
	check(time.Millisecond)
	if err := s.Advance(time.Second); err != nil {
		t.Fatal(err)
	}
	check(0)
	remaining = time.Second
	s.SetActive(false)
	check(0)
	s.SetActive(true)
	check(time.Second)
	mount(t, s, tick().ReadOnly(true))
	check(0)
	mount(t, s, tick().Disabled(true))
	check(0)
	mount(t, s, Column("root", Text("spacer", "").Height(1000), tick()))
	check(0)
	mount(t, s, Text("plain", "Idle"))
	check(0)
}
