package offroad

import (
	"math"
	"os"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestStageAndRestart(t *testing.T) {
	g := New()
	g.Key(ui.KeyEvent{Key: "Up"})
	for i := 0; i < 60*120 && g.running; i++ {
		// Aim down the trail using the same steering range as pointer input.
		g.steer = math.Atan2(route(g.distance+9)-g.x, 9) / .83
		g.step(time.Second / 60)
	}
	if g.running || g.distance != finish || g.passed != len(gates) || g.missed != 0 {
		t.Fatalf("distance %.1f, gates %d, missed %d", g.distance, g.passed, g.missed)
	}
	result := g.elapsed
	g.Key(ui.KeyEvent{Key: "Up"})
	g.step(time.Second / 60)
	if g.elapsed != result {
		t.Fatal("clock advanced after finish")
	}
	g.Key(ui.KeyEvent{Key: "Enter"})
	if g.distance != 0 || g.elapsed != 0 || g.running || g.passed != 0 {
		t.Fatal("restart did not reset the stage")
	}
}

func TestSurfaceResistanceAndMissedGate(t *testing.T) {
	speed := func(d, offset float64) float64 {
		g := New()
		g.distance, g.x, g.speed = d, route(d)+offset, 20
		g.Key(ui.KeyEvent{Key: "Up"})
		g.step(time.Second / 60)
		return g.speed
	}
	if speed(222, 0) >= speed(20, 0) || speed(20, 6) >= speed(20, 0) {
		t.Fatal("expected water and grass to slow the car")
	}
	g := New()
	g.distance, g.x, g.speed = gates[0]-.1, route(gates[0])+6, 15
	g.Key(ui.KeyEvent{Key: "Up"})
	for range 10 {
		g.step(time.Second / 60)
	}
	if g.missed != 1 || g.passed != 1 {
		t.Fatal("missed gate should count once")
	}
}

func TestDriveWithExplicitClock(t *testing.T) {
	g := New()
	s, err := ui.NewSurface(680, 440, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	frame := func(now time.Duration) {
		t.Helper()
		if err := s.Mount(ui.Column("root", g.View())); err != nil {
			t.Fatal(err)
		}
		if s.Focused() == "" && !s.Focus("stage") {
			t.Fatal("stage cannot take focus")
		}
		if err := s.Advance(now); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Render(); err != nil {
			t.Fatal(err)
		}
	}
	frame(0)
	g.Key(ui.KeyEvent{Key: "Up"})
	g.Key(ui.KeyEvent{Key: "Right"})
	frame(time.Second)
	frame(time.Second + 100*time.Millisecond)
	if g.speed <= 0 || g.x <= 0 || !s.NeedsAnimation() {
		t.Fatal("drive did not start")
	}
	g.Key(ui.KeyEvent{Key: "Right", Up: true})
	g.Key(ui.KeyEvent{Key: "Up", Up: true})
	if g.right || g.throttle {
		t.Fatal("stuck key")
	}
	g.Key(ui.KeyEvent{Key: "Space"})
	d := g.distance
	frame(2 * time.Second)
	if g.distance != d || s.NeedsAnimation() {
		t.Fatal("pause did not stop the frame clock")
	}
	if err := s.Pointer(ui.PointerEvent{Kind: "down", X: 100, Y: 100}); err != nil {
		t.Fatal(err)
	}
	frame(3 * time.Second)
	if !g.dragging || g.steer >= 0 {
		t.Fatal("pointer did not steer")
	}
	if err := s.Pointer(ui.PointerEvent{Kind: "cancel"}); err != nil {
		t.Fatal(err)
	}
	if g.dragging || g.steer != 0 {
		t.Fatal("pointer capture not released")
	}
	s.SetActive(false)
	frame(4 * time.Second)
	if g.running {
		t.Fatal("race kept running while inactive")
	}
}

func TestMetalStage(t *testing.T) {
	if os.Getenv("OMNIGO_NATIVE_TEST") != "1" {
		t.Skip("requires Metal")
	}
	g := New()
	if err := g.EnableMetal(); err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	for _, d := range []float64{0, 222, 618, finish} {
		g.distance, g.x, g.heading = d, route(d), slope(d)
		img, err := g.render(960, 540)
		if err != nil || g.gpu == nil {
			t.Fatalf("stage %.0f failed to render with Metal: %v", d, err)
		}
		if img.NRGBAAt(480, 20) == img.NRGBAAt(480, 520) {
			t.Fatal("missing scenery")
		}
	}
	g.Key(ui.KeyEvent{Key: "Enter"})
	if g.gpu == nil || !g.world.detailed {
		t.Fatal("restart dropped renderer")
	}
}
