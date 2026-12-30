package liquidclass

import (
	"image"
	"image/draw"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

// displayFrame keeps a composite's own root, role, and input geometry while
// painting a single lens underneath its contents. Only the root gets a frame.
func displayFrame(e *ui.Element, radius float64) *ui.Element {
	return e.CornerRadius(radius).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		a.Kind, a.Fill = ui.CardKind, p.Theme().Surface
		return paint(p, a)
	}, false)
}

// Avatar owns a square center crop of the source. Nil and empty images display
// initials. Override both Width and Height together for a different size.
func Avatar(id, name string, source image.Image) *ui.Element {
	var photo *image.RGBA
	if source != nil && !source.Bounds().Empty() {
		b := source.Bounds()
		if b.Dx() > 4096 || b.Dy() > 4096 {
			panic("liquidclass: avatar exceeds 4096 pixels")
		}
		size := min(b.Dx(), b.Dy())
		origin := b.Min.Add(image.Pt((b.Dx()-size)/2, (b.Dy()-size)/2))
		photo = image.NewRGBA(image.Rect(0, 0, size, size))
		draw.Draw(photo, photo.Bounds(), source, origin, draw.Src)
	}
	var initials string
	for i, word := range strings.Fields(name) {
		if i == 2 {
			break
		}
		r, _ := utf8.DecodeRuneInString(word)
		initials += strings.ToUpper(string(r))
	}
	return avatarFace(id, name, initials, photo)
}

func avatarFace(id, name, initials string, photo *image.RGBA) *ui.Element {
	return ui.Canvas(id, name, nil).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		r := a.Bounds
		size := min(r.W, r.H)
		if size <= 0 {
			return true
		}
		circle := ui.Rect{X: r.X + (r.W-size)/2, Y: r.Y + (r.H-size)/2, W: size, H: size}
		t := p.Theme()
		finish{fill: milk(t), radius: size / 2, shadow: 2}.draw(p, circle)
		if photo != nil {
			p.Image(circle, photo, size/2)
			return true
		}
		fontSize := size * .37
		if utf8.RuneCountInString(initials) > 2 {
			fontSize = size * .29
		}
		p.WithFont(max(6, min(72, fontSize)), 600, func(q *ui.Painter) {
			q.CenteredText(circle, initials, t.Text)
		})
		return true
	}, false).Height(44).Width(44)
}

// AvatarGroup overlaps neighboring portraits by 10 DIP and snapshots only the
// visible photos. A zero limit shows all members.
func AvatarGroup(id string, limit int, members ...ui.AvatarMember) *ui.Element {
	if limit < 0 {
		panic("liquidclass: negative avatar limit")
	}
	count := len(members)
	if limit != 0 {
		count = min(count, limit)
	}
	var faces []*ui.Element
	appendFace := func(e *ui.Element) {
		faces = append(faces, e.BoxLayout(ui.BoxLayout{Absolute: true, Left: 34 * float64(len(faces))}))
	}
	for i, member := range members[:count] {
		appendFace(Avatar(id+"/"+strconv.Itoa(i), member.Name, member.Image))
	}
	if n := len(members) - count; n > 0 {
		text := "+" + strconv.Itoa(n)
		if n > 99 {
			text = "99+"
		}
		appendFace(avatarFace(id+"/more", strconv.Itoa(n)+" more", text, nil))
	}
	w := 0.
	if len(faces) > 0 {
		w = 10 + 34*float64(len(faces))
	}
	return ui.Row(id, faces...).Width(w).Height(44).Role("group").Label(strconv.Itoa(len(members)) + " members")
}

func Badge(id, label string) *ui.Element {
	return Frost(ui.Badge(id, label).Height(28).CornerRadius(14).FontSize(13).FontWeight(600).
		ButtonPadding(12).Variant(ui.Outline))
}

