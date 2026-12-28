package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	c "github.com/herlanai/omnigo/omniui/ceraui"
)

func frame(theme c.Theme, w, h int, scale float64, root *ui.Element) (image.Image, error) {
	s, err := ui.NewSurface(w, h, theme.Base())
	if err != nil {
		return nil, err
	}
	defer s.Close()
	if err = s.Mount(root); err != nil {
		return nil, err
	}
	return s.RenderScaled(scale, nil)
}
func saveFrame(file string, im image.Image) error {
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	if err = png.Encode(f, im); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
func exampleCard(name, title string, body *ui.Element) *ui.Element {
	return ui.Column("gallery/card",
		ui.Row("gallery/heading", ui.Label("gallery/title", title).FontSize(17).FontWeight(600), ui.Text("gallery/name", name).Muted(true)).Gap(12).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter}),
		ui.Row("gallery/content", body).Grow(1).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, Justify: ui.BoxCenter, FlexBasisZero: true}),
	).Padding(36)
}
func renderCatalog(dir string, scale float64) error {
	for _, mode := range []string{"light", "dark"} {
		path := filepath.Join(dir, mode)
		if err := os.MkdirAll(path, 0755); err != nil {
			return err
		}
		g := newGallery()
		g.theme.Dark = mode == "dark"
		t := g.theme
		render := func(name string, w, h int, body *ui.Element) error {
			im, err := frame(t, w, h, scale, body)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			return saveFrame(filepath.Join(path, name+".png"), im)
		}
		if err := render("studio", 960, 720, studio(t)); err != nil {
			return err
		}
		modal, err := renderCalendar(t, scale)
		if err != nil {
			return err
		}
		if err = saveFrame(filepath.Join(path, "calendar-settings.png"), modal); err != nil {
			return err
		}
		if err := render("gallery", 1120, 800, g.view()); err != nil {
			return err
		}
		for _, item := range catalog {
			build := g.demos[item.name]
			if build == nil {
				return fmt.Errorf("missing example for %s", item.name)
			}
			if err := render(item.name, 720, 640, exampleCard(item.name, item.label, build(t))); err != nil {
				return err
			}
		}
		fmt.Printf("%s: %d components, gallery, calendar settings and studio\n", path, len(catalog))
	}
	return nil
}

// renderCalendar opens the settings panel through the same two controls as
// the reference and lets the opening transition settle on an explicit clock.
func renderCalendar(theme c.Theme, scale float64) (image.Image, error) {
	s, err := ui.NewSurface(760, 740, theme.Base())
	if err != nil {
		return nil, err
	}
	defer s.Close()
	state := &c.CalendarState{Value: ui.Date{Year: 2026, Month: 12, Day: 25}}
	opts := c.CalendarOptions{Today: ui.Date{Year: 2026, Month: 12, Day: 28}, Chinese: true, Width: 562}
	build := func() error {
		cal := theme.Calendar("calendar", state, opts)
		return s.Mount(ui.Column("scene", cal).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, Justify: ui.BoxCenter}))
	}
	if err = build(); err != nil {
		return nil, err
	}
	for _, id := range []string{"calendar/settings", "calendar/dialog/date/trigger"} {
		r, ok := s.Bounds(id)
		if !ok {
			return nil, fmt.Errorf("missing %s", id)
		}
		for _, kind := range []string{"down", "up"} {
			if err = s.Pointer(ui.PointerEvent{Kind: kind, X: r.X + r.W/2, Y: r.Y + r.H/2}); err != nil {
				return nil, err
			}
		}
		if err = build(); err != nil {
			return nil, err
		}
	}
	if err = s.Advance(time.Second); err != nil {
		return nil, err
	}
	return s.RenderScaled(scale, nil)
}
