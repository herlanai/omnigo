package ceraui

import (
	"image"
	"image/draw"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// Card adds an optional heading above the caller's content. A footer can be
// supplied as the last child. An empty title reserves no space.
func (t Theme) Card(id, title string, children ...*ui.Element) *ui.Element {
	if title != "" {
		children = append([]*ui.Element{ui.Heading(id+"/title", title, 4).TextColor(t.Palette().Ink)}, children...)
	}
	return t.Surface(id, children...).Padding(20).Gap(8)
}

type AvatarOptions struct {
	Size     float64
	Fallback string
}

// Avatar snapshots a centered square crop of a local image. When no image
// is available the initials come from at most two words of the display name.
func (t Theme) Avatar(id, name string, src image.Image, opts ...AvatarOptions) *ui.Element {
	o := AvatarOptions{}
	if len(opts) > 0 {
		o = opts[0]
	}
	if !(o.Size > 0) || math.IsInf(o.Size, 1) {
		o.Size = 44
	}
	if o.Fallback == "" {
		words := strings.Fields(name)
		for _, w := range words[:min(2, len(words))] {
			r, _ := utf8.DecodeRuneInString(w)
			o.Fallback += strings.ToUpper(string(r))
		}
	}
	var pixels *image.RGBA
	if src != nil && !src.Bounds().Empty() {
		b := src.Bounds()
		side := min(b.Dx(), b.Dy())
		if side > 4096 {
			panic("ceraui: avatar exceeds 4096 pixels")
		}
		pixels = image.NewRGBA(image.Rect(0, 0, side, side))
		start := b.Min.Add(image.Pt((b.Dx()-side)/2, (b.Dy()-side)/2))
		draw.Draw(pixels, pixels.Bounds(), src, start, draw.Src)
	}
	ink := t.Palette().Ink
	e := ui.Canvas(id, name, func(p *ui.Painter, r ui.Rect) {
		r = indicatorSquare(r)
		if pixels != nil {
			p.Image(r, pixels, r.W/2)
		} else {
			p.CenteredText(r, o.Fallback, ink)
		}
	}).Width(o.Size).Height(o.Size).FontWeight(600).FontSize(min(72, max(6, o.Size*.37)))
	return t.skin(e, keycap, -1)
}

type AvatarGroupOptions struct {
	// Limit defaults to four. Zero shows only the overflow badge.
	Limit, Total int
}

// AvatarGroup overlaps adjacent avatars by 10 DIP. Only visible images are
// snapshotted, even when Total includes members not fetched yet.
func (t Theme) AvatarGroup(id string, members []ui.AvatarMember, opts ...AvatarGroupOptions) *ui.Element {
	o := AvatarGroupOptions{Limit: 4}
	if len(opts) > 0 {
		o = opts[0]
	}
	visible := max(0, min(o.Limit, len(members)))
	total := max(o.Total, len(members))
	var parts []*ui.Element
	add := func(e *ui.Element) {
		parts = append(parts, e.BoxLayout(ui.BoxLayout{Absolute: true, Left: 34 * float64(len(parts))}))
	}
	for i, m := range members[:visible] {
		add(t.Avatar(id+"/"+strconv.Itoa(i), m.Name, m.Image))
	}
	if extra := total - visible; extra > 0 {
		label := "+" + strconv.Itoa(extra)
		add(t.Avatar(id+"/more", label, nil, AvatarOptions{Fallback: label}))
	}
	return ui.Row(id, parts...).Height(44).Width(float64(10 + 34*len(parts))).Role("group").Label(strconv.Itoa(total) + " members").Hidden(total == 0)
}

type Tone uint8

const (
	DefaultTone Tone = iota
	PositiveTone
	NegativeTone
	AccentTone
)

type BadgeOptions struct {
	Tone Tone
	Icon ui.IconSource
}

func displayInsets(y, x float64) ui.BoxLayout {
	return ui.BoxLayout{PaddingSet: true, PaddingTop: y, PaddingBottom: y, PaddingLeft: x, PaddingRight: x, AlignItems: ui.BoxCenter, Justify: ui.BoxCenter}
}

func (t Theme) Badge(id, label string, opts ...BadgeOptions) *ui.Element {
	o := BadgeOptions{}
	if len(opts) > 0 {
		o = opts[0]
	}
	c := t.Palette()
	ink := c.Ink
	switch o.Tone {
	case PositiveTone:
		ink = c.Positive
	case NegativeTone:
		ink = c.Error
	case AccentTone:
		ink = c.AccentInk
	}
	if o.Icon == nil {
		return t.skin(ui.Badge(id, label).Size(ui.ControlNormal).Variant(ui.Ghost).Height(28).FontSize(13).FontWeight(600).TextColor(ink), keycap, -1)
	}
	return t.skin(ui.Row(id,
		ui.Icon(id+"/icon", "", o.Icon, ui.IconOptions{Size: 14, Color: ink}),
		ui.Text(id+"/text", label).Height(18).FontSize(13).FontWeight(600).TextColor(ink),
	).Gap(6).BoxLayout(displayInsets(5, 12)), keycap, -1)
}

// Chip has a distinct, keyboard-accessible remove button when remove is non-nil.
func (t Theme) Chip(id, label string, remove func(), removeLabel ...string) *ui.Element {
	ink := t.Palette().Ink
	parts := []*ui.Element{ui.Text(id+"/text", label).FontWeight(500).Height(20).TextColor(ink)}
	if remove != nil {
		name := "Remove"
		if len(removeLabel) > 0 {
			name = removeLabel[0]
		}
		e := ui.Button(id+"/remove", "×", remove).Label(name).Variant(ui.Ghost).Height(20).Width(18).FontSize(18).TextColor(ink)
		parts = append(parts, t.skin(e, transparent, -1))
	}
	return t.skin(ui.Row(id, parts...).Gap(6).BoxLayout(displayInsets(7, 14)), keycap, -1)
}

func (t Theme) Kbd(id, text string) *ui.Element {
	c := t.Palette()
	return ui.Badge(id, text).Role("key").Variant(ui.Ghost).Height(26).FontSize(13).FontWeight(500).TextColor(c.Ink).
		WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
			t.paint(p, a.Bounds, keycap, 9)
			return true
		}, false).PaintDecoration(func(p *ui.Painter, r ui.Rect) {
		p.Clipped(ui.Rect{X: r.X, Y: r.Y + r.H, W: r.W, H: 2}).Fill(ui.Rect{X: r.X, Y: r.Y + 2, W: r.W, H: r.H}, c.Bevel, 9)
	})
}

