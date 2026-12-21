package scene3d

import (
	"testing"
	"time"
)

func TestMachine(t *testing.T) {
	clip := func(x float64) Motion {
		pose := []JointPose{{Offset: Vec3{X: x}}}
		return Motion{Keys: []Keyframe{{0, pose}, {time.Second, pose}}}
	}
	a := Animator{Bones: []Bone{{-1, Identity()}}, States: map[string]Motion{"A": clip(0), "B": clip(10)}}
	edges := []Transition{{"A", "run", "B", time.Second}, {"B", "stop", "A", time.Second}, {"B", "", "A", 0}}
	if _, err := NewStateMachine(&a, "A", append(edges, edges[0])); err == nil {
		t.Fatal("ambiguous")
	}
	m, err := NewStateMachine(&a, "A", edges)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := m.Send("stop"); ok {
		t.Fatal("wrong edge")
	}
	m.Send("run")
	check := func(x float64) {
		p, err := m.Advance(time.Second / 2)
		if err != nil || p[0].Origin.X != x {
			t.Fatal(err, p)
		}
	}
	check(5)
	m.Send("stop")
	check(2.5)
	m.Send("run")
	_, err = m.Advance(time.Second + time.Millisecond)
	if err != nil || m.State() != "A" || a.elapsed != time.Millisecond {
		t.Fatal(m.State(), a.elapsed, err)
	}
}

func TestFadeAcrossLoop(t *testing.T) {
	motion := func(x float64) Motion {
		pose := []JointPose{{Offset: Vec3{X: x}}}
		return Motion{Loop: true, Keys: []Keyframe{{0, pose}, {time.Millisecond, pose}}}
	}
	a := Animator{Bones: []Bone{{-1, Identity()}}, States: map[string]Motion{"a": motion(0), "b": motion(4)}}
	m, err := NewStateMachine(&a, "a", []Transition{{"a", "go", "b", time.Second}})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := m.Send("go"); !ok || err != nil {
		t.Fatal(err)
	}
	p, err := m.Advance(time.Second / 2)
	if err != nil || p[0].Origin.X != 2 {
		t.Fatal(p, err)
	}
}
