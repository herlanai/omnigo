package glass

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/internal/optics"
)

// InputOptions extends a plain Input with validation, clear and submit.
// Validation is synchronous, and is suppressed while composing text.
type InputOptions struct {
	Placeholder        string
	Validate           func(string) string
	OnChange, OnSubmit func(string)
}

func clearable(id, label string, text *ui.TextBuffer, o InputOptions) (*ui.Element, *ui.Element) {
	if text == nil {
		panic("glass: nil input buffer")
	}
	errText := ""
	if o.Validate != nil && text.Composition() == "" {
		errText = o.Validate(text.String())
	}
	input := Input(id+"/input", label, text).Placeholder(o.Placeholder).Invalid(errText != "").Description(errText).Grow(1).OnTextChange(o.OnChange)
	input.OnSubmit(func() {
		if text.Composition() == "" && o.OnSubmit != nil && (o.Validate == nil || o.Validate(text.String()) == "") {
			o.OnSubmit(text.String())
		}
	})
	hasClear := text.String() != "" && text.Composition() == ""
	clear := Button(id+"/clear", "×", func() {
		if text.String() == "" || text.Composition() != "" {
			return
		}
		text.Set("")
		if o.OnChange != nil {
			o.OnChange("")
		}
	}).Label("Clear " + label).Width(36).Height(36).FontSize(19).Hidden(!hasClear)
	// Keep the native editing and keyboard targets throughout the split.
	transparent := func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		if a.Focused || a.Invalid {
			p.Stroke(a.Bounds, a.Border, a.Radius, 1.4)
		}
		if a.Hovered && a.Kind == ui.ButtonKind {
			p.Fill(a.Bounds, tint(p.Theme().Text, 24), 18)
		}
		return true
	}
	input.WithSurfacePainter(transparent, false)
	clear.WithSurfacePainter(transparent, false)
	row := ui.Row(id+"/field", input.Height(36), clear).Gap(6).Invalid(errText != "").SurfaceTransition(strconv.FormatBool(hasClear))
	row.WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		r := a.Bounds
		if a.Invalid {
			r.X += 3.5 * math.Sin(6*math.Pi*a.Arrival) * (1 - a.Arrival)
		}
		join := a.Arrival
		if hasClear {
			join = 1 - join
		}
		c := tint(p.Theme().Surface, 94)
		if a.Disabled {
			c.A /= 2
		}
		optics.Lens{Radius: r.H / 2, Blur: 2, Bend: 9, Tint: c}.Droplet(p, r, join)
		return true
	}, false)
	group := ui.Column(id, row).Gap(5).Role("group").Label(label)
	if errText != "" {
		group = ui.Column(id, row, ui.Text(id+"/error", errText).Wrap(true).Role("alert")).Gap(5).Role("group").Label(label)
	}
	return group, input
}

// InputWithOptions keeps the editor at id+"/input" when the clear button
// or message appears. It uses the same text buffer and undo stack as Input.
func InputWithOptions(id, label string, text *ui.TextBuffer, o InputOptions) *ui.Element {
	group, _ := clearable(id, label, text, o)
	return group
}

// SearchLayer may supply local items, a remote search, or both. Results are
// identified by (layer ID, item ID). Complete remote work on the UI goroutine.
type SearchLayer struct {
	ID, Label string
	Items     []ui.Option
	Search    func(query string, finish func([]ui.Option, error))
}
type SearchState struct {
	Query   *ui.TextBuffer
	Layer   string // Empty searches all layers.
	serial  uint64
	active  string
	results map[string]*response
	scroll  ui.ScrollState
}
type response struct {
	items   []ui.Option
	loading bool
	err     error
}

// Refresh restarts remote layers after a programmatic query change. User
// edits trigger this automatically. Old responses cannot overwrite newer ones.
func (s *SearchState) Refresh(layers []SearchLayer) {
	s.serial++
	token := s.serial
	s.active = ""
	s.scroll.Y = 0
	s.results = nil
	if s.Query == nil {
		return
	}
	q := strings.TrimSpace(s.Query.String())
	if q == "" {
		return
	}
	s.results = make(map[string]*response)
	for _, layer := range layers {
		if layer.Search == nil || s.Layer != "" && s.Layer != layer.ID {
			continue
		}
		r := &response{loading: true}
		s.results[layer.ID] = r
		layer.Search(q, func(items []ui.Option, err error) {
			if !r.loading || s.serial != token || s.Query == nil || strings.TrimSpace(s.Query.String()) != q {
				return
			}
			r.loading, r.err = false, err
			r.items = append([]ui.Option(nil), items...)
		})
	}
}