// Table displays a scrollable, equally divided grid. Retain scroll across
// view rebuilds. Missing cells are empty, excess ones are ignored.
func (t Theme) Table(id string, scroll *ui.ScrollState, columns []string, rows [][]string) *ui.Element {
	if scroll == nil {
		scroll = &ui.ScrollState{}
	}
	c := t.Palette()
	makeRow := func(key string, values []string, header bool) *ui.Element {
		role, weight := "cell", 500
		if header {
			role, weight = "columnheader", 700
		}
		cells := make([]*ui.Element, len(columns))
		for i := range cells {
			value := ""
			if i < len(values) {
				value = values[i]
			}
			cell := key + "/" + strconv.Itoa(i)
			cells[i] = ui.Row(cell, ui.Text(cell+"/text", value).Height(20).FontWeight(weight).TextColor(c.Ink)).
				Role(role).Label(value).Grow(1).BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingLeft: 16, PaddingRight: 16})
		}
		return ui.Row(key, cells...).Gap(0).Role("row").Height(40).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter}).
			PaintSurface(func(p *ui.Painter, r ui.Rect) {
				if header || key != id+"/row/0" {
					if header {
						r.Y += r.H - 1
					}
					r.H = 1
					p.Fill(r, c.Line, 0)
				}
			})
	}
	parts := []*ui.Element{makeRow(id+"/head", columns, true)}
	for i, row := range rows {
		parts = append(parts, makeRow(id+"/row/"+strconv.Itoa(i), row, false))
	}
	list := ui.ScrollArea(id+"/rows", scroll, parts...).Gap(0).OverlayScrollbars(true).AutoHideScrollbars(true).Height(min(220, float64(len(parts))*40))
	return t.Surface(id, list).Role("table")
}

// AspectRatio defaults to 16:9 when ratio is zero.
func (t Theme) AspectRatio(id string, ratio float64, child *ui.Element) *ui.Element {
	if ratio == 0 {
		ratio = 16. / 9
	}
	return ui.AspectRatio(id, ratio, child)
}