// Chip makes only the trailing remove control actionable. Passing nil creates
// a read-only label without a redundant Tab stop.
func Chip(id, label string, remove func()) *ui.Element {
	if remove == nil {
		return Badge(id, label).Height(32).FontSize(14).FontWeight(500).CornerRadius(16)
	}
	caption := ui.Text(id+"/label", label).FontSize(14).FontWeight(500)
	button := Frost(ui.IconButton(id+"/remove", "Remove "+label, lucide.X(), remove).
		Variant(ui.Ghost).Size(ui.ControlXS).CornerRadius(12))
	row := ui.Row(id, caption, button).Height(34).Gap(6).Role("group").Label(label).
		BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, PaddingSet: true, PaddingLeft: 14, PaddingRight: 6})
	return displayFrame(row, 17)
}

func Kbd(id, key string) *ui.Element {
	return Frost(ui.Kbd(id, key).Variant(ui.Outline).FontSize(13).ButtonPadding(8).Height(28).CornerRadius(9))
}

func Separator(id string, vertical ...bool) *ui.Element {
	divider := ui.Canvas(id, "", func(p *ui.Painter, r ui.Rect) { p.Fill(r, alpha(p.Theme().Text, 112), 0) }).Role("separator").Height(1)
	if len(vertical) != 0 && vertical[0] {
		divider.Height(21).Width(1)
	}
	return divider
}

// AspectRatio fills the aspect-constrained area with a single frosted pane.
func AspectRatio(id string, ratio float64, child *ui.Element) *ui.Element {
	pane := ui.Column(id+"/glass", child).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, Justify: ui.BoxCenter})
	return ui.AspectRatio(id, ratio, pane).PaintDecoration(func(p *ui.Painter, r ui.Rect) {
		finish{fill: milk(p.Theme()), radius: 22, shadow: 4}.draw(p, r)
	})
}

// ScrollArea leaves the scrollbar inside the padded glass viewport.
func ScrollArea(id string, state *ui.ScrollState, children ...*ui.Element) *ui.Element {
	return displayFrame(ui.ScrollArea(id, state, children...).Padding(16).Gap(8).Height(220), 22)
}

// Table keeps one translucent surface behind the entire visible window.
// Only the requested rows are read. The data owner applies sort requests.
func Table(id string, state *ui.TableState, columns []ui.TableColumn, data ui.TableData, onSort func(string, bool)) *ui.Element {
	if state == nil || data == nil || state.Offset < 0 || state.Limit < 1 || state.Limit > 10000 {
		panic("liquidclass: invalid table window")
	}
	count := data.Len()
	if count < 0 {
		panic("liquidclass: negative row count")
	}
	seen := map[string]bool{}
	for _, col := range columns {
		if col.ID == "" || seen[col.ID] || col.Width <= 0 || math.IsNaN(col.Width) || math.IsInf(col.Width, 0) {
			panic("liquidclass: invalid table column")
		}
		seen[col.ID] = true
	}
	row := func(key string, index int) *ui.Element {
		cells := make([]*ui.Element, len(columns))
		for i, col := range columns {
			cellID := key + "/" + col.ID
			text := col.Title
			if index >= 0 {
				text = data.Cell(index, col.ID)
			} else if state.SortColumn == col.ID {
				if state.Descending {
					text += " ↓"
				} else {
					text += " ↑"
				}
			}
			label := ui.Label(cellID+"/label", text).Grow(1).Role("presentation")
			cell := ui.Row(cellID, label).Width(col.Width).Height(40).Label(text).Role("cell").
				BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingLeft: min(16, col.Width/4), AlignItems: ui.BoxCenter})
			if index < 0 {
				label.FontWeight(700)
				cell.Role("columnheader")
				if col.Sortable {
					cell.Cursor("pointer").CornerRadius(12).OnActivate(func() {
						state.Descending = state.SortColumn == col.ID && !state.Descending
						state.SortColumn = col.ID
						if onSort != nil {
							onSort(col.ID, state.Descending)
						}
					})
				}
			}
			cells[i] = cell
		}
		return ui.Row(key, cells...).Gap(0).Role("row")
	}
	head := row(id+"/head", -1).PaintSurface(func(p *ui.Painter, r ui.Rect) {
		p.Line(r.X, r.Y+r.H-.5, r.X+r.W, r.Y+r.H-.5, 1, alpha(rgb(0xffffff), 50))
	})
	rows := []*ui.Element{head}
	clear(seen)
	start := min(state.Offset, count)
	end := start + min(count-start, state.Limit)
	for index := start; index < end; index++ {
		key := data.Key(index)
		if key == "" || seen[key] {
			panic("liquidclass: invalid table row key")
		}
		seen[key] = true
		rows = append(rows, row(id+"/row/"+key, index).FocusGroup("", state.Selected[key]))
	}
	if count == 0 {
		rows = append(rows, ui.Text(id+"/empty", "No data").Height(40))
	}
	table := ui.Column(id, rows...).Role("table").Label("Table, " + strconv.Itoa(count) + " rows").Gap(0)
	return table.CornerRadius(22).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		finish{fill: alpha(rgb(0xffffff), 34), radius: a.Radius, shadow: 4}.draw(p, a.Bounds)
		return true
	}, false)
}

