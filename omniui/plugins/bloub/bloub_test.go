package bloub

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func canvas(t *testing.T, dark bool) *ui.Surface {
	t.Helper()
	s, err := ui.NewSurface(160, 120, ui.NewTheme(dark))
	check(t, err)
	t.Cleanup(func() { s.Close() })
	return s
}
func paint(t *testing.T, s *ui.Surface, scale float64) *image.RGBA {
	t.Helper()
	img, err := s.RenderScaled(scale, nil)
	check(t, err)
	return img
}

func TestAvatarClockAndSuspension(t *testing.T) {
	s := canvas(t, false)
	var state State
	o := Options{Size: 96, Mode: Thinking}
	mount := func() { check(t, s.Mount(PlushBot("bot", "Assistant is thinking", &state, o))) }
	mount()
	first := paint(t, s, 2)
	body := state.body
	if !s.NeedsAnimation() {
		t.Fatal("no initial frame request")
	}
	check(t, s.Advance(time.Second/3))
	mount()
	moved := paint(t, s, 2)
	if bytes.Equal(first.Pix, moved.Pix) || body != state.body {
		t.Fatal("static animation or regenerated fur")
	}
	o.Paused = true
	mount()
	check(t, s.Advance(20*time.Second))
	if !bytes.Equal(moved.Pix, paint(t, s, 2).Pix) || s.NeedsAnimation() {
		t.Fatal("pause changed pose or requested work")
	}
	o.Paused = false
	mount()
	check(t, s.Advance(21*time.Second))
	if !bytes.Equal(moved.Pix, paint(t, s, 2).Pix) {
		t.Fatal("pause time leaked into animation")
	}
	s.SetActive(false)
	paint(t, s, 2)
	if _, ok := s.NextWakeup(); ok {
		t.Fatal("request while inactive")
	}
	s.SetActive(true)
	check(t, s.Advance(40*time.Second))
	if !bytes.Equal(moved.Pix, paint(t, s, 2).Pix) {
		t.Fatal("resume jumped")
	}
	for _, disabled := range []bool{false, true} {
		check(t, s.Mount(PlushBot("bot", "Assistant", &state, o).Disabled(disabled).ReadOnly(!disabled)))
		check(t, s.Advance(41*time.Second))
		if s.NeedsAnimation() || !bytes.Equal(moved.Pix, paint(t, s, 2).Pix) {
			t.Fatal("inactive control moved")
		}
	}
	check(t, s.Mount(ui.Column("root", PlushBot("bot", "Assistant", &state, o)).Hidden(true)))
	if s.NeedsAnimation() {
		t.Fatal("hidden avatar animating")
	}
	mount()
	check(t, s.Mount(ui.Text("other", "Other")))
	if _, ok := s.NextWakeup(); ok || state.running {
		t.Fatal("unmount did not release clock")
	}
}

func TestCycleSnapshotsAndStillFrames(t *testing.T) {
	s := canvas(t, false)
	var state State
	cycle := []Step{{Wink, time.Second}, {Thinking, 2 * time.Second}}
	o := Options{Cycle: cycle}
	check(t, s.Mount(BloubBot("bot", "Assistant", &state, o)))
	cycle[1].Mode = Notify
	check(t, s.Advance(0))
	wink := paint(t, s, 1)
	check(t, s.Advance(time.Second))
	thinking := paint(t, s, 1)
	if bytes.Equal(wink.Pix, thinking.Pix) {
		t.Fatal("cycle never changed state")
	}
	check(t, s.Advance(3*time.Second))
	if !bytes.Equal(wink.Pix, paint(t, s, 1).Pix) {
		t.Fatal("cycle did not wrap")
	}
	freeze := time.Duration(0)
	check(t, s.Mount(BloubBot("bot", "Assistant", &state, Options{Mode: Thinking, FrozenAt: &freeze, Follow: true})))
	freeze = time.Second
	check(t, s.Advance(11*time.Second))
	check(t, s.Pointer(ui.PointerEvent{Kind: "move", X: 20, Y: 20}))
	if s.NeedsAnimation() || !bytes.Equal(thinking.Pix, paint(t, s, 1).Pix) || state.elapsed != 3*time.Second {
		t.Fatal("frozen pose mutated or changed live position")
	}
	check(t, s.Mount(BloubBot("bot", "Assistant", &state, Options{Mode: Wink})))
	if !bytes.Equal(wink.Pix, paint(t, s, 1).Pix) {
		t.Fatal("gesture failed to restart")
	}
}

