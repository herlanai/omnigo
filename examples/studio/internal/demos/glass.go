package demos

import (
	"fmt"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/baseui/glass"
)

const glassControlsID = "glass-controls"

type glassDemo struct {
	start                           ui.TimeInputState
	limit                           ui.NumberInputState
	tags                            ui.TokenFieldState
	details                         map[string]bool
	browsePage                      int
	context                         ui.ContextMenuState
	wallpaper                       *image.NRGBA
	wallpaperDark                   bool
	finish                          string
	page, layout, location          string
	search                          *ui.TextBuffer
	combo                           ui.ComboboxState
	menu                            ui.MenuState
	date                            *ui.DatePickerState
	repetitions                     float64
	sheet, popover, confirm, pinned bool
	name, notes                     *ui.TextBuffer
	preset                          ui.SelectState
	backdrop                        string
	level                           float64
	enabled                         bool
	notify                          bool
	open                            bool
}

func (d *Demo) glassContent() *ui.Element {
	if d.glass == nil {
		d.glass = &glassDemo{
			browsePage: 1, start: ui.TimeInputState{Value: time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)},
			limit: ui.NumberInputState{Value: 25}, tags: ui.TokenFieldState{Tokens: []string{"Focus"}},
			finish: "regular", page: "workspace", layout: "list", location: "Library", search: ui.NewTextBuffer(""),
			repetitions: 3, date: ui.NewDatePickerState(ui.Date{Year: 2026, Month: 12, Day: 1}),
			name: ui.NewTextBuffer("Focus workspace"), notes: ui.NewTextBuffer(""),
			preset: ui.SelectState{Value: "ocean"}, backdrop: "color", level: 65,
			enabled: true, notify: true,
		}
	}
	s := d.glass
	var body *ui.Element
	switch s.page {
	case "inputs":
		body = s.inputs()
	case "navigation":
		body = s.navigation()
	default:
		body = s.workspace()
	}
	var pages []ui.NavigationItem
	for _, item := range []ui.Option{{ID: "workspace", Label: "Workspace"}, {ID: "inputs", Label: "Inputs"}, {ID: "navigation", Label: "Navigation"}} {
		pages = append(pages, ui.NavigationItem{ID: item.ID, Label: item.Label, Action: func() { s.page = item.ID }})
	}
	return ui.Column("glass-controls/demo",
		d.windowHeader(ui.Text("heading", "Glass Studio").FontSize(36).FontWeight(700)),
		ui.Row("glass-controls/nav", ui.Row("glass-controls/tab-region", glass.TabBar("pages", s.page, pages)).Grow(1),
			glass.SegmentedControl("glass-controls/mode", "Backdrop", s.backdrop, []ui.Option{{ID: "color", Label: "Spectrum"}, {ID: "solid", Label: "Solid"}}, func(v string) { s.backdrop = v })),
		ui.ScrollArea("glass-controls/scroll", &d.PreviewScroll, body).Grow(1),
		glass.Dialog("glass-controls/dialog", "Review settings", s.open, func() { s.open = false },
			ui.Text("glass-controls/summary", fmt.Sprintf("%s · %.0f%% intensity", s.name.String(), s.level)).Wrap(true),
			glass.Button("glass-controls/done", "Done", func() { s.open = false }).Variant(ui.Primary)),
	).Padding(32).Gap(24).PaintSurface(s.paintBackdrop)
}

func (s *glassDemo) workspace() *ui.Element {
	form := glass.Panel("glass-controls/form",
		ui.Heading("glass-controls/form-title", "Workspace settings", 2),
		ui.Field("glass-controls/name-field", "Name", glass.Input("glass-controls/name", "Name", s.name), "", ""),
		ui.Field("glass-controls/preset-field", "Preset", glass.Select("glass-controls/preset", "Preset", &s.preset, []ui.Option{
			{ID: "ocean", Label: "Ocean"}, {ID: "aurora", Label: "Aurora"}, {ID: "dusk", Label: "Dusk"},
		}), "", ""),
		ui.Field("glass-controls/notes-field", "Notes", glass.Textarea("glass-controls/notes", "Notes", s.notes).Placeholder("Add a note…").Height(72), "", ""),
		glass.Checkbox("glass-controls/notify", "Show notifications", s.notify, func(v bool) { s.notify = v }),
	).Grow(1)
	material := glass.Regular
	switch s.finish {
	case "clear":
		material = glass.Clear
	case "opaque":
		material = glass.Opaque
	}
	preview := glass.PanelWithMaterial("glass-controls/preview", material,
		ui.Row("glass-controls/preview-header", ui.Heading("glass-controls/preview-title", "Preview", 2).Grow(1), glass.Badge("glass-controls/badge", "Live")),
		glass.Switch("glass-controls/enabled", "Enable preview", s.enabled, func(v bool) { s.enabled = v }),
		ui.Field("glass-controls/level-field", fmt.Sprintf("Intensity · %.0f%%", s.level),
			glass.Slider("glass-controls/level", "Intensity", s.level, 0, 100, 1, func(v float64) { s.level = v }).Disabled(!s.enabled), "", ""),
		glass.Progress("glass-controls/progress", "Intensity preview", s.level/100),
		ui.Field("glass-controls/material-field", "Material", glass.SegmentedControl("glass-controls/finish", "Panel material", s.finish, []ui.Option{
			{ID: "regular", Label: "Regular"}, {ID: "clear", Label: "Clear"}, {ID: "opaque", Label: "Opaque"},
		}, func(v string) { s.finish = v }), "", ""),
		glass.Button("glass-controls/review", "Review settings", func() { s.open = true }).Variant(ui.Primary).Disabled(!s.enabled),
		ui.Row("glass-controls/comparison",
			glass.Button("glass-controls/glass", "Glass", func() { s.open = true }).Grow(1),
			ui.Button("glass-controls/default", "BaseUI", func() { s.open = true }).Variant(ui.Outline).Grow(1),
		),
	).Grow(1)
	return ui.Row("glass-controls/cards", form, preview).Gap(18)
}

