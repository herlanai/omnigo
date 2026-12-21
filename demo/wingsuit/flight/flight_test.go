package flight

import (
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	xdraw "golang.org/x/image/draw"
)

func TestCourse(t *testing.T) {

	g := New()
	defer g.Close()
	if os.Getenv("SKYPASS_METAL") == "1" {
		if err := g.EnableMetal(); err != nil {
			t.Fatal(err)
		}
	}
	capture := func(name string) {
		t.Helper()
		s, err := ui.NewSurface(1120, 700, ui.NewTheme(true))
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if err = s.Mount(g.View()); err != nil {
			t.Fatal(err)
		}
		if !s.Focus("stage") {
			t.Fatal("canvas focus")
		}
		scale := 1.
		if g.gpu != nil {
			scale = 2
		}
		img, err := s.RenderScaled(scale, nil)
		if err != nil {
			t.Fatal(err)
		}
		if dir := os.Getenv("SKYPASS_SHOTS"); dir != "" {
			if scale == 2 {
				small := image.NewRGBA(image.Rect(0, 0, 1120, 700))
				xdraw.CatmullRom.Scale(small, small.Bounds(), img, img.Bounds(), xdraw.Src, nil)
				img = small
			}
			file, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			if err = png.Encode(file, img); err != nil {
				t.Fatal(err)
			}
		}
	}
	capture("start")
	g.audio.muted = true
	g.Key(ui.KeyEvent{Key: "Space"})
	for i := range 4200 {
		g.tick(time.Second / 60)
		switch i {
		case 125, 355, 790, 1350, 2840:
			capture(fmt.Sprint(i))
		}
	}
	capture("finish")
	if g.phase != landed || g.d != length || g.best == 0 || g.hits != 4 {
		t.Fatalf("%+v", g.pilot)
	}
}

func TestManualRun(t *testing.T) {
	g := &Game{}
	g.audio.muted = true
	g.reset()
	g.Key(ui.KeyEvent{Key: "Space"})
	// Drive the entire course through the same arrow press/release events
	// used by the desktop window. Compensate for the bank and velocity lag.
	for range 4200 {
		if g.next < len(course) {
			target := course[g.next]
			x := target.x - g.x - .17*g.dx - 5.45*g.bank
			y := target.y - g.y - .17*g.dy + 3.91*g.diveAngle
			g.Key(ui.KeyEvent{Key: "Left", Up: x >= -1})
			g.Key(ui.KeyEvent{Key: "Right", Up: x <= 1})
			g.Key(ui.KeyEvent{Key: "Up", Up: y >= -1})
			g.Key(ui.KeyEvent{Key: "Down", Up: y <= 1})
		}
		g.tick(time.Second / 60)
	}
	if g.hits != 8 || g.phase != landed || g.points != 2400 {
		t.Fatalf("manual flight: %+v", g.pilot)
	}
	g.Key(ui.KeyEvent{Key: "Space"})
	if g.phase != flying || g.best != 2400 || g.d != 0 || g.hits != 0 {
		t.Fatal("replay")
	}
}

func TestCollisionAndInput(t *testing.T) {
	g := &Game{}
	g.audio.muted = true
	g.reset()
	g.Key(ui.KeyEvent{Key: "Space"})
	g.Key(ui.KeyEvent{Key: "Space", Repeat: true})
	for range 280 {
		g.tick(time.Second / 60)
	}
	g.Key(ui.KeyEvent{Key: "Left"})
	for range 120 {
		g.tick(time.Second / 60)
	}
	if g.phase != crashed || g.reason != "撞上山门" {
		t.Fatalf("collision: %+v", g.pilot)
	}
	g.Key(ui.KeyEvent{Key: "r"})
	if g.phase != ready || g.d != 0 || g.left {
		t.Fatal("reset after impact")
	}
	g.pointer(ui.PointerEvent{Kind: "down", X: 300, Y: 200}, ui.Rect{})
	g.pointer(ui.PointerEvent{Kind: "move", X: 430, Y: 270}, ui.Rect{})
	if g.phase != flying || g.steer != 1 || g.pitch != 1 {
		t.Fatal("drag")
	}
	g.pointer(ui.PointerEvent{Kind: "cancel"}, ui.Rect{})
	if g.drag || g.pitch != 0 || g.steer != 0 {
		t.Fatal("pointer cancel")
	}
	g.Key(ui.KeyEvent{Key: "Up"})
	g.Key(ui.KeyEvent{Key: "Right"})
	for range 60 {
		g.tick(time.Second / 60)
	}
	if g.x <= 0 || g.y >= 0 || g.forward < 54 {
		t.Fatal("steering while diving")
	}
	d := g.d
	g.Key(ui.KeyEvent{Key: "Escape"})
	g.tick(time.Second / 60)
	if g.phase != paused || g.d != d || g.dive || g.right {
		t.Fatal("pause")
	}
}

func TestSurface(t *testing.T) {
	g := New()
	defer g.Close()
	if os.Getenv("SKYPASS_METAL") == "1" {
		if err := g.EnableMetal(); err != nil {
			t.Fatal(err)
		}
	}
	s, err := ui.NewSurface(760, 480, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Mount(g.View()); err != nil {
		t.Fatal(err)
	}
	s.Focus("stage")
	for _, key := range []string{"v", "m", "h", " "} {
		if err = s.TextInput(key); err != nil {
			t.Fatal(err)
		}
	}
	if !g.first || !g.audio.muted || g.assist || g.phase != ready {
		t.Fatal("shortcuts")
	}
	if err = s.Key(ui.KeyEvent{Key: "Space"}); err != nil {
		t.Fatal(err)
	}
	if err = s.Mount(g.View()); err != nil {
		t.Fatal(err)
	}
	if !s.NeedsAnimation() {
		t.Fatal("no frame request")
	}
	for _, dt := range []time.Duration{0, 100 * time.Millisecond} {
		if err = s.Advance(dt); err != nil {
			t.Fatal(err)
		}
		if _, err = s.Render(); err != nil {
			t.Fatal(err)
		}
	}
	if g.d < 4 || g.d > 6 {
		t.Fatalf("clock: %f", g.d)
	}
	s.SetActive(false)
	if _, err = s.Render(); err != nil {
		t.Fatal(err)
	}
	if g.phase != paused {
		t.Fatal("unfocused window continued flight")
	}
}

func TestAssetsAndAperture(t *testing.T) {
	if _, err := readModels(assets[:len(assets)/2]); err == nil {
		t.Fatal("truncated mesh accepted")
	}
	lib := models()
	for _, m := range []model{lib.pilot, lib.bridge, lib.spire} {
		if len(m.points) == 0 || len(m.faces) == 0 {
			t.Fatal("empty model")
		}
	}
	for _, pt := range lib.bridge.points {
		if math.Abs(pt.p.Z) > 30 || math.Hypot(pt.p.X/46, pt.p.Y/78) > 1.3 {
			continue
		}
		x, y := pt.p.X, pt.p.Y
		if opening(x, y) || !opening(.93*x, .93*y) {
			t.Fatalf("tunnel disagrees with collision: %v", pt.p)
		}
	}
}

func BenchmarkFlight(b *testing.B) {
	if os.Getenv("SKYPASS_METAL") != "1" {
		b.Skip("requires Metal")
	}
	g := New()
	defer g.Close()
	if err := g.EnableMetal(); err != nil {
		b.Fatal(err)
	}
	g.phase = flying
	if _, err := g.render(2240, 1400); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := range b.N {
		g.d = float64(i * 21 % 2100)
		if _, err := g.render(2240, 1400); err != nil {
			b.Fatal(err)
		}
	}
}
