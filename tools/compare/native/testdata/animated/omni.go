package main

import (
	"context"
	"errors"
	"io"
	"log"
	"os"

	"github.com/herlanai/omnigo"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/state"
)

func start(r *run) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _, _ = io.Copy(io.Discard, os.Stdin); cancel() }()
	app, err := omnigo.New(omnigo.Options{GoWindow: func(omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
		var view func() *ui.Element
		var update func(*ui.Surface, int) error
		switch r.scene {
		case "Grid", "GridSingle":
			grid, change := makeGrid(r.scene == "GridSingle")
			view = func() *ui.Element { return grid }
			update = func(s *ui.Surface, n int) error {
				change(n)
				return s.FlushBindings()
			}
		case "List", "ListJump":
			st := new(ui.VirtualListState)
			view = func() *ui.Element { return makeList(st) }
			update = func(s *ui.Surface, n int) error {
				return s.ScrollVirtualList("list", float64(scrollPosition(n, r.scene == "ListJump")))
			}
		case "Wrap":
			w := state.New(nil, float64(frameW))
			doc := makeDocument().BindWidth(w)
			view = func() *ui.Element { return doc }
			update = func(s *ui.Surface, n int) error {
				w.Set(float64(width(n)))
				return s.FlushBindings()
			}
		default:
			return omnigo.ContentWindowOptions{}, errors.New("unexpected scene")
		}
		return omnigo.ContentWindowOptions{Title: "Frame · " + r.scene, Width: frameW, Height: frameH,
			View: func() *ui.Element { return view().AnimateWhile(func() bool { return !r.done }) },
			AnimationFrame: func(s *ui.Surface) error {
				if n, ok := r.next(); ok {
					return update(s, n)
				}
				return nil
			},
		}, nil
	}})
	check(err)
	if err := app.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}
