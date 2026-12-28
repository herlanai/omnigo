package ceraui

import (
	"slices"
	"strconv"
	"strings"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

// TagsInputState owns both the committed list and the IME-aware draft.
type TagsInputState struct {
	Values []string
	Draft  *ui.TextBuffer
}

func fieldRemove(values []string, value string) []string {
	return slices.DeleteFunc(slices.Clone(values), func(v string) bool { return v == value })
}

func fieldToggle(values []string, value string) []string {
	if slices.Contains(values, value) {
		return fieldRemove(values, value)
	}
	return append(slices.Clone(values), value)
}

func (t Theme) fieldHeading(id, label string, body *ui.Element) *ui.Element {
	if label == "" {
		return ui.Column(id, body).Gap(0)
	}
	return ui.Column(id, ui.Row(id+"/heading", ui.Label(id+"/label", label).TextColor(t.Palette().Ink)).BoxLayout(fieldBox(4, 4)), body).Gap(9).Label(label).Role("group")
}

func (t Theme) TagsInput(id, label string, state *TagsInputState, placeholder string, onChange func([]string)) *ui.Element {
	if state.Draft == nil {
		state.Draft = ui.NewTextBuffer("")
	}
	b := state.Draft
	change := func(next []string) {
		if !slices.Equal(state.Values, next) {
			state.Values = next
			if onChange != nil {
				onChange(slices.Clone(next))
			}
		}
	}
	commit := func() {
		if b.Composition() != "" || b.String() == "" {
			return
		}
		values := slices.Clone(state.Values)
		for _, text := range strings.FieldsFunc(b.String(), func(r rune) bool { return strings.ContainsRune(",，\n\r", r) }) {
			text = strings.TrimSpace(text)
			if text != "" && !slices.Contains(values, text) {
				values = append(values, text)
			}
		}
		b.Set("")
		change(values)
	}
	if placeholder == "" {
		placeholder = "Add tag"
	}
	in := ui.Input(id+"/input", label, b).InputTextInset(4).Height(29).FontWeight(500).Placeholder(placeholder).OnBlur(commit)
	in.OnKey(func(e ui.KeyEvent) bool {
		if b.Composition() != "" {
			return false
		}
		switch e.Key {
		case "Enter", ",", "，":
			commit()
			return true
		case "Backspace":
			if b.String() == "" && len(state.Values) > 0 {
				change(slices.Clone(state.Values[:len(state.Values)-1]))
				return true
			}
		}
		return false
	}).OnTextChange(func(v string) {
		if strings.ContainsAny(v, ",，\n\r") {
			commit()
		}
	}).OnPaste(func(text string) {
		b.Replace(text)
		if strings.ContainsAny(text, ",，\n\r") {
			commit()
		}
	})
	var rows, items []*ui.Element
	flush := func() {
		rows = append(rows, ui.Row(id+"/row/"+strconv.Itoa(len(rows)), items...).Gap(7).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter}))
		items = nil
	}
	for i, tag := range state.Values {
		chip := t.Button(id+"/tag/"+strconv.Itoa(i), tag+"  ×", func() { change(fieldRemove(state.Values, tag)) }, ButtonOptions{Size: Small}).Height(29).ButtonPadding(10).FontSize(13).Label("Remove " + tag)
		items = append(items, chip)
		if len(items) == 3 {
			flush()
		}
	}
	items = append(items, fieldFlex(t.skin(in.FocusRing(false), transparent, 0)))
	flush()
	box := fieldBox(11, 11)
	box.PaddingTop, box.PaddingBottom = 9, 9
	box.AlignItems = ui.BoxStart
	body := ui.Column(id+"/body", rows...).Gap(7).BoxLayout(box).OnActivate(nil).FocusTarget(in.ID())
	return t.fieldHeading(id, label, t.fieldSocket(body, 18))
}

// SelectionListState holds application-owned selection and transient list state.
// Select uses Value, MultiSelect uses Values. Keys (Choice.Value) must be unique.
type SelectionListState struct {
	Value       string
	Values      []string
	Placeholder string
	Chinese     bool
	Open        bool
	scroll      ui.ScrollState
	last        bool
	now, typed  time.Duration
	prefix      string
}

