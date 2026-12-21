package demos

import (
	"github.com/herlanai/omnigo/examples/studio/games"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniwindow/host"
	"os"
	"testing"
	"time"
)

func TestGameControls(t *testing.T) {
	for _, c := range games.Controls {
		t.Run(c.ID, func(t *testing.T) {
			w, err := Window(c.ID, false, host.WindowServices{})
			if err != nil {
				t.Fatal(err)
			}
			defer w.Close()
			s, err := ui.NewSurface(w.Width, w.Height, ui.NewTheme(false))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			render := func() {
				t.Helper()
				if err := s.Mount(w.View()); err != nil {
					t.Fatal(err)
				}
				if _, err := s.Render(); err != nil {
					t.Fatal(err)
				}
				if _, ok := s.Bounds("control/error"); ok {
					t.Fatal("demo error")
				}
			}
			press := func(id string) {
				t.Helper()
				if !s.Focus(id) {
					t.Fatal("not focusable", id)
				}
				if err := s.Key(ui.KeyEvent{Key: "Enter"}); err != nil {
					t.Fatal(err)
				}
				render()
			}
			render()
			switch c.ID {
			case "game-control/physics":
				press("scene/edit/right")
				press("scene/edit/undo")
				press("scene/edit/redo")
				press("scene/data-button")
				press("scene/import")
				press("scene/play")
				press("scene/stop")
			case "game-control/navigation":
				status := func(want string) {
					t.Helper()
					for _, node := range s.Accessibility() {
						if node.ID == "nav/status" && node.Value == want {
							return
						}
					}
					t.Fatalf("missing navigation status %q", want)
				}
				status("最短路线还剩 16 步    ·    视线受阻")
				press("nav/dash")
				status("最短路线还剩 11 步    ·    视线受阻")
				press("nav/gate")
				status("最短路线还剩 7 步    ·    视线畅通")
				press("nav/next")
				if s.Focus("nav/gate") {
					t.Fatal("gate can close on player")
				}
				press("nav/dash")
				status("已进入终点区域")
				press("nav/reset")
				for range 16 {
					press("nav/next")
				}
				status("已进入终点区域")
			case "game-control/model":
				press("model/in")
				press("model/reset")
			case "game-control/stick":
				b, ok := s.Bounds("stick")
				if !ok {
					t.Fatal("stick")
				}
				for _, kind := range []string{"down", "move", "up"} {
					if err := s.Pointer(ui.PointerEvent{Kind: kind, X: b.X + b.W*.9, Y: b.Y + b.H*.5}); err != nil {
						t.Fatal(err)
					}
					render()
				}
			case "game-control/sprite":
				if err := s.Advance(240 * time.Millisecond); err != nil {
					t.Fatal(err)
				}
				press("toggle")
				press("step")
				if s.NeedsAnimation() {
					t.Fatal("paused sprite still animating")
				}
				press("toggle")
				if !s.NeedsAnimation() {
					t.Fatal("sprite stopped")
				}
			case "game-control/hud":
				press("skills/0")
				if s.Focus("skills/0") {
					t.Fatal("cooldown")
				}
				press("advance")
				press("advance")
				press("skills/0")
			case "game-control/gear":
				press("lab/bag/0")
				press("lab/equip/0")
			case "game-control/scene":
				press("lab/editor/left")
			case "game-control/tiles":
				press("lab/map/erase")
			case "game-control/data":
				press("lab/export")
				press("lab/import")
			case "game-control/play":
				press("lab/skills/0")
			case "game-control/metal":
				if _, ok := s.Bounds("gpu/start"); !ok {
					t.Fatal("missing start button")
				}
				if os.Getenv("OMNIGO_NATIVE_TEST") == "1" {
					press("gpu/start")
					press("gpu/stop")
					press("gpu/start")
				}
			default:
				t.Fatal("untested launcher")
			}
		})
	}
}