type match struct {
	id, layer string
	option    ui.Option
}

// Search offers selectable sources when empty. Type to show grouped results.
// Up/Down move the highlight without moving focus from the native editor.
func Search(id, label string, s *SearchState, layers []SearchLayer, choose func(layer string, item ui.Option)) *ui.Element {
	if s == nil {
		panic("glass: nil search state")
	}
	if s.Query == nil {
		s.Query = ui.NewTextBuffer("")
	}
	q := strings.ToLower(strings.TrimSpace(s.Query.String()))
	seen := make(map[string]bool)
	var chips, rows []*ui.Element
	var choices []match
	active := -1
	loading := false
	for _, layer := range layers {
		if layer.ID == "" || seen[layer.ID] {
			panic("glass: duplicate or empty search layer")
		}
		seen[layer.ID] = true
		prefix := id + "/layer/" + layer.ID
		if q == "" {
			chips = append(chips, Toggle(prefix, layer.Label, s.Layer == layer.ID, func(v bool) {
				s.Layer = ""
				if v {
					s.Layer = layer.ID
				}
				s.Refresh(layers)
			}))
			continue
		}
		if s.Layer != "" && layer.ID != s.Layer {
			continue
		}
		var matches []ui.Option
		for _, item := range layer.Items {
			if strings.Contains(strings.ToLower(item.Label), q) {
				matches = append(matches, item)
			}
		}
		var status string
		if r := s.results[layer.ID]; r != nil {
			switch {
			case r.loading:
				status = "Searching…"
				loading = true
			case r.err != nil:
				status = r.err.Error()
			default:
				matches = append(matches, r.items...)
			}
		}
		if len(matches) == 0 && status == "" {
			continue
		}
		rows = append(rows, ui.Label(prefix+"/title", layer.Label))
		if status != "" {
			rows = append(rows, ui.Text(prefix+"/status", status).Role("status").Wrap(true))
		}
		found := make(map[string]bool)
		for _, item := range matches {
			if item.ID == "" || found[item.ID] {
				continue
			}
			found[item.ID] = true
			key := prefix + "/option/" + item.ID
			if !item.Disabled {
				if active < 0 || s.active == key {
					active = len(choices)
				}
				choices = append(choices, match{key, layer.ID, item})
			}
			button := Button(key, item.Label, func() {
				if choose != nil {
					choose(layer.ID, item)
				}
			}).Disabled(item.Disabled).Role("option")
			if !item.Disabled && active >= 0 && choices[active].id == key && (s.active == key || s.active == "") {
				button.Variant(ui.Primary)
			}
			rows = append(rows, button)
		}
	}
	editor, field := clearable(id+"/query", label, s.Query, InputOptions{Placeholder: label, OnChange: func(string) { s.Refresh(layers) }})
	field.Role("searchbox").OnKey(func(ev ui.KeyEvent) bool {
		if s.Query.Composition() != "" {
			return false
		}
		switch ev.Key {
		case "Escape":
			s.Query.Set("")
			s.Layer = ""
			s.Refresh(layers)
		case "Up", "Down":
			if len(choices) == 0 {
				return false
			}
			step := 1
			if ev.Key == "Up" {
				step = -1
			}
			active = (active + step + len(choices)) % len(choices)
			s.active = choices[active].id
		case "Enter":
			if active >= 0 && !ev.Repeat && choose != nil {
				m := choices[active]
				choose(m.layer, m.option)
			}
		default:
			return false
		}
		return true
	})
	children := []*ui.Element{editor}
	if q == "" && len(chips) > 0 {
		children = append(children, ui.Row(id+"/layers", chips...).Gap(7))
	}
	if q != "" {
		if len(rows) == 0 && !loading {
			rows = append(rows, ui.Text(id+"/empty", "No results").Role("status"))
		}
		list := ui.ScrollArea(id+"/matches", &s.scroll, rows...).Height(min(204, float64(len(rows))*40)).Gap(5).Role("listbox").Label(fmt.Sprintf("%d results", len(choices))).AutoHideScrollbars(true)
		if s.active != "" {
			list.RevealChild(s.active)
		}
		children = append(children, Card(id+"/results", list).Padding(10))
	}
	return ui.Column(id, children...).Gap(8).Role("search").Label(label)
}