func (t Theme) Collapsible(id, title string, open bool, change func(bool), children ...*ui.Element) *ui.Element {
	return t.disclosure(id, title, open, change, nil, children...)
}

func (t Theme) disclosure(id, title string, open bool, change func(bool), navigate func(ui.KeyEvent) bool, children ...*ui.Element) *ui.Element {
	ink := t.Palette().Ink
	header := ui.ActionRow(id+"/trigger", title, func() {
		if change != nil {
			change(!open)
		}
	},
		ui.Label(id+"/title", title).TextColor(ink).Grow(1).Height(20),
		ui.Canvas(id+"/arrow", "", func(p *ui.Painter, r ui.Rect) {
			dy := 2.8
			if open {
				dy = -dy
			}
			x, y := r.X+r.W/2, r.Y+r.H/2
			p.Line(x-5, y-dy, x, y+dy, 2, ink)
			p.Line(x, y+dy, x+5, y-dy, 2, ink)
		}).Width(12).Height(12).Role("presentation"),
	).Expanded(open).Gap(16).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
	if navigate != nil {
		header.OnKey(navigate)
	}
	t.skin(header, transparent, 8)
	body := ui.Column(id+"/content", children...).Hidden(!open)
	return t.skin(ui.Column(id, header, body).Gap(10).BoxLayout(displayInsets(12, 16)), keycap, 18)
}

// Accordion keeps open IDs under application control. Arrow navigation skips
// disabled headers; Enter and Space toggle independently of focus movement.
func (t Theme) Accordion(id string, items []ui.AccordionItem, open map[string]bool, multiple bool, change func(map[string]bool)) *ui.Element {
	items = append([]ui.AccordionItem(nil), items...)
	sections := make([]*ui.Element, len(items))
	for i, item := range items {
		toggle := func(show bool) {
			next := map[string]bool{}
			if multiple {
				for _, it := range items {
					if open[it.ID] {
						next[it.ID] = true
					}
				}
			}
			if show {
				next[item.ID] = true
			} else {
				delete(next, item.ID)
			}
			if change != nil {
				change(next)
			}
		}
		nav := func(ev ui.KeyEvent) bool {
			start, step := i, 1
			switch ev.Key {
			case "Down":
			case "Up":
				step = -1
			case "Home":
				start = -1
			case "End":
				start, step = 0, -1
			default:
				return false
			}
			for n := 1; n <= len(items); n++ {
				target := items[(start+len(items)+step*n)%len(items)]
				if !target.Disabled && ev.RequestFocus != nil {
					ev.RequestFocus(id + "/" + target.ID + "/trigger")
					break
				}
			}
			return true
		}
		sections[i] = t.disclosure(id+"/"+item.ID, item.Title, open[item.ID], toggle, nav, item.Content).Disabled(item.Disabled)
	}
	return ui.Column(id, sections...).Gap(8)
}

// PageLabels localizes the two navigation actions in Pagination and Carousel.
type PageLabels struct{ Previous, Next string }

func pageLabels(labels []PageLabels) PageLabels {
	o := PageLabels{}
	if len(labels) > 0 {
		o = labels[0]
	}
	if o.Previous == "" {
		o.Previous = "Previous"
	}
	if o.Next == "" {
		o.Next = "Next"
	}
	return o
}

func (t Theme) pageArrow(id, label string, previous, compact bool, fn func()) *ui.Element {
	o := ButtonOptions{}
	size := 42.
	glyph := "›"
	if compact {
		o.Size = Small
		o.Variant = Ghost
		size = 34
	}
	if previous {
		glyph = "‹"
	}
	return t.Button(id, glyph, fn, o).Label(label).Width(size).Height(size).FontSize(20)
}

