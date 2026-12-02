// Command glass-gallery opens the native Go control gallery or exports its frames.
package main

import (
	"flag"
	"fmt"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"github.com/herlanai/omnigo"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/baseui/glass"
)

const width, height = 800, 540

type gallery struct {
	name                         *ui.TextBuffer
	duration                     string
	preset                       ui.SelectState
	intensity                    float64
	enabled, sound, dialog, dark bool
	scroll                       ui.ScrollState
}

func newGallery(dark bool) *gallery {
	return &gallery{
		name: ui.NewTextBuffer("Evening focus"), duration: "25",
		preset: ui.SelectState{Value: "ocean"}, intensity: 65,
		enabled: true, sound: true, dark: dark,
	}
}

func (g *gallery) theme() ui.Theme {
	t := ui.ThemePreset(g.dark, ui.StyleMaia, ui.AccentBlue, false)
	if g.dark {
		t.Background = color.NRGBA{R: 16, G: 23, B: 47, A: 255}
	} else {
		t.Background = color.NRGBA{R: 222, G: 234, B: 252, A: 255}
	}
	return t
}

func (g *gallery) view() *ui.Element {
	settings := glass.Panel("settings",
		ui.Heading("settings/title", "Session settings", 2),
		ui.Field("name-field", "Session name", glass.Input("name", "Session name", g.name), "", ""),
		ui.Field("duration-field", "Duration", glass.SegmentedControl("duration", "Duration", g.duration, []ui.Option{
			{ID: "15", Label: "15 min"}, {ID: "25", Label: "25 min"}, {ID: "45", Label: "45 min"},
		}, func(v string) { g.duration = v }), "", ""),
		ui.Field("preset-field", "Soundscape", glass.Select("preset", "Soundscape", &g.preset, []ui.Option{
			{ID: "ocean", Label: "Ocean"}, {ID: "rain", Label: "Rain"}, {ID: "forest", Label: "Forest"},
		}).Disabled(!g.sound), "", ""),
		glass.Checkbox("sound", "Play soundscape", g.sound, func(v bool) { g.sound = v }),
	).Grow(1)
	preview := glass.Panel("preview",
		ui.Heading("preview/title", "Focus preview", 2),
		ui.Text("preview/duration", g.duration+":00").FontSize(52).FontWeight(600),
		glass.Switch("focus", "Focus mode", g.enabled, func(v bool) { g.enabled = v }),
		ui.Field("intensity-field", fmt.Sprintf("Intensity · %.0f%%", g.intensity),
			glass.Slider("intensity", "Intensity", g.intensity, 0, 100, 1, func(v float64) { g.intensity = v }).Disabled(!g.enabled), "", ""),
		glass.Progress("level", "Intensity preview", g.intensity/100).Height(7),
		glass.Button("start", "Start session", func() { g.dialog = true }).Variant(ui.Primary).Disabled(!g.enabled),
	).Grow(1)
	return ui.Column("root",
		ui.ScrollArea("workspace", &g.scroll,
			ui.Row("toolbar", ui.Heading("title", "Focus room", 1).FontSize(30).Grow(1),
				glass.Button("theme", "Switch appearance", func() { g.dark = !g.dark })),
			ui.Row("panels", settings, preview).Gap(20),
		).Padding(26).Gap(20).Grow(1),
		glass.Dialog("session", "Focus session", g.dialog, func() { g.dialog = false },
			ui.Text("session/summary", fmt.Sprintf("%s · %s minutes", g.name.String(), g.duration)).Wrap(true),
			glass.Button("session/done", "Done", func() { g.dialog = false }).Variant(ui.Primary),
		),
	).PaintSurface(g.backdrop)
}

func (g *gallery) backdrop(p *ui.Painter, r ui.Rect) {
	start, end := color.NRGBA{R: 238, G: 242, B: 255, A: 255}, color.NRGBA{R: 154, G: 208, B: 250, A: 255}
	glow := color.NRGBA{R: 243, G: 179, B: 238, A: 146}
	if g.dark {
		start, end = color.NRGBA{R: 30, G: 25, B: 65, A: 255}, color.NRGBA{R: 15, G: 56, B: 93, A: 255}
		glow = color.NRGBA{R: 128, G: 64, B: 173, A: 120}
	}
	p.ShadeRounded(r, 0, func(u, v, _ float64) color.NRGBA {
		weight := .65*u + .35*v
		lerp := func(a, b uint8) uint8 { return uint8(float64(a)*(1-weight) + float64(b)*weight) }
		return color.NRGBA{R: lerp(start.R, end.R), G: lerp(start.G, end.G), B: lerp(start.B, end.B), A: 255}
	})
	p.Shadow(ui.Rect{X: r.X + r.W*.08, Y: r.Y + r.H*.20, W: r.W * .7, H: r.H * .53}, 144, 32, 0, glow)
}

func main() {
	out := flag.String("png", "", "write light and dark PNGs to this directory")
	flag.Parse()
	if *out != "" {
		if err := exportFrames(*out); err != nil {
			log.Fatal(err)
		}
		return
	}
	err := omnigo.Run(omnigo.Options{GoWindow: func(env omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
		g := newGallery(env.Dark)
		var applied ui.Theme
		return omnigo.ContentWindowOptions{
			Title: "Glass Gallery", Width: width, Height: height, MinWidth: 650, MinHeight: 420, View: g.view,
			BeforeRender: func(s *ui.Surface) error {
				next := g.theme()
				if applied == next {
					return nil
				}
				if err := s.SetTheme(next); err != nil {
					return err
				}
				applied = next
				return nil
			},
		}, nil
	}})
	if err != nil {
		log.Fatal(err)
	}
}

func exportFrames(out string) error {
	if err := os.MkdirAll(out, 0755); err != nil {
		return err
	}
	for _, frame := range []struct {
		name string
		dark bool
	}{{"light", false}, {"dark", true}} {
		if err := exportFrame(filepath.Join(out, frame.name+".png"), newGallery(frame.dark)); err != nil {
			return err
		}
	}
	return nil
}

func exportFrame(path string, g *gallery) error {
	s, err := ui.NewSurface(width, height, g.theme())
	if err != nil {
		return err
	}
	defer s.Close()
	if err := s.Mount(g.view()); err != nil {
		return err
	}
	img, err := s.RenderScaled(2, nil)
	if err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	err = png.Encode(f, img)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}
