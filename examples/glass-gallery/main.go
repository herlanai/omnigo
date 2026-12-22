// Command glass-gallery opens the native Go control gallery or exports its frames.
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/herlanai/omnigo"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/baseui/glass"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

const width, height = 914, 568

//go:embed assets/app-icon.png
var appIcon []byte

type gallery struct {
	page, chosen                 string
	reel                         glass.DateReelState
	save                         glass.ActionState
	slide                        glass.SlideState
	layers                       glass.SearchState
	toast                        glass.ToasterState
	wave                         glass.SweepState
	menu, menuSounds             ui.MenuState
	options                      map[string]bool
	help, turnPage               bool
	saved                        []ui.Option
	stamp, saveAt                time.Duration
	finish                       func(error)
	name                         *ui.TextBuffer
	duration                     string
	preset                       ui.SelectState
	intensity                    float64
	enabled, sound, dialog, dark bool
	scroll                       ui.ScrollState
	wallpaper                    *image.NRGBA
	wallpaperDark                bool
}

func newGallery(dark bool) *gallery {
	return &gallery{
		page: "studio", chosen: "Deep work", reel: glass.DateReelState{Value: time.Date(2026, 12, 22, 19, 30, 0, 0, time.Local)}, name: ui.NewTextBuffer("Evening focus"), duration: "25",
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

func centerRow(id string, children ...*ui.Element) *ui.Element {
	return ui.Row(id, children...).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter}).Gap(10)
}
func symbol(id, name string) *ui.Element {
	return ui.Icon(id, "", lucide.Must(name), ui.IconOptions{Size: 20})
}
func heading(id, icon, label string, tail *ui.Element) *ui.Element {
	row := []*ui.Element{symbol(id+"/icon", icon), ui.Heading(id+"/title", label, 2).FontSize(21).Grow(1)}
	if tail != nil {
		row = append(row, tail)
	}
	return centerRow(id, row...)
}

func (g *gallery) notify(title, detail string) {
	g.toast.Add(ui.ToastOptions{Title: title, Description: detail, Duration: 7 * time.Second})
}
func (g *gallery) change(name string) {
	g.name.Set(name)
	g.save.Reset()
	g.slide.Reset()
	g.chosen = name
}

func (g *gallery) view() *ui.Element {
	icon := "moon"
	if g.dark {
		icon = "sun"
	}
	bar := centerRow("toolbar", symbol("mark", "layers"), ui.Heading("title", "Glass Gallery", 1).FontSize(25).Grow(1),
		glass.Tabs("pages", "Workspace", g.page, []ui.Option{{ID: "studio", Label: "Session"}, {ID: "library", Label: "Library"}}, func(page string) {
			if g.page != page {
				g.page = page
				g.scroll.Y = 0
				g.turnPage = true
			}
		}),
		glass.IconButton("theme", "Switch appearance", lucide.Must(icon), func() { g.dark = !g.dark }).Variant(ui.Outline).CornerRadius(20),
		glass.DropdownMenu("menu", glass.IconButton("more", "More actions", lucide.Must("ellipsis"), nil).Variant(ui.Outline).CornerRadius(20), &g.menu, []ui.MenuItem{
			{ID: "review", Label: "Review session", Action: func() { g.dialog = true }},
			{ID: "sound", Label: "Play soundscape", Checked: &g.sound},
			{ID: "reset", Label: "Reset session", Action: func() {
				g.change("Evening focus")
				g.duration = "25"
				g.intensity = 65
				g.enabled = true
				g.sound = true
			}},
		}))
	var pages *ui.Element
	if g.page == "studio" {
		pages = g.session()
	} else {
		pages = g.library()
	}
	workspace := ui.ScrollArea("workspace", &g.scroll, pages).Grow(1).OverlayScrollbars(true).AutoHideScrollbars(true)
	content := ui.Column("content", bar, workspace).Padding(26).Gap(22).Grow(1).PaintSurface(g.backdrop)
	return ui.Column("root", glass.SweepPage("turn", &g.wave, content).Grow(1),
		glass.Toaster("messages", &g.toast),
		glass.Dialog("session", "Session details", g.dialog, func() { g.dialog = false },
			ui.Text("session/name", g.name.String()).Wrap(true).FontSize(21),
			ui.Text("session/summary", fmt.Sprintf("%s   ·   %s min", g.reel.Value.Format("02 Jan 2006, 15:04"), g.duration)).Wrap(true),
			glass.Button("session/done", "Done", func() { g.dialog = false }).Variant(ui.Primary)),
	).ObserveFrame(func(now time.Duration, active, reduced bool) {
		g.stamp = now
		if g.finish != nil && (reduced || now >= g.saveAt) {
			finish := g.finish
			g.finish = nil
			finish(nil)
		}
	}).AnimateWhile(func() bool { return g.finish != nil })
}

