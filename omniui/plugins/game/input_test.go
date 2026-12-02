package game

import "testing"

func TestActionEdgesAndRebind(t *testing.T) {
	var m InputMap
	m.Bind("Left", "move")
	m.Bind("A", "move")
	m.Set("Left", true)
	m.Set("A", true)
	m.Set("Left", false)
	if got := m.State("move"); got != (ActionState{Down: true, JustPressed: true}) {
		t.Fatal(got)
	}
	m.EndStep()
	m.Set("A", true)
	if got := m.State("move"); got != (ActionState{Down: true}) {
		t.Fatal(got)
	}
	m.Bind("A", "jump")
	if got := m.State("move"); got != (ActionState{JustReleased: true}) {
		t.Fatal(got)
	}
	m.Set("A", true)
	m.Set("A", false)
	if got := m.State("jump"); got != (ActionState{JustPressed: true, JustReleased: true}) {
		t.Fatal(got)
	}
	m.Reset()
	if m.State("jump") != (ActionState{}) || !m.Set("A", true) {
		t.Fatal("reset lost binding or kept state")
	}
	m.Bind("A", "")
	if m.Set("A", true) {
		t.Fatal("unbound source handled")
	}
}