func (s *glassDemo) paintBackdrop(p *ui.Painter, r ui.Rect) {
	if s.backdrop == "solid" {
		p.Fill(r, p.Theme().Background, 24)
		return
	}
	// Only the wallpaper is static. Controls still sample the current composited frame.
	dark := p.Theme().Background.R < 128
	w, h := int(math.Ceil(r.W)), int(math.Ceil(r.H))
	if w <= 0 || h <= 0 {
		return
	}
	// Bound the per-window cache on large monitors and preserve aspect ratio.
	ratio := min(1., 1200./float64(max(w, h)))
	w, h = max(1, int(float64(w)*ratio)), max(1, int(float64(h)*ratio))
	bounds := image.Rect(0, 0, w, h)
	if s.wallpaper == nil || s.wallpaper.Bounds() != bounds || dark != s.wallpaperDark {
		s.wallpaper = makeWallpaper(bounds, dark)
		s.wallpaperDark = dark
	}
	p.Image(r, s.wallpaper, 24)
}

func makeWallpaper(bounds image.Rectangle, dark bool) *image.NRGBA {
	img := image.NewNRGBA(bounds)
	a := color.NRGBA{R: 174, G: 182, B: 253, A: 255}
	b := color.NRGBA{R: 93, G: 201, B: 222, A: 255}
	c := color.NRGBA{R: 247, G: 175, B: 151, A: 255}
	if dark {
		a = color.NRGBA{R: 33, G: 27, B: 70, A: 255}
		b = color.NRGBA{R: 12, G: 67, B: 103, A: 255}
		c = color.NRGBA{R: 105, G: 51, B: 132, A: 255}
	}
	for y := 0; y < bounds.Dy(); y++ {
		v := (float64(y) + .5) / float64(bounds.Dy())
		for x := 0; x < bounds.Dx(); x++ {
			u := (float64(x) + .5) / float64(bounds.Dx())
			sweep := u*.7 + v*.3
			wave := v - .50 + .28*math.Sin(u*5.4)
			light := .5 + .48*math.Tanh(12*wave)
			ribbon := math.Exp(-22*math.Abs(wave)) + .52*math.Exp(-34*math.Abs(wave-.13))
			channel := func(a, b, c uint8) uint8 {
				base := (float64(a)*(1-sweep)+float64(b)*sweep)*(1-light) + float64(c)*light
				return uint8(base + (255-base)*min(.85, .72*ribbon))
			}
			img.SetNRGBA(x, y, color.NRGBA{R: channel(a.R, b.R, c.R), G: channel(a.G, b.G, c.G), B: channel(a.B, b.B, c.B), A: 255})
		}
	}
	return img
}