func (g *gallery) session() *ui.Element {
	enabled := g.enabled && strings.TrimSpace(g.name.String()) != ""
	invalid := func(v string) string {
		if strings.TrimSpace(v) == "" {
			return "Enter a session name"
		}
		return ""
	}
	schedule := glass.Card("schedule",
		heading("schedule/head", "calendar-days", "Schedule", glass.Badge("schedule/status", g.reel.Value.Format("Mon 02 Jan")).Height(26)),
		glass.InputWithOptions("name", "Session name", g.name, glass.InputOptions{Placeholder: "Session name", Validate: invalid, OnChange: func(string) { g.save.Reset(); g.slide.Reset() }}),
		glass.DateReel("date", "Start", &g.reel, glass.DateReelOptions{Mode: glass.DateAndTime, MinYear: 2020, MaxYear: 2100, OnChange: func(time.Time) { g.slide.Reset() }}),
		centerRow("duration/row", ui.Label("duration/label", "Duration").Grow(1),
			glass.Tabs("duration", "Duration", g.duration, []ui.Option{{ID: "15", Label: "15 min"}, {ID: "25", Label: "25 min"}, {ID: "45", Label: "45 min"}}, func(v string) { g.duration = v; g.slide.Reset() })),
		glass.SlideToConfirm("confirm", "Slide to schedule", &g.slide, glass.ActionOptions{SuccessLabel: "Scheduled", Start: func(finish func(error)) {
			g.notify("Session scheduled", g.name.String()+" · "+g.reel.Value.Format("02 Jan, 15:04"))
			finish(nil)
		}}).Disabled(!enabled).Width(0),
	).Grow(1).Padding(24).Gap(22)
	settings := glass.Card("settings",
		heading("settings/head", "audio-lines", "Soundscape", glass.Badge("live", map[bool]string{true: "Active", false: "Paused"}[g.enabled]).Height(26)),
		centerRow("focus/row", glass.Switch("focus", "Focus mode", g.enabled, func(v bool) { g.enabled = v }).Grow(1),
			glass.Checkbox("sound", "Play audio", g.sound, func(v bool) { g.sound = v })),
		glass.Select("preset", "Soundscape", &g.preset, []ui.Option{{ID: "ocean", Label: "Ocean waves"}, {ID: "rain", Label: "Soft rain"}, {ID: "forest", Label: "Forest canopy"}}, func(string) { g.save.Reset() }).Disabled(!g.sound),
		ui.Column("level", centerRow("level/head", symbol("level/icon", "volume-2"), ui.Label("level/title", "Intensity").Grow(1), ui.Label("level/value", fmt.Sprintf("%.0f%%", g.intensity))),
			glass.RangeSlider("intensity", "Intensity", g.intensity, glass.RangeOptions{OnChange: func(v float64) { g.intensity = v; g.save.Reset() }}).Disabled(!g.enabled || !g.sound)).Gap(6),
		glass.ButtonGroup("preset/group", "Listening presets", []ui.ToolbarItem{
			{ID: "quiet", Label: "Quiet", Action: func() { g.intensity = 25; g.save.Reset() }},
			{ID: "balanced", Label: "Balanced", Action: func() { g.intensity = 50; g.save.Reset() }},
			{ID: "full", Label: "Immersive", Action: func() { g.intensity = 85; g.save.Reset() }},
		}, false).Disabled(!g.enabled || !g.sound),
		centerRow("actions", glass.ActionButton("save", "Save preset", &g.save, glass.ActionOptions{PendingLabel: "Saving…", SuccessLabel: "Saved", Start: func(done func(error)) {
			name := g.name.String()
			g.saveAt = g.stamp + 800*time.Millisecond
			g.finish = func(err error) {
				if !g.save.Pending() {
					return
				}
				g.saved = append(g.saved, ui.Option{ID: fmt.Sprint(len(g.saved)), Label: name})
				done(err)
				g.notify("Preset saved", name+" is in your library")
			}
		}}).Disabled(!enabled).Width(0).Height(48).Grow(1), glass.Button("review", "Review", func() { g.dialog = true }).Height(48).Variant(ui.Primary)),
	).Grow(1).Padding(24).Gap(29)
	return ui.Row("panels", schedule, settings).Gap(22).Padding(4)
}