func TestPointerFollowAndReducedMotion(t *testing.T) {
	s := canvas(t, true)
	var state State
	o := Options{Size: 84, Follow: true, Expression: Curious}
	clicked := false
	view := func() *ui.Element {
		return ui.Column("root", BloubBot("face", "Assistant", &state, o), ui.Button("button", "Send", func() { clicked = true })).Gap(0)
	}
	check(t, s.Mount(view()))
	original := paint(t, s, 1.25)
	for _, x := range []float64{2, 150} {
		check(t, s.Pointer(ui.PointerEvent{Kind: "move", X: x, Y: 100}))
		paint(t, s, 1.25)
		if (x < 70) != (state.gazeX < 0) || state.gazeY <= 0 {
			t.Fatalf("wrong gaze %.2f,%.2f", state.gazeX, state.gazeY)
		}
	}
	check(t, s.Pointer(ui.PointerEvent{Kind: "leave"}))
	if !bytes.Equal(original.Pix, paint(t, s, 1.25).Pix) {
		t.Fatal("gaze retained on leave")
	}
	for _, kind := range []string{"down", "up"} {
		check(t, s.Pointer(ui.PointerEvent{Kind: kind, X: 80, Y: 100}))
	}
	if !clicked {
		t.Fatal("avatar intercepted button input")
	}
	check(t, s.Mount(view().Disabled(true)))
	paint(t, s, 1)
	if state.gazeX != 0 || state.gazeY != 0 {
		t.Fatal("disabled avatar followed pointer")
	}
	theme := ui.NewTheme(true)
	theme.ReduceMotion = true
	check(t, s.SetTheme(theme))
	check(t, s.Mount(view()))
	snapshot := paint(t, s, 1)
	check(t, s.Pointer(ui.PointerEvent{Kind: "move", X: 3, Y: 3}))
	check(t, s.Advance(5*time.Second))
	if s.NeedsAnimation() || !bytes.Equal(snapshot.Pix, paint(t, s, 1).Pix) {
		t.Fatal("reduced motion changed frame")
	}
}

func TestBodyBoundsAndFur(t *testing.T) {
	for shape := Ghost; shape <= Octopus; shape++ {
		key := bodyKey{Flat, shape, color.NRGBA{R: 45, G: 120, B: 255, A: 255}, 96}
		var a, b State
		flat := a.texture(key)
		key.style = Plush
		plush := a.texture(key)
		if !bytes.Equal(plush.Pix, b.texture(key).Pix) || bytes.Equal(flat.Pix, plush.Pix) {
			t.Fatal("fur is missing or unstable", shape)
		}
		for _, img := range []*image.NRGBA{flat, plush} {
			if img.NRGBAAt(0, 0).A != 0 || img.NRGBAAt(48, 48).A != 255 {
				t.Fatal("unexpected silhouette", shape)
			}
		}
	}
	for _, scale := range []float64{1, 1.25, 2, 3} {
		s := canvas(t, false)
		var a, b State
		for mode := Idle; mode <= Burst; mode++ {
			o := Options{Size: 28, Shape: Cloud, Mode: mode}
			check(t, s.Mount(ui.Row("both", BloubBot("one", "First", &a, o), PlushBot("two", "Second", &b, o)).Gap(0)))
			img := paint(t, s, scale)
			if img.RGBAAt(int(60*scale), int(12*scale)) != img.RGBAAt(0, 0) {
				t.Fatalf("escaped clip mode %d", mode)
			}
		}
	}
}
func TestInvalidOptions(t *testing.T) {
	for _, o := range []Options{{Size: -1}, {Size: math.NaN()}, {Size: 1025}, {Mode: 255}, {Shape: 255}, {Expression: 255}, {Cycle: []Step{{Idle, 0}}}, {Cycle: []Step{{Idle, math.MaxInt64}, {Wide, 1}}}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("accepted invalid options %+v", o)
				}
			}()
			BloubBot("bot", "", new(State), o)
		}()
	}
}