func (t Theme) Select(id, label string, s *SelectionListState, items []Choice, onChange func(string)) *ui.Element {
	return t.selectionList(id, label, s, items, false, func() {
		if onChange != nil {
			onChange(s.Value)
		}
	})
}
func (t Theme) MultiSelect(id, label string, s *SelectionListState, items []Choice, onChange func([]string)) *ui.Element {
	return t.selectionList(id, label, s, items, true, func() {
		if onChange != nil {
			onChange(slices.Clone(s.Values))
		}
	})
}
func fieldChevron(open bool) string {
	if open {
		return "chevron-up"
	}
	return "chevron-down"
}

func (t Theme) selectionList(id, label string, s *SelectionListState, items []Choice, multi bool, notify func()) *ui.Element {
	items = slices.Clone(items)
	active := -1
	var enabled []int
	var names []string
	selected := func(k string) bool {
		if multi {
			return slices.Contains(s.Values, k)
		}
		return s.Value == k
	}
	for i, v := range items {
		if !v.Disabled {
			enabled = append(enabled, i)
		}
		if selected(v.Value) {
			names = append(names, v.Label)
			if active < 0 && !v.Disabled {
				active = i
			}
		}
	}
	if len(enabled) > 0 {
		if active < 0 {
			active = enabled[0]
		}
		if s.last {
			active = enabled[len(enabled)-1]
		}
	}
	text := strings.Join(names, fieldLang(s.Chinese, ", ", "、"))
	if len(names) == 0 {
		text = s.Placeholder
		if text == "" {
			text = fieldLang(s.Chinese, "Select items", "请选择")
		}
	}
	pal := t.Palette()
	children := []*ui.Element{fieldFlex(ui.Label(id+"/value", text).Height(32).TextColor(pal.Ink))}
	if multi && len(names) > 0 {
		count := ui.Canvas(id+"/count", "", func(p *ui.Painter, r ui.Rect) { p.CenteredText(r, strconv.Itoa(len(names)), pal.OnAccent) }).Width(24).Height(24).FontWeight(600).FontSize(12)
		children = append(children, t.skin(count, actionFill, -1))
	}
	open := s.Open && active >= 0
	children = append(children, fieldIcon(id+"/chevron", fieldChevron(open), 16))
	toggle := func(last bool) {
		s.Open = !open
		s.last = last
		s.prefix = ""
	}
	trigger := ui.Row(id+"/trigger", children...).Height(46).BoxLayout(fieldBox(16, 16)).Gap(10).Label(label).Description(text).Role("combobox").Expanded(open).Disabled(active < 0)
	trigger.OnActivate(func() { toggle(false) }).OnKey(func(e ui.KeyEvent) bool {
		if e.Key == "Up" || e.Key == "Down" {
			toggle(e.Key == "Up")
			return true
		}
		return false
	})
	body := []*ui.Element{t.skin(trigger, socket, 18)}
	if open {
		rowID := func(i int) string { return id + "/option/" + strconv.Itoa(i) }
		closeList := func() { s.Open = false }
		rows := make([]*ui.Element, len(items))
		for i, item := range items {
			row := t.fieldOption(rowID(i), item.Label, selected(item.Value), false, func() {
				if multi {
					s.Values = fieldToggle(s.Values, item.Value)
				} else {
					closeList()
					if s.Value == item.Value {
						return
					}
					s.Value = item.Value
				}
				notify()
			}).Disabled(item.Disabled)
			row.FocusGroup(id+"/list", selected(item.Value)).CaptureTab(true).OnKey(func(e ui.KeyEvent) bool {
				n := len(enabled)
				pos := slices.Index(enabled, i)
				switch e.Key {
				case "Tab":
					closeList()
					return true
				case "Down":
					pos = (pos + 1) % n
				case "Up":
					pos = (pos + n - 1) % n
				case "Home":
					pos = 0
				case "End":
					pos = n - 1
				default:
					if len([]rune(e.Key)) != 1 || e.Alt || e.Ctrl || e.Command {
						return false
					}
					ch := strings.ToLower(e.Key)
					if s.now-s.typed > 650*time.Millisecond || s.prefix == ch {
						s.prefix = ""
					}
					s.typed = s.now
					if s.prefix == "" {
						pos = (pos + 1) % n
					}
					s.prefix += ch
					for step := range n {
						j := (pos + step) % n
						if strings.HasPrefix(strings.ToLower(items[enabled[j]].Label), s.prefix) {
							e.RequestFocus(rowID(enabled[j]))
							break
						}
					}
					return true
				}
				e.RequestFocus(rowID(enabled[pos]))
				return true
			})
			rows[i] = row
		}
		pop := t.fieldMenu(id, trigger.ID(), rows, &s.scroll, closeList).AutoFocus(rowID(active))
		pop.ObserveFrame(func(now time.Duration, _, _ bool) { s.now = now })
		body = append(body, pop)
	}
	if multi {
		return t.fieldHeading(id, label, ui.Column(id+"/control", body...).Gap(0))
	}
	return ui.Column(id, body...).Gap(0).Width(238)
}