func (g *gallery) library() *ui.Element {
	layers := []glass.SearchLayer{
		{ID: "presets", Label: "Presets", Items: append([]ui.Option{{ID: "deep", Label: "Deep work"}, {ID: "reading", Label: "Reading hour"}, {ID: "morning", Label: "Morning focus"}}, g.saved...)},
		{ID: "audio", Label: "Sounds", Items: []ui.Option{{ID: "rain", Label: "Soft rain"}, {ID: "forest", Label: "Forest canopy"}, {ID: "ocean", Label: "Ocean waves"}}},
	}
	left := glass.Card("finder", heading("finder/head", "library", "Library", nil),
		glass.Search("search", "Search presets and sounds", &g.layers, layers, func(layer string, item ui.Option) {
			if layer == "audio" {
				g.preset.Value = item.ID
				g.sound = true
				g.chosen = item.Label
			} else {
				g.change(item.Label)
			}
			g.notify("Selection updated", item.Label)
		}),
		glass.Lens("chosen", glass.LensOptions{Radius: 16, Blur: 2}, ui.Label("chosen/title", "Current selection"), ui.Text("chosen/name", g.chosen).FontSize(20).FontWeight(600).Wrap(true)).Padding(16),
		glass.Button("edit", "Open session", func() { g.page = "studio"; g.turnPage = true; g.scroll.Y = 0 }).Variant(ui.Primary),
	).Padding(22).Gap(16).Grow(1).MinHeight(375)
	right := glass.Card("tools", heading("tools/head", "sliders-horizontal", "Quick actions", nil),
		glass.ButtonGroup("shortcuts", "Quick actions", []ui.ToolbarItem{
			{ID: "note", Label: "Show notification", Action: func() { g.notify("Focus reminder", g.chosen+" · "+g.duration+" min") }},
			{ID: "details", Label: "Session details", Action: func() { g.dialog = true }},
		}, true),
		glass.Popup("info", "Session summary", g.help, func(v bool) { g.help = v },
			ui.Text("info/name", g.name.String()).Wrap(true).FontWeight(600),
			ui.Text("info/date", g.reel.Value.Format("02 January 2006, 15:04")),
			glass.Button("info/close", "Close", func() { g.help = false })),
		glass.Menu("options", "Sound options", &g.menuSounds, []ui.MenuItem{
			{ID: "enabled", Label: "Play audio", Checked: &g.sound},
			{ID: "voices", Label: "Soundscape", Children: []ui.MenuItem{
				{ID: "rain", Label: "Soft rain", Radio: &g.preset.Value, Action: g.save.Reset},
				{ID: "ocean", Label: "Ocean waves", Radio: &g.preset.Value, Action: g.save.Reset},
				{ID: "forest", Label: "Forest canopy", Radio: &g.preset.Value, Action: g.save.Reset},
			}},
			{ID: "modes", Label: "Intensity", Children: []ui.MenuItem{{ID: "quiet", Label: "Quiet", Action: func() { g.intensity = 20 }}, {ID: "loud", Label: "Immersive", Action: func() { g.intensity = 85 }}}},
		}),
		glass.Accordion("guide", []ui.AccordionItem{
			{ID: "date", Title: "Picking a date", Content: ui.Text("guide/date/body", "Drag a wheel, scroll, or type a number. Use the arrow keys to move between fields.").Wrap(true)},
			{ID: "save", Title: "Saved presets", Content: ui.Text("guide/save/body", "Saved names are available until this window closes. Slide to schedule a preview locally.").Wrap(true)},
		}, g.options, true, func(v map[string]bool) { g.options = v }),
	).Padding(22).Gap(14).Grow(1)
	return ui.Row("library/panes", left, right).Gap(22).Padding(4)
}

