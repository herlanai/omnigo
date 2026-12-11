package demos

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"testing"
	"time"
)

func TestCatchAndMiss(t *testing.T) {
	g := newCatchGame()
	g.move(-1)
	g.move(-1)
	if g.player.Local.X != 0 {
		t.Fatal("left boundary")
	}
	for range 130 {
		g.tick(time.Second / 60)
	}
	if g.caught != 1 || g.missed != 0 {
		t.Fatal(g.caught, g.missed)
	}
	for range 160 {
		g.tick(time.Second / 60)
	}
	if g.caught != 1 || g.missed != 1 {
		t.Fatal(g.caught, g.missed)
	}
}

func TestGameWindowInputAndClock(t *testing.T) {
	for _, id := range []string{"plugin/game", "plugin/scene3d"} {
		t.Run(id, func(t *testing.T) {
			d := New(id)
			defer d.Close()
			s, err := ui.NewSurface(720, 540, ui.NewTheme(false))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			mount := func() {
				t.Helper()
				if err := s.Mount(d.View()); err != nil {
					t.Fatal(err)
				}
			}
			key := func(target, value string) {
				t.Helper()
				if !s.Focus(target) {
					t.Fatal("cannot focus", target)
				}
				if err := s.Key(ui.KeyEvent{Key: value}); err != nil {
					t.Fatal(err)
				}
				mount()
			}
			render := func() {
				t.Helper()
				if _, err := s.Render(); err != nil {
					t.Fatal(err)
				}
			}
			mount()
			key("game", "Left")
			if err := s.TextInput("D"); err != nil || d.plugins.arcade.player.Local.X != 1 {
				t.Fatal("text key D", err)
			}
			if err := s.TextInput("a"); err != nil || d.plugins.arcade.player.Local.X != 0 {
				t.Fatal("text key A", err)
			}
			key("pause", "Enter")
			render()
			s.Advance(50 * time.Millisecond)
			render()
			g := d.plugins.arcade
			if !s.NeedsAnimation() || g.player.Local.X != 0 || g.gem.Local.Y <= 0 {
				t.Fatal("input or clock unavailable")
			}
			key("pause", "Enter")
			y := g.gem.Local.Y
			s.Advance(time.Second)
			render()
			if s.NeedsAnimation() || g.gem.Local.Y != y {
				t.Fatal("pause failed")
			}
			key("game/reset", "Enter")
			if g.player.Local.X != 1 || g.gem.Local.Y != 0 {
				t.Fatal("reset failed")
			}
		})
	}
}

func TestExpandCatchAndCooldown(t *testing.T) {
	g := newCatchGame()
	g.command("space")
	if g.cooldown != 0 {
		t.Fatal("activated while stopped")
	}
	g.running = true
	g.command("button/expand")
	g.gem.Local.Y = g.player.Local.Y
	g.tick(time.Second / 60)
	if g.caught != 1 {
		t.Fatal("expanded paddle missed adjacent lane")
	}
	g.tick(time.Second)
	g.command("space")
	if g.paddle().Size.X > 1 {
		t.Fatal("cooldown bypassed")
	}
	g.tick(2 * time.Second)
	g.command("space")
	if g.paddle().Size.X < 2 {
		t.Fatal("failed to recharge")
	}
}

func TestCrystalInspector(t *testing.T) {
	g := newCatchGame()
	s, err := ui.NewSurface(720, 540, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, id := range []string{"model/open", "model/in", "model/reset", "model/back", "pause"} {
		if err = s.Mount(g.view(true)); err != nil {
			t.Fatal(err)
		}
		if _, err = s.Render(); err != nil {
			t.Fatal(err)
		}
		if !s.Focus(id) {
			t.Fatal(id, g.previewErr)
		}
		if err = s.Key(ui.KeyEvent{Key: "Enter"}); err != nil {
			t.Fatal(err)
		}
	}
	if g.inspecting || !g.running {
		t.Fatal("failed to return to play")
	}
}