func (s *glassDemo) inputs() *ui.Element {
	presets := []ui.Option{{ID: "ocean", Label: "Ocean"}, {ID: "aurora", Label: "Aurora"}, {ID: "dusk", Label: "Dusk"}}
	return ui.Row("inputs",
		glass.Panel("inputs/pickers", ui.Heading("inputs/pickers/title", "Schedule", 2),
			ui.Field("inputs/date-field", "Date", glass.DatePicker("inputs/date", "Session date", s.date, ui.CalendarOptions{}), "", ""),
			glass.Stepper("inputs/step", "Sessions", s.repetitions, 1, 12, 1, func(v float64) { s.repetitions = v }).Width(145),
			ui.Field("inputs/start-field", "Start time", glass.TimeInput("inputs/start", "Start time", &s.start, ui.TimeInputOptions{}), "", ""),
			ui.Field("inputs/limit-field", "Minutes per session", glass.NumberInput("inputs/limit", "Minutes per session", &s.limit, ui.NumberInputOptions{Min: 1, Max: 120, Step: 1}), "", ""),
			glass.Toggle("inputs/pin", "Pin schedule", s.pinned, func(v bool) { s.pinned = v }),
		).Grow(1),
		glass.Panel("inputs/choices", ui.Heading("inputs/choices/title", "Preferences", 2),
			ui.Field("inputs/sound-field", "Soundscape", glass.Combobox("inputs/sound", "Soundscape", &s.combo, presets, func(v string) { s.combo.Value = v }), "", ""),
			ui.Field("inputs/tags-field", "Tags", glass.TokenField("inputs/tags", "Session tags", &s.tags, ui.TokenFieldOptions{Suggestions: []string{"Focus", "Planning", "Reading", "Work"}, MaxTokens: 5}), "", ""),
			glass.RadioGroup("inputs/layout", "Layout", s.layout, []ui.Option{{ID: "list", Label: "List"}, {ID: "grid", Label: "Grid"}}, func(v string) { s.layout = v }),
		).Grow(1),
	).Gap(18)
}

func (s *glassDemo) navigation() *ui.Element {
	var items []ui.NavigationItem
	for _, name := range []string{"Library", "Favorites", "Recent"} {
		if strings.Contains(strings.ToLower(name), strings.ToLower(s.search.String())) {
			items = append(items, ui.NavigationItem{ID: name, Label: name, Action: func() { s.location = name }})
		}
	}
	var list *ui.Element
	if len(items) > 0 {
		list = glass.Sidebar("nav/sidebar", s.location, items)
	} else {
		list = ui.Text("nav/empty", "No matching locations")
	}
	closeSheet := func() { s.sheet = false }
	closeConfirm := func() { s.confirm = false }
	collections := []string{"Morning focus", "Reading hour", "Weekly planning"}
	title := collections[s.browsePage-1]
	return ui.Column("navigation-page", glass.Breadcrumb("nav/trail", []ui.NavigationItem{
		{ID: "workspace", Label: "Workspace", Action: func() { s.page = "workspace" }}, {ID: "location", Label: s.location},
	}), ui.Row("nav",
		glass.Panel("nav/library", ui.Heading("nav/library-title", "Locations", 2),
			glass.SearchField("nav/search", "Filter locations", s.search, nil), list).Grow(1),
		glass.Panel("nav/actions", ui.Heading("nav/title", s.location, 2),
			glass.Toolbar("nav/toolbar", "View actions", []ui.ToolbarItem{
				{ID: "inspect", Label: "Inspect", Action: func() { s.sheet = true }},
				{ID: "pin", Label: "Pin", Toggle: true, Checked: s.pinned, Action: func() { s.pinned = !s.pinned }},
			}),
			ui.Row("nav/menu-row",
				glass.Menu("nav/menu", "Actions", &s.menu, []ui.MenuItem{{ID: "inspect", Label: "Inspect location", Action: func() { s.sheet = true }}, {ID: "reset", Label: "Reset selection…", Action: func() { s.confirm = true }}}).Grow(1),
				glass.IconButton("nav/info", "Location info", lucide.Must("info"), func() { s.popover = !s.popover }).Width(38)),
			glass.Popover("nav/popover", "nav/info", s.popover, func() { s.popover = false }, ui.Text("nav/info-text", "Current location · "+s.location)),
			glass.Sheet("nav/sheet", s.location, s.sheet, ui.Bottom, closeSheet, glass.Switch("nav/sheet-pin", "Pinned", s.pinned, func(v bool) { s.pinned = v })),
			glass.AlertDialog("nav/alert", "Reset selection?", "Return to Library and clear the search.", s.confirm, closeConfirm, func() { s.location = "Library"; s.search.Set(""); closeConfirm() }),
		).Grow(1),
	).Gap(18),
		glass.Panel("collection", ui.Heading("collection/heading", "Session library", 2),
			glass.ContextMenu("collection/context", glass.Button("collection/current", title, func() { s.details = map[string]bool{"settings": true} }), &s.context,
				[]ui.MenuItem{{ID: "open", Label: "Show session details", Action: func() { s.details = map[string]bool{"settings": true} }}}),
			glass.HoverCard("collection/hover", "collection/current", ui.Text("collection/hint", fmt.Sprintf("%s · session %d of %d", title, s.browsePage, len(collections)))),
			glass.Accordion("collection/details", []ui.AccordionItem{{ID: "settings", Title: "Session details", Content: ui.Text("collection/summary", fmt.Sprintf("%s · %.0f minutes · %s", title, s.limit.Value, s.start.Value.Format("15:04")))}}, s.details, false, func(v map[string]bool) { s.details = v }),
			glass.Pagination("collection/pages", s.browsePage, len(collections), func(v int) { s.browsePage = v }),
		)).Gap(18)
}