func (g *gallery) backdrop(p *ui.Painter, r ui.Rect) {
	// Only the wallpaper is cached. The curves crossing the panel edges
	// make it easy to see the refraction while scrolling or dragging.
	scale := min(1., 1440/max(1, r.W, r.H))
	bounds := image.Rect(0, 0, max(1, int(r.W*scale)), max(1, int(r.H*scale)))
	if g.wallpaper == nil || g.wallpaper.Rect != bounds || g.wallpaperDark != g.dark {
		g.wallpaper = wallpaper(bounds, g.dark)
		g.wallpaperDark = g.dark
	}
	p.Image(r, g.wallpaper, 0)
}

func wallpaper(bounds image.Rectangle, dark bool) *image.NRGBA {
	colors := [4]color.NRGBA{{245, 225, 254, 255}, {255, 155, 131, 255}, {108, 119, 254, 255}, {91, 215, 247, 255}}
	if dark {
		colors = [4]color.NRGBA{{20, 19, 58, 255}, {189, 55, 141, 255}, {46, 39, 157, 255}, {0, 163, 197, 255}}
	}
	img := image.NewNRGBA(bounds)
	for x := 0; x < bounds.Dx(); x++ {
		u := (float64(x) + .5) / float64(bounds.Dx())
		arc := .45 + .27*math.Sin(5.2*u+.8) - .18*u
		swell := .68 + .17*math.Sin(5.6*u-1)
		for y := 0; y < bounds.Dy(); y++ {
			v := (float64(y) + .5) / float64(bounds.Dy())
			d, e := v-arc, v-swell
			a := math.Exp(-5*math.Abs(d)) * (1 - u)
			b := .5 + .5*math.Tanh(10*d)
			c := .5 + .5*math.Tanh(8*e+2*u)
			light := .62*math.Exp(-48*math.Abs(d)) + .28*math.Exp(-70*math.Abs(d+.075)) + .45*math.Exp(-35*math.Abs(e))
			channel := func(first, rose, blue, cyan uint8) uint8 {
				v := float64(first)*(1-a) + float64(rose)*a
				v += (float64(blue) - v) * b
				v += (float64(cyan) - v) * c
				return uint8(v + (255-v)*min(.88, light))
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: channel(colors[0].R, colors[1].R, colors[2].R, colors[3].R),
				G: channel(colors[0].G, colors[1].G, colors[2].G, colors[3].G),
				B: channel(colors[0].B, colors[1].B, colors[2].B, colors[3].B), A: 255,
			})
		}
	}
	return img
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
	err := omnigo.Run(omnigo.Options{Icon: appIcon, GoWindow: func(env omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
		g := newGallery(env.Dark)
		var applied ui.Theme
		return omnigo.ContentWindowOptions{
			Title: "Glass Gallery", Width: width, Height: height, MinWidth: 740, MinHeight: 460, View: g.view,
			BeforeRender: func(s *ui.Surface) error {
				next := g.theme()
				if g.turnPage {
					g.turnPage = false
					if !next.ReduceMotion {
						// The old tree is still mounted at this point. Capture it
						// once per page change, before View builds the next page.
						frame, err := s.Render()
						if err != nil {
							return err
						}
						g.wave.Start(frame)
					}
				}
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
		g := newGallery(frame.dark)
		if err := exportFrame(filepath.Join(out, frame.name+".png"), g); err != nil {
			return err
		}
		g.page = "library"
		if err := exportFrame(filepath.Join(out, "library-"+frame.name+".png"), g); err != nil {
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
