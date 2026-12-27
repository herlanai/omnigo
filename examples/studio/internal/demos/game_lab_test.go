package demos

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLab(t *testing.T) {
	g := newCatchGame()
	surf, err := ui.NewSurface(600, 460, ui.NewTheme(true))
	if err != nil {
		t.Fatal(err)
	}
	defer surf.Close()
	mount := func() {
		if err := surf.Mount(g.view(true)); err != nil {
			t.Fatal(err)
		}
		if _, err := surf.Render(); err != nil {
			t.Fatal(err)
		}
	}
	act := func(id string) {
		t.Helper()
		if !surf.Focus(id) {
			t.Fatal(id)
		}
		if err := surf.Key(ui.KeyEvent{Key: "Enter"}); err != nil {
			t.Fatal(err)
		}
		mount()
	}
	shot := func(name string) {
		if dir := os.Getenv("OMNIGO_LAB_SHOTS"); dir != "" {
			img, err := surf.Render()
			if err != nil {
				t.Fatal(err)
			}
			f, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, img); err != nil {
				t.Fatal(err)
			}
		}
	}
	mount()
	act("lab/open")
	l := g.lab
	if l == nil {
		t.Fatal(g.previewErr)
	}
	shot("scene")
	act("lab/editor/right")
	act("lab/Tiles")
	shot("tiles")
	act("lab/Data")
	act("lab/export")
	if l.json.String() == "" {
		t.Fatal(l.message)
	}
	l.tiles.Map.Set(0, 0, 2)
	act("lab/import")
	if l.tiles.Map.At(0, 0) != 0 {
		t.Fatal(l.message)
	}
	act("lab/Gear")
	act("lab/bag/0")
	act("lab/equip/0")
	act("lab/Play")
	if err := surf.Advance(50 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	mount()
	act("lab/skills/0")
	if err := surf.Advance(100 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	mount()
	shot("play")
	act("lab/ssaa")
	if !l.supersample || l.profiler.Report(time.Second).Frames != 1 {
		t.Fatal("enabling SSAA should start a fresh profile")
	}
	if err := surf.Advance(280 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	mount()
	shot("play-ssaa")
	if l.message != "" || l.physics.Bodies[1].Position.Y <= .4 || l.profiler.Report(time.Second).Frames == 0 {
		t.Fatal(l.message, l.physics.Bodies)
	}
	act("lab/back")
	if g.showLab {
		t.Fatal("back")
	}
}

func TestLabRoute(t *testing.T) {
	l, err := newLab(crystals)
	if err != nil {
		t.Fatal(err)
	}
	goal := l.physics.Bodies[1].Position
	goal.X, goal.Y, goal.Z = 3, 0, -1
	l.navigate(goal)
	if len(l.route) < 2 {
		t.Fatal(l.message)
	}
	for i := range 300 {
		if err := l.tick(time.Second / 60); err != nil {
			t.Fatal(err)
		}
		if i == 5 && l.machine.State() != "Move" {
			t.Fatal(l.machine.State())
		}
	}
	p := l.physics.Bodies[1].Position
	p.Y = 0
	if d := goal.Sub(p); d.Dot(d) > .0025 || l.machine.State() != "Idle" {
		t.Fatal(p, l.machine.State(), l.route)
	}
}