// Carousel wraps around in either direction. Only the active slide is mounted.
func (t Theme) Carousel(id, label string, index int, slides []*ui.Element, change func(int), labels ...PageLabels) *ui.Element {
	names := pageLabels(labels)
	index = max(0, min(index, len(slides)-1))
	step := func(by int) func() {
		return func() {
			if change != nil && len(slides) > 1 {
				change((index + by + len(slides)) % len(slides))
			}
		}
	}
	disabled := len(slides) < 2
	parts := []*ui.Element{t.pageArrow(id+"/prev", names.Previous, true, false, step(-1)).Disabled(disabled)}
	if len(slides) > 0 {
		parts = append(parts, ui.Row(id+"/slide", slides[index]).Grow(1).BoxLayout(ui.BoxLayout{Justify: ui.BoxCenter}))
	}
	parts = append(parts, t.pageArrow(id+"/next", names.Next, false, false, step(1)).Disabled(disabled))
	return t.Surface(id, ui.Row(id+"/track", parts...).Gap(16).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, Justify: ui.BoxCenter})).
		Padding(12).Role("region").Label(label)
}

func (t Theme) Breadcrumb(id string, items []ui.NavigationItem) *ui.Element {
	ink := t.Palette().Ink
	parts := []*ui.Element{}
	for i, item := range items {
		key := id + "/" + item.ID
		color := ink
		if i != len(items)-1 {
			color = alpha(ink, .8)
		}
		if i > 0 {
			parts = append(parts, ui.Text(key+"/sep", "›").TextColor(color).Height(20).Role("presentation"))
		}
		e := ui.Label(key, item.Label).TextColor(color).Height(20)
		if item.Action != nil {
			e.Role("link").OnActivate(item.Action).Disabled(item.Disabled).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
				if a.Hovered {
					r := a.Bounds
					p.Line(r.X, r.Y+r.H-1, r.X+r.W, r.Y+r.H-1, 1, color)
				}
				return true
			}, false)
		}
		if i == len(items)-1 {
			e.Description("Current page")
		}
		parts = append(parts, e)
	}
	return t.skin(ui.Row(id, parts...).Gap(8).BoxLayout(displayInsets(12, 18)).Role("navigation").Label("Breadcrumb"), keycap, -1)
}

// Pagination is one-based. At most three numeric keys are built even for a
// very large page count.
func (t Theme) Pagination(id string, page, count int, change func(int), labels ...PageLabels) *ui.Element {
	names := pageLabels(labels)
	page = max(1, min(page, count))
	start := max(1, min(count-2, page-1))
	move := func(to int) func() {
		return func() {
			if change != nil && to >= 1 && to <= count && to != page {
				change(to)
			}
		}
	}
	parts := []*ui.Element{t.pageArrow(id+"/prev", names.Previous, true, true, move(page-1)).Disabled(page <= 1)}
	for i := range min(count, 3) {
		n := start + i
		name := strconv.Itoa(n)
		o := ButtonOptions{Size: Small, Variant: Ghost}
		if n == page {
			o.Variant = Default
		}
		key := t.Button(id+"/page/"+name, name, move(n), o).BoxLayout(ui.BoxLayout{MinWidth: 35})
		if n == page {
			key.Description("Current page").TextColor(t.Palette().AccentInk)
		}
		parts = append(parts, key)
	}
	parts = append(parts, t.pageArrow(id+"/next", names.Next, false, true, move(page+1)).Disabled(page >= count))
	return t.skin(ui.Row(id, parts...).Gap(2).Padding(5).Role("navigation").Label("Pagination").BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, Justify: ui.BoxCenter}), socket, -1)
}

// Steps shows completed, current and pending items. Current is zero-based.
func (t Theme) Steps(id string, items []string, current int) *ui.Element {
	c := t.Palette()
	parts := make([]*ui.Element, len(items))
	for i, item := range items {
		key := id + "/" + strconv.Itoa(i)
		name := strconv.Itoa(i + 1)
		ink := c.Ink
		if i < current {
			name = "✓"
		}
		if i > current {
			ink = alpha(ink, .75)
		}
		badge := t.Badge(key+"/number", name).TextColor(ink)
		if i == current {
			badge.TextColor(c.OnAccent).Description("Current step")
			t.skin(badge, actionFill, -1)
		}
		if i < current {
			badge.TextColor(c.AccentInk)
		}
		parts[i] = ui.Column(key, badge, ui.Row(key+"/line", ui.Label(key+"/label", item).TextColor(ink)).
			BoxLayout(ui.BoxLayout{Justify: ui.BoxCenter})).Gap(6).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter}).Role("listitem")
	}
	return ui.Row(id, parts...).Gap(14).Role("list").BoxLayout(ui.BoxLayout{Justify: ui.BoxCenter})
}