func Collapsible(id, title string, open bool, change func(bool), children ...*ui.Element) *ui.Element {
	return expandableSection(id, title, open, change, nil, children...)
}

func expandableSection(id, title string, open bool, change func(bool), navigate func(ui.KeyEvent) bool, children ...*ui.Element) *ui.Element {
	mark := lucide.ChevronDown()
	if open {
		mark = lucide.Must("chevron-up")
	}
	toggle := func() {
		if change != nil {
			change(!open)
		}
	}
	trigger := ui.Row(id+"/trigger", ui.Label(id+"/label", title).Grow(1).Role("presentation"), ui.Icon(id+"/mark", "", mark, ui.IconOptions{Size: 18, StrokeWidth: 2.5})).
		Role("button").Label(title).Expanded(open).Cursor("pointer").Height(44).CornerRadius(18).
		BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingLeft: 16, PaddingRight: 12, AlignItems: ui.BoxCenter}).
		OnKey(navigate).OnActivate(toggle)
	body := ui.Column(id+"/content", children...).Hidden(!open).
		BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingLeft: 16, PaddingRight: 16, PaddingBottom: 12})
	return displayFrame(ui.Column(id, trigger, body).Gap(0), 18)
}

// Accordion uses a separate frosted surface for each enabled or disabled panel.
func Accordion(id string, items []ui.AccordionItem, open map[string]bool, multiple bool, change func(map[string]bool)) *ui.Element {
	var panels []*ui.Element
	var headers []string
	for _, item := range items {
		if !item.Disabled {
			headers = append(headers, id+"/"+item.ID+"/trigger")
		}
	}
	index := 0
	for _, item := range items {
		i := index
		if !item.Disabled {
			index++
		}
		navigate := func(ev ui.KeyEvent) bool {
			if len(headers) == 0 || ev.RequestFocus == nil {
				return false
			}
			n := len(headers)
			var target int
			switch ev.Key {
			case "Down":
				target = (i + 1) % n
			case "Up":
				target = (i + n - 1) % n
			case "Home":
				target = 0
			case "End":
				target = n - 1
			default:
				return false
			}
			ev.RequestFocus(headers[target])
			return true
		}
		panel := expandableSection(id+"/"+item.ID, item.Title, open[item.ID], func(value bool) {
			if change == nil {
				return
			}
			next := map[string]bool{}
			if multiple {
				for k, v := range open {
					next[k] = v
				}
			}
			next[item.ID] = value
			change(next)
		}, navigate, item.Content)
		panels = append(panels, panel.Disabled(item.Disabled))
	}
	return ui.Column(id, panels...).Gap(8)
}