func (t Theme) fieldOption(id, name string, checked, active bool, choose func()) *ui.Element {
	children := []*ui.Element{fieldFlex(ui.Label(id+"/name", name).Height(32).TextColor(t.Palette().Ink))}
	if checked {
		children = append(children, fieldIcon(id+"/check", "check", 16))
	}
	row := ui.Row(id, children...).Gap(8).Height(41).BoxLayout(fieldBox(12, 12)).Role("option").Label(name).Checked(checked).OnActivate(choose)
	return row.WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		if !a.Disabled && (active || a.Focused || a.Hovered) {
			t.paint(p, a.Bounds, tinyInset, 16)
		}
		return true
	}, false)
}

func (t Theme) fieldMenu(id, anchor string, rows []*ui.Element, state *ui.ScrollState, closeList func()) *ui.Element {
	list := ui.ScrollArea(id+"/scroll", state, rows...).Height(min(268, 41*float64(len(rows)))).Gap(0).Padding(0).OverlayScrollbars(true)
	pop := ui.Popover(id+"/popup", anchor, true, closeList, list).Role("listbox").Padding(6).Width(238).OverlayLayout(ui.OverlayLayout{Gap: 8})
	return t.skin(pop, floating, 22)
}

type ComboboxState struct {
	Query  *ui.TextBuffer
	Open   bool
	active int
	all    bool
	scroll ui.ScrollState
}

// Combobox allows free text. The popup keeps focus on the real text field so
// suggestions only see committed text, and Escape first cancels IME preedit.
func (t Theme) Combobox(id, label string, s *ComboboxState, items []string, opts ...InputOptions) *ui.Element {
	if s.Query == nil {
		s.Query = ui.NewTextBuffer("")
		s.active = -1
	}
	o := fieldOpts(opts)
	b := s.Query
	query := strings.ToLower(strings.TrimSpace(b.String()))
	var matches []string
	for _, v := range items {
		if s.all || strings.Contains(strings.ToLower(v), query) {
			matches = append(matches, v)
		}
	}
	open := s.Open && len(matches) > 0
	closeList := func() { s.Open = false; s.active = -1 }
	show := func() { s.Open = true; s.active = slices.Index(items, b.String()); s.all = true }
	notify := func(v string) {
		if o.OnChange != nil {
			o.OnChange(v)
		}
	}
	choose := func(v string) { b.Set(v); closeList(); notify(v) }
	in := ui.Input(id+"/input", label, b).FontWeight(500).Height(46).InputTextInset(0).Placeholder(o.Placeholder).Role("combobox").Expanded(open)
	in.OnTextChange(func(v string) { s.Open = true; s.active = -1; s.all = false; s.scroll.Y = 0; notify(v) }).OnActivate(func() {
		if !open {
			show()
		}
	}).CaptureTab(true).OnKey(func(e ui.KeyEvent) bool {
		if b.Composition() != "" || e.Command || e.Ctrl {
			return false
		}
		if o.OnKey != nil && o.OnKey(e) {
			return true
		}
		switch e.Key {
		case "Tab":
			if open {
				closeList()
				return true
			}
		case "Down", "Up":
			if !open {
				show()
				if s.active < 0 {
					s.active = 0
					if e.Key == "Up" {
						s.active = len(items) - 1
					}
				}
				return true
			}
			if e.Key == "Down" {
				s.active = (s.active + 1) % len(matches)
			} else {
				s.active = (max(s.active, 0) + len(matches) - 1) % len(matches)
			}
			return true
		case "Enter":
			if open && s.active >= 0 && s.active < len(matches) {
				choose(matches[s.active])
				return true
			}
		}
		return false
	})
	toggle := t.IconButton(id+"/toggle", "Toggle suggestions", lucide.Must(fieldChevron(open)), func() {
		if open {
			closeList()
		} else {
			show()
		}
	}, ButtonOptions{Size: Small, Variant: Ghost})
	row := ui.Row(id+"/control", fieldFlex(t.skin(in.FocusRing(false), transparent, 0)), toggle).Height(46).Gap(9).BoxLayout(fieldBox(16, 6)).OnActivate(nil).FocusTarget(in.ID())
	children := []*ui.Element{t.fieldSocket(row, 18)}
	if open {
		rows := make([]*ui.Element, len(matches))
		for i, v := range matches {
			rows[i] = t.fieldOption(id+"/option/"+strconv.Itoa(i), v, v == b.String(), s.active == i, func() { choose(v) })
		}
		pop := t.fieldMenu(id, in.ID(), rows, &s.scroll, closeList).AutoFocus(in.ID()).AllowAnchorFocus(true)
		if s.active >= 0 && s.active < len(rows) {
			pop.RevealChild(rows[s.active].ID())
		}
		children = append(children, pop)
	}
	return ui.Column(id, children...).Gap(0).Width(238)
}

