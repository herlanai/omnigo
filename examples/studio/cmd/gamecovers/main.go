// Command gamecovers captures the playable fields used on the Studio game shelf.
// Run from the repository root after changing game art.
package main

import (
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"

	"github.com/herlanai/omnigo/examples/studio/internal/catalog"
	"github.com/herlanai/omnigo/examples/studio/internal/demos"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	xdraw "golang.org/x/image/draw"
)

func capture(id string) error {
	d := demos.New(id)
	defer d.Close()
	width, height := 560, 740
	if id == "game/offroad" || id == "game/wingsuit" {
		width, height = 1024, 490
	}
	if id == "game/weiqi" {
		width, height = 760, 890
	}
	s, err := ui.NewSurface(width, height, ui.NewTheme(true))
	if err != nil {
		return err
	}
	defer s.Close()
	if err = s.Mount(d.View()); err != nil {
		return err
	}
	// Show representative positions, using the same actions as a player.
	actions := map[string][]string{"game/weiqi": {"go/D16", "go/Q4", "go/Q16", "go/D4", "go/F3", "go/C6", "go/C14", "go/R14", "go/O17", "go/P14", "go/K4", "go/K16"}, "game/tidal-dock": {"drop", "right", "drop", "left", "drop"}, "game/line": {"cell/0"}, "game/pairs": {"cell/1", "cell/2"}, "game/defense": {"build"}, "game/market": {"buy", "buy"}, "game/letters": {"cell/4"}}
	for _, action := range actions[id] {
		if !s.Focus(action) {
			return fmt.Errorf("missing action %s", action)
		}
		if err = s.Key(ui.KeyEvent{Key: "Enter"}); err != nil {
			return err
		}
		if err = s.Mount(d.View()); err != nil {
			return err
		}
	}
	frame, err := s.Render()
	if err != nil {
		return err
	}
	for _, field := range []string{"stage", "board", "arena", "maze", "game"} {
		r, ok := s.Bounds(field)
		if !ok {
			continue
		}
		src := image.Rect(int(r.X), int(r.Y), int(r.X+r.W), int(r.Y+r.H)).Intersect(frame.Bounds())
		if src.Empty() {
			return fmt.Errorf("empty field %s", field)
		}
		out := image.NewRGBA(image.Rect(0, 0, 480, 210))
		if id == "game/weiqi" {
			// A close-up keeps both stones and intersections round on the wide shelf.
			src.Max.Y = src.Min.Y + src.Dx()*210/480
		}
		xdraw.CatmullRom.Scale(out, out.Bounds(), frame, src, xdraw.Src, nil)
		dst := filepath.Join("examples/studio/ui/src/game-covers", strings.ReplaceAll(id, "/", "-")+".jpg")
		f, err := os.Create(dst)
		if err != nil {
			return err
		}
		if err = jpeg.Encode(f, out, &jpeg.Options{Quality: 89}); err != nil {
			f.Close()
			return err
		}
		return f.Close()
	}
	return fmt.Errorf("missing playable field")
}

func main() {
	if err := os.MkdirAll("examples/studio/ui/src/game-covers", 0755); err != nil {
		panic(err)
	}
	if len(os.Args) > 1 {
		if len(os.Args) != 2 || !catalog.HasDemo(os.Args[1]) {
			panic("usage: gamecovers [game demo ID]")
		}
		if err := capture(os.Args[1]); err != nil {
			panic(err)
		}
		return
	}
	for _, entry := range catalog.Entries() {
		if entry.Group == "games" {
			if err := capture(entry.ID); err != nil {
				panic(fmt.Errorf("%s: %w", entry.ID, err))
			}
		}
	}
}