// Carousel wraps at both ends and disables navigation for a single slide.
func Carousel(id, label string, state *ui.CarouselState, slides []*ui.Element) *ui.Element {
	count := len(slides)
	if state == nil || state.Index < 0 || state.Index >= count {
		panic("liquidclass: invalid carousel state")
	}
	step := func(direction int) func() {
		return func() { state.Index = (state.Index + direction + count) % count }
	}
	previous := IconButton(id+"/previous", "Previous", lucide.Must("chevron-left"), step(-1)).Disabled(count == 1)
	next := IconButton(id+"/next", "Next", lucide.ChevronRight(), step(1)).Disabled(count == 1)
	current := ui.Row(id+"/slide", slides[state.Index]).Grow(1).
		BoxLayout(ui.BoxLayout{Justify: ui.BoxCenter, AlignItems: ui.BoxCenter, FlexBasisZero: true})
	return displayFrame(ui.Row(id, previous, current, next).Padding(12).Gap(16).
		BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter}).Role("group").Label(label).
		Description(strconv.Itoa(state.Index+1)+" / "+strconv.Itoa(count)), 22)
}

func Breadcrumb(id string, items []ui.NavigationItem) *ui.Element {
	return displayFrame(ui.Breadcrumb(id, items).Gap(3).
		BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingLeft: 16, PaddingRight: 16, PaddingTop: 10, PaddingBottom: 10}), 22)
}

// Pagination presents a three-page window centered on the current page.
func Pagination(id string, page, count int, change func(int)) *ui.Element {
	if page < 1 || page > count {
		panic("liquidclass: invalid pagination bounds")
	}
	set := func(n int) func() {
		return func() {
			if change != nil && n != page {
				change(n)
			}
		}
	}
	arrow := func(key, label, icon string, n int, disabled bool) *ui.Element {
		return Frost(ui.IconButton(id+"/"+key, label, lucide.Must(icon), set(n)).
			Size(ui.ControlSmall).Height(34).Width(34).Variant(ui.Ghost).Disabled(disabled))
	}
	items := []*ui.Element{arrow("previous", "Previous", "chevron-left", page-1, page == 1)}
	start := min(max(1, page-1), max(1, count-2))
	for offset := 0; offset < 3 && offset <= count-start; offset++ {
		i := start + offset
		text := strconv.Itoa(i)
		button := ui.Button(id+"/page/"+text, text, set(i)).Variant(ui.Ghost).ButtonPadding(10).
			Height(34).FontSize(13).CornerRadius(17).BoxLayout(ui.BoxLayout{MinWidth: 34})
		if i == page {
			button.Variant(ui.Outline).Description("Current page").FontWeight(600).FocusGroup("", true).AnimateSurface(true).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool { a.Selected = false; return paintFace(p, a, true) }, false)
		}
		if i != page {
			Frost(button)
		}
		items = append(items, button)
	}
	items = append(items, arrow("next", "Next", "chevron-right", page+1, page == count))
	return displayFrame(ui.Row(id, items...).Gap(2).Padding(5).
		BoxLayout(ui.BoxLayout{Justify: ui.BoxCenter, AlignItems: ui.BoxCenter}).
		Role("navigation").Label("Pagination"), 22)
}

// Steps shows an ordered workflow with a zero-based current step.
func Steps(id string, items []string, current int) *ui.Element {
	rows := make([]*ui.Element, len(items))
	for i, label := range items {
		key := id + "/" + strconv.Itoa(i)
		text := strconv.Itoa(i + 1)
		status := "Upcoming"
		if i < current {
			text, status = "✓", "Completed"
		} else if i == current {
			status = "Current step"
		}
		dot := Badge(key+"/number", text).Role("presentation")
		if i <= current {
			dot.Variant(ui.Primary)
		}
		caption := ui.Row(key+"/caption", ui.Label(key+"/label", label).Muted(i > current)).
			BoxLayout(ui.BoxLayout{Justify: ui.BoxCenter})
		rows[i] = ui.Column(key, dot, caption).Gap(6).Role("listitem").Label(label).Description(status).
			BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
	}
	return ui.Row(id, rows...).Gap(14).Role("list").Label("Steps").
		BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, Justify: ui.BoxCenter})
}
