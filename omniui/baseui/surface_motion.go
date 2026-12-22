package baseui

import (
	"math"
	"time"
)

// There is only one captured pointer (or Space key) on a Surface.
type pressMotion struct {
	id       string
	kind     Kind
	start    time.Duration
	from, to float64
}

const pressDuration = 220 * time.Millisecond

func (s *Surface) pressure(e *Element) float64 {
	if !e.animateSurface || e.readOnly || s.inactive || s.theme.ReduceMotion {
		return 0
	}
	m := s.press
	if m.id != e.id {
		if s.pressed == e.id {
			return 1
		}
		return 0
	}
	// Closed-form underdamped response. The sampling rate never affects it.
	u := float64(s.now-m.start) / float64(pressDuration)
	sin, cos := math.Sincos(9 * u)
	return m.to + (m.from-m.to)*math.Exp(-6*u)*(cos+2*sin/3)
}

func (s *Surface) trackPress(previous string, cancel bool) {
	if cancel {
		s.press = pressMotion{}
		return
	}
	if previous == s.pressed || s.inactive || s.theme.ReduceMotion {
		return
	}
	id, to := s.pressed, 1.
	if id == "" {
		id, to = previous, 0
	}
	item, ok := s.enabled(id)
	if !ok || !item.element.animateSurface || item.element.readOnly {
		return
	}
	// The event already changed s.pressed. Start from the previous state
	// or the instantaneous pressure of an interrupted transition.
	from := 1 - to
	if s.press.id == id {
		from = s.pressure(item.element)
	}
	if from == to {
		s.press = pressMotion{}
		return
	}
	s.press = pressMotion{id: id, kind: item.element.kind, start: s.now, from: from, to: to}
}

func (s *Surface) prunePress() {
	m := s.press
	item, ok := s.enabled(m.id)
	if !ok || !item.element.animateSurface || item.element.readOnly || item.element.kind != m.kind ||
		(m.to == 1) != (s.pressed == m.id) || s.now-m.start >= pressDuration {
		s.press = pressMotion{}
	}
}

func selectedChildID(e *Element) string {
	for _, c := range e.children {
		if c.selected && !c.hidden {
			return c.id
		}
	}
	return ""
}

// Interpolate in the row's local coordinates so scrolling never drags the
// indicator away from its track. The children and their focus rings stay put.
func (s *Surface) indicator(item entry) Rect {
	e := item.element
	if !e.animateSurface || e.kind != RowKind {
		return Rect{}
	}
	i, ok := s.index[selectedChildID(e)]
	if !ok {
		return Rect{}
	}
	to := s.entries[i].bounds
	if m, ok := s.selections[e.id]; ok {
		from := m.indicator
		u := s.selectionPosition(e)
		to.X += (item.bounds.X + from.X - to.X) * (1 - u)
		to.W += (from.W - to.W) * (1 - u)
	}
	return to
}

const arrivalDuration = 240 * time.Millisecond

func (s *Surface) pressWithin(e *Element) float64 {
	if !e.animateSurface {
		return 0
	}
	id := s.press.id
	if id == "" {
		id = s.pressed
	}
	if !s.within(id, e.id) {
		return 0
	}
	if i, ok := s.index[id]; ok {
		return s.pressure(s.entries[i].element)
	}
	return 0
}

func (s *Surface) arriving(e *Element) bool {
	if s.inactive || s.theme.ReduceMotion || e.hidden || e.disabled || e.readOnly || e.notifications != nil {
		return false
	}
	i, exists := s.index[e.id]
	if !exists || s.entries[i].element.kind != e.kind {
		return s.root != nil && (overlay(e) || e.reveal || e.toast != nil || e.kind == BadgeKind)
	}
	old := s.entries[i].element
	return e.transitionKey != old.transitionKey || e.kind == BadgeKind && e.text != old.text || e.invalid && !old.invalid
}

func (s *Surface) pruneArrivals() {
	for id, start := range s.arrivals {
		i, ok := s.index[id]
		if !ok || s.entries[i].disabled || !s.entries[i].element.animateSurface || s.entries[i].element.readOnly || s.now-start >= arrivalDuration {
			delete(s.arrivals, id)
		}
	}
}

func (s *Surface) arrival(id string) float64 {
	start, ok := s.arrivals[id]
	if !ok {
		return 1
	}
	u := min(1., float64(s.now-start)/float64(arrivalDuration))
	return 1 - (1-u)*(1-u)*(1-u)
}

// Intersect the entire subtree with the opening pane. The logical bounds,
// focus order, layout, and input targets remain stable throughout.
func (s *Surface) revealEntry(item entry) entry {
	for a := item; ; {
		e := a.element
		if _, ok := s.arrivals[e.id]; ok && (overlay(e) || e.reveal || e.toast != nil) {
			r := a.bounds
			rest := 1 - s.arrival(e.id)
			if e.kind == PopupKind {
				anchor := s.entries[s.index[e.anchor]].bounds
				dh, dw := r.H*.87*rest, r.W*.24*rest
				if anchor.Y >= r.Y+r.H {
					r.Y += dh
				}
				if anchor.X > r.X {
					r.X += dw
				}
				r.W -= dw
				r.H -= dh
			} else if e.reveal {
				r.H *= 1 - rest
			} else {
				offset := min(32., r.H*.6) * rest
				r.Y += offset
				r.H -= offset
			}
			if item.element == e {
				item.bounds = r
			}
			item.clip = intersect(item.clip, r)
			item.paintClip = intersect(item.paintClip, r)
		}
		if a.parent == "" || overlay(e) {
			break
		}
		a = s.entries[s.index[a.parent]]
	}
	return item
}
