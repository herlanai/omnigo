package scene3d

import (
	"errors"
	"time"
)

// Transition follows an event, or the end of a non-looping clip when
// Event is empty. Fade blends from the captured current local pose.
type Transition struct {
	From, Event, To string
	Fade            time.Duration
}
type StateMachine struct {
	animator *Animator
	edges    map[[2]string]Transition
}

// NewStateMachine validates the graph before taking control of an Animator.
// Keep motion data immutable. Advance through the machine during playback.
func NewStateMachine(a *Animator, start string, edges []Transition) (*StateMachine, error) {
	if a == nil {
		return nil, errors.New("scene3d: missing animator")
	}
	m := &StateMachine{a, make(map[[2]string]Transition)}
	probe := Animator{Bones: a.Bones, States: a.States}
	for _, e := range edges {
		key := [2]string{e.From, e.Event}
		_, duplicate := m.edges[key]
		if duplicate || e.Fade < 0 || probe.Play(e.From) != nil || probe.Play(e.To) != nil || e.Event == "" && a.States[e.From].Loop {
			return nil, errors.New("scene3d: invalid or ambiguous transition")
		}
		m.edges[key] = e
	}
	if err := a.Play(start); err != nil {
		return nil, err
	}
	a.elapsed, a.progress, a.fade = 0, 0, 0
	return m, nil
}

func (m *StateMachine) State() string { return m.animator.state }
func (m *StateMachine) transition(e Transition) error {
	a := m.animator
	if e.Fade > 0 {
		if _, err := a.Advance(0); err != nil {
			return err
		}
		a.source = append(a.source[:0], a.pose...)
	}
	if err := a.Play(e.To); err != nil {
		return err
	}
	a.elapsed, a.progress, a.fade = 0, 0, e.Fade
	return nil
}

// Send returns false for events with no edge in this state.
func (m *StateMachine) Send(event string) (bool, error) {
	e, ok := m.edges[[2]string{m.State(), event}]
	if event == "" || !ok {
		return false, nil
	}
	return true, m.transition(e)
}

// Advance carries residual time across automatic transitions. Limit the
// number per call so malformed data cannot stall the simulation.
func (m *StateMachine) Advance(dt time.Duration) ([]Transform, error) {
	a := m.animator
	for range 256 {
		e, ok := m.edges[[2]string{a.state, ""}]
		if !ok {
			return a.Advance(dt)
		}
		keys := a.States[a.state].Keys
		left := keys[len(keys)-1].At - a.elapsed
		if dt < left {
			return a.Advance(dt)
		}
		if _, err := a.Advance(left); err != nil {
			return nil, err
		}
		dt -= left
		if err := m.transition(e); err != nil {
			return nil, err
		}
	}
	return nil, errors.New("scene3d: transition budget exceeded")
}