type TransferState struct {
	Values, Pending []string
	Chinese         bool
	scroll          [2]ui.ScrollState
}

func (t Theme) Transfer(id, label string, s *TransferState, items []Choice, onChange func([]string)) *ui.Element {
	pal := t.Palette()
	var sides, actions [2]*ui.Element
	for side := range 2 {
		prefix := id + "/" + strconv.Itoa(side)
		var rows []*ui.Element
		var enabled []string
		var batch []string
		for i, item := range items {
			if slices.Contains(s.Values, item.Value) != (side == 1) {
				continue
			}
			marked := slices.Contains(s.Pending, item.Value)
			if !item.Disabled && marked {
				batch = append(batch, item.Value)
			}
			e := t.Checkbox(prefix+"/item/"+strconv.Itoa(i), item.Label, marked, func(bool) { s.Pending = fieldToggle(s.Pending, item.Value) }, Small).Disabled(item.Disabled).Height(34).FontSize(13)
			if !item.Disabled {
				index := len(enabled)
				enabled = append(enabled, e.ID())
				e.OnKey(func(ev ui.KeyEvent) bool {
					at := index
					switch ev.Key {
					case "Down":
						at = (at + 1) % len(enabled)
					case "Up":
						at = (at + len(enabled) - 1) % len(enabled)
					case "Home":
						at = 0
					case "End":
						at = len(enabled) - 1
					default:
						return false
					}
					ev.RequestFocus(enabled[at])
					return true
				})
			}
			rows = append(rows, e)
		}
		name := fieldLang(s.Chinese, "Available", "可选")
		icon, action := "arrow-right", fieldLang(s.Chinese, "Move to selected", "移入已选")
		if side == 1 {
			name = fieldLang(s.Chinese, "Selected", "已选")
			icon, action = "arrow-left", fieldLang(s.Chinese, "Move to available", "移回可选")
		}
		title := ui.Row(prefix+"/title", fieldFlex(ui.Label(prefix+"/label", name).FontSize(12).TextColor(pal.Muted)), ui.Label(prefix+"/count", strconv.Itoa(len(rows))).FontSize(12).TextColor(pal.Muted)).Height(25)
		if len(rows) == 0 {
			rows = append(rows, ui.Text(prefix+"/empty", fieldLang(s.Chinese, "Empty", "暂无内容")).Muted(true).Height(34))
		}
		view := ui.ScrollArea(prefix+"/scroll", &s.scroll[side], rows...).Height(136).Gap(0).Padding(0).OverlayScrollbars(true)
		col := ui.Column(prefix, title, ui.Separator(prefix+"/line"), view).Padding(12).Gap(5)
		sides[side] = fieldFlex(t.skin(col, socket, 18))
		actions[side] = t.IconButton(prefix+"/move", action, lucide.Must(icon), func() {
			for _, key := range batch {
				s.Pending = fieldRemove(s.Pending, key)
				if side == 0 {
					s.Values = append(s.Values, key)
				} else {
					s.Values = fieldRemove(s.Values, key)
				}
			}
			if onChange != nil {
				onChange(slices.Clone(s.Values))
			}
		}, ButtonOptions{Size: Small}).Disabled(len(batch) == 0)
	}
	center := ui.Column(id+"/actions", actions[:]...).Gap(12).Width(34)
	body := ui.Row(id+"/body", sides[0], center, sides[1]).Gap(12).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
	return t.fieldHeading(id, label, body)
}
