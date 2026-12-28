package ceraui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

// DatePickerState holds the committed value separately from the navigable page.
// An invalid (zero) Value means an empty field.
type DatePickerState struct {
	Value  ui.Date
	Open   bool
	cursor ui.Date
	mode   int
}

type DatePickerOptions struct {
	// Today is supplied by the caller so rendering and navigation never read the wall clock.
	Today, Min, Max                ui.Date
	Chinese, SundayFirst, Required bool
	Placeholder                    string
	Disabled                       func(ui.Date) bool
	OnChange                       func(ui.Date)
}

func dateBounds(d, low, high ui.Date) ui.Date {
	if !low.Valid() {
		low = ui.Date{Year: 1, Month: 1, Day: 1}
	}
	if !high.Valid() {
		high = ui.Date{Year: 9999, Month: 12, Day: 31}
	}
	if d.Time().Before(low.Time()) {
		return low
	}
	if d.Time().After(high.Time()) {
		return high
	}
	return d
}
func (o DatePickerOptions) available(d ui.Date) bool {
	return d.Valid() && dateBounds(d, o.Min, o.Max) == d && (o.Disabled == nil || !o.Disabled(d))
}
func dateTitle(d ui.Date, zh bool) string {
	if zh {
		return fmt.Sprintf("%d年%d月", d.Year, d.Month)
	}
	return d.Time().Format("January 2006")
}
func dateLabel(d ui.Date, zh bool) string {
	if zh {
		return d.Time().Format("2006/01/02")
	}
	return d.Time().Format("01/02/2006")
}
func dateWeekday(d ui.Date, zh, short bool) string {
	name := d.Time().Weekday()
	if zh {
		day := string([]rune("日一二三四五六")[name])
		if short {
			return day
		}
		return "星期" + day
	}
	if short {
		return name.String()[:1]
	}
	return name.String()
}
func dateOffset(d ui.Date, sunday bool) int {
	v := int(d.Time().Weekday())
	if !sunday {
		v = (v + 6) % 7
	}
	return v
}

// dateMove implements shared calendar keyboard movement. In larger units the
// interval is in months, preserving the day as far as the target month allows.
func dateMove(e ui.KeyEvent, d ui.Date, columns, column, interval int) (ui.Date, bool) {
	delta := 0
	switch e.Key {
	case "Left":
		delta = -1
	case "Right":
		delta = 1
	case "Down":
		delta = columns
	case "Up":
		delta = -columns
	case "Home":
		delta = -column
	case "End":
		delta = columns - 1 - column
	case "PageUp", "PageDown":
		page := max(1, interval*12)
		if interval == 0 && e.Shift {
			page = 12
		}
		if e.Key == "PageUp" {
			page = -page
		}
		return d.AddMonths(page), true
	default:
		return d, false
	}
	if interval != 0 {
		return d.AddMonths(delta * interval), true
	}
	return d.AddDays(delta), true
}

func calendarTitle(id, text string, height, size float64, t Theme) *ui.Element {
	return fieldFlex(ui.Canvas(id, text, func(p *ui.Painter, r ui.Rect) { p.CenteredText(r, text, t.Palette().Muted) }).Height(height).FontWeight(600).FontSize(size).Role("columnheader"))
}

func (t Theme) DatePicker(id, label string, s *DatePickerState, o DatePickerOptions) *ui.Element {
	return t.dateField(id, label, s, o, false)
}

func (t Theme) dateField(id, label string, s *DatePickerState, o DatePickerOptions, inline bool) *ui.Element {
	text := o.Placeholder
	if text == "" {
		text = fieldLang(o.Chinese, "Choose date", "选择日期")
	}
	if s.Value.Valid() {
		text = dateLabel(s.Value, o.Chinese)
	}
	open := func() {
		s.cursor = s.Value
		if !s.cursor.Valid() {
			s.cursor = o.Today
		}
		if !s.cursor.Valid() {
			s.cursor = ui.Date{Year: 2000, Month: 1, Day: 1}
		}
		s.cursor = dateBounds(s.cursor, o.Min, o.Max)
		s.mode = 0
		s.Open = true
	}
	if s.Open && !s.cursor.Valid() {
		open()
	}
	caption := ui.Label(id+"/text", text).Height(32).TextColor(t.Palette().Ink)
	if inline {
		caption.FontSize(15).FontWeight(600)
	}
	icon := ui.Canvas(id+"/icon", "", func(p *ui.Painter, r ui.Rect) {
		ink := t.Palette().Ink
		box := ui.Rect{X: r.X + 1.5, Y: r.Y + 3, W: 15, H: 14}
		p.Stroke(box, ink, 3.5, 1.3)
		for _, x := range []float64{6, 12} {
			p.Line(r.X+x, r.Y+1.5, r.X+x, r.Y+5.5, 1.3, ink)
		}
		p.Line(r.X+2, r.Y+7.5, r.X+16, r.Y+7.5, 1.3, ink)
		p.Fill(ui.Rect{X: r.X + 10.4, Y: r.Y + 10.5, W: 2.8, H: 2.8}, ink, 1.4)
	}).Width(18).Height(18).Role("presentation")
	trigger := ui.Row(id+"/trigger", fieldFlex(caption), icon).Gap(6).BoxLayout(fieldBox(16, 16)).Height(46).Role("combobox").Label(label).Description(text).Expanded(s.Open)
	trigger.OnActivate(func() {
		if s.Open {
			s.Open = false
		} else {
			open()
		}
	}).OnKey(func(e ui.KeyEvent) bool {
		if e.Key == "Down" {
			open()
			return true
		}
		return false
	})
	children := []*ui.Element{t.skin(trigger, socket, 18)}
	if s.Open {
		body, focus := t.datePanel(id, s, o, inline)
		if inline {
			children = append(children, body)
		} else {
			pop := ui.Popover(id+"/popup", trigger.ID(), true, func() { s.Open = false }, body).AutoFocus(focus).Label(label).Width(338).Padding(16).OverlayLayout(ui.OverlayLayout{Gap: 8})
			children = append(children, t.skin(pop, floating, 30))
		}
	}
	row := ui.Column(id, children...).Gap(0)
	if inline {
		return row.Gap(12)
	}
	return row.Width(238)
}

func (t Theme) datePanel(id string, s *DatePickerState, o DatePickerOptions, inline bool) (*ui.Element, string) {
	d, zh := s.cursor, o.Chinese
	pal := t.Palette()
	first := ui.Date{Year: d.Year, Month: d.Month, Day: 1}
	start := first.AddDays(-dateOffset(first, o.SundayFirst))
	pageStart := first
	page, count, columns, interval := 1, 42, 7, 0
	title := dateTitle(d, zh)
	cellH, cellW := 37., 33.
	if inline {
		cellH, cellW = 41, 36
	}
	if s.mode != 0 {
		page, count, columns, interval = 12, 12, 3, 1
		cellH, cellW = 63, 44
		if inline {
			cellH = 69
		}
		pageStart.Month = 1
		title = strconv.Itoa(d.Year)
		if s.mode == 2 {
			page = 144
			interval = 12
			pageStart.Year = 1 + ((d.Year-1)/12)*12
			title = fmt.Sprintf("%d – %d", pageStart.Year, pageStart.Year+11)
		}
	}
	jump := func(next ui.Date) { s.cursor = dateBounds(next, o.Min, o.Max) }
	selectDate := func(next ui.Date) {
		s.Open = false
		if next != s.Value {
			s.Value = next
			if o.OnChange != nil {
				o.OnChange(next)
			}
		}
	}
	previous := t.IconButton(id+"/previous", fieldLang(zh, "Previous", "上一页"), lucide.Must("chevron-left"), func() { jump(d.AddMonths(-page)) }, ButtonOptions{Size: Small}).Disabled(dateBounds(pageStart.AddDays(-1), o.Min, o.Max) != pageStart.AddDays(-1))
	next := t.IconButton(id+"/next", fieldLang(zh, "Next", "下一页"), lucide.Must("chevron-right"), func() { jump(d.AddMonths(page)) }, ButtonOptions{Size: Small}).Disabled(dateBounds(pageStart.AddMonths(page), o.Min, o.Max) != pageStart.AddMonths(page))
	titleLabel := ui.Label(id+"/title", title).FontWeight(600).FontSize(16).TextColor(pal.Ink)
	if inline {
		titleLabel.FontSize(17)
	}
	caption := ui.Row(id+"/caption", titleLabel, fieldIcon(id+"/arrow", "chevron-down", 13)).Gap(6).Height(34).BoxLayout(fieldBox(8, 8)).Role("button").Label(title).OnActivate(func() { s.mode = (s.mode + 1) % 3 })
	head := ui.Row(id+"/head", caption, ui.Column(id+"/spacer").Grow(1), previous, next).Height(34).Gap(10)
	var rows []*ui.Element
	if s.mode == 0 {
		headers := make([]*ui.Element, 7)
		for i := range 7 {
			day := start.AddDays(i)
			name := dateWeekday(day, true, true)
			if !zh {
				name = day.Time().Format("Mon")
			}
			headers[i] = calendarTitle(id+"/weekday/"+strconv.Itoa(i), name, 30, 11, t)
		}
		rows = append(rows, ui.Row(id+"/weekdays", headers...).Gap(0))
	}
	focus := id + "/active"
	for row := range count / columns {
		var cells []*ui.Element
		for col := range columns {
			i := row*columns + col
			day := start.AddDays(i)
			text := strconv.Itoa(day.Day)
			disabled := !o.available(day)
			active, selected := day == d, day == s.Value
			if s.mode != 0 {
				begin := pageStart.AddMonths(i * interval)
				day = d.AddMonths((begin.Year - d.Year) * 12)
				if s.mode == 1 {
					day = d.AddMonths(i - int(d.Month) + 1)
				}
				disabled = !begin.Valid() || (o.Max.Valid() && begin.Time().After(o.Max.Time())) || (o.Min.Valid() && !begin.AddMonths(interval).Time().After(o.Min.Time()))
				text = day.Time().Format("Jan")
				if zh {
					text = fmt.Sprintf("%d月", day.Month)
				}
				if s.mode == 2 {
					text = strconv.Itoa(begin.Year)
				}
				active = day == d
				selected = s.Value.Year == day.Year && (s.mode == 2 || s.Value.Month == day.Month)
			}
			cellID := id + "/cell/" + strconv.Itoa(i)
			if active {
				cellID = focus
			}
			name := text
			if s.mode == 0 {
				name = day.String()
			}
			cell := ui.Canvas(cellID, name, nil).Height(cellH).FontSize(14).Role("gridcell").FocusGroup(id+"/grid", active).Checked(selected).Disabled(disabled && !active)
			cell.OnActivate(func() {
				if disabled {
					return
				}
				if s.mode == 0 {
					selectDate(day)
				} else {
					jump(day)
					s.mode--
				}
			}).OnKey(func(e ui.KeyEvent) bool {
				if target, ok := dateMove(e, day, columns, col, interval); ok {
					jump(target)
					e.RequestFocus(focus)
					return true
				}
				return false
			})
			if selected {
				cell.FontWeight(700)
			} else {
				cell.FontWeight(500)
			}
			cell.WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
				r := a.Bounds
				w := min(cellW, r.W)
				if interval != 0 {
					w = .88 * r.W
				}
				box := ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-cellW)/2, W: w, H: cellW}
				fg := pal.Ink
				if interval == 0 && day.Month != d.Month {
					fg = alpha(fg, .56)
				}
				if selected {
					t.paint(p, box, actionFill, 13)
					fg = pal.OnAccent
				} else if a.Hovered && !disabled {
					p.Fill(box, pal.Recess, 13)
				}
				if disabled {
					fg = alpha(fg, .31)
				}
				p.CenteredText(box, text, fg)
				if interval == 0 && day == o.Today {
					p.Fill(ui.Rect{X: r.X + r.W/2 - 2, Y: box.Y + box.H - 6, W: 4, H: 4}, fg, 2)
				}
				return true
			}, false)
			cells = append(cells, fieldFlex(cell))
		}
		rows = append(rows, ui.Row(id+"/week/"+strconv.Itoa(row), cells...).Gap(0).Height(cellH))
	}
	grid := t.skin(ui.Column(id+"/grid", rows...).Padding(7).Gap(0).Role("grid"), socket, 21)
	back := fieldLang(zh, "Clear", "清除")
	if o.Required {
		back = fieldLang(zh, "Back", "返回")
	}
	cancel := t.Button(id+"/clear", back, func() {
		if o.Required {
			s.Open = false
		} else {
			selectDate(ui.Date{})
		}
	}, ButtonOptions{Size: Small, Variant: Ghost}).Disabled(!o.Required && !s.Value.Valid())
	today := t.Button(id+"/today", fieldLang(zh, "Today", "今天"), func() { selectDate(o.Today) }, ButtonOptions{Variant: Primary, Size: Small}).Disabled(!o.available(o.Today))
	foot := t.skin(ui.Row(id+"/footer", fieldFlex(cancel.FontSize(14).FontWeight(600)), fieldFlex(today.FontSize(14))).Gap(6).Padding(4), socket, -1)
	return ui.Column(id+"/panel", head, grid, foot).Gap(12), focus
}

type DateRangeState struct{ Start, End DatePickerState }
type DateRangeOptions struct {
	Today, Min, Max      ui.Date
	Chinese, SundayFirst bool
	OnChange             func(start, end ui.Date)
}

func (t Theme) DateRangePicker(id, label string, s *DateRangeState, o DateRangeOptions) *ui.Element {
	both := DatePickerOptions{Today: o.Today, Min: o.Min, Max: o.Max, Chinese: o.Chinese, SundayFirst: o.SundayFirst, OnChange: func(ui.Date) {
		if o.OnChange != nil {
			o.OnChange(s.Start.Value, s.End.Value)
		}
	}}
	left, right := both, both
	if end := s.End.Value; end.Valid() && (!o.Max.Valid() || end.Time().Before(o.Max.Time())) {
		left.Max = end
	}
	if start := s.Start.Value; start.Valid() && (!o.Min.Valid() || start.Time().After(o.Min.Time())) {
		right.Min = start
	}
	one := func(key, name string, state *DatePickerState, opts DatePickerOptions) *ui.Element {
		return fieldFlex(ui.Column(key+"/field", ui.Label(key+"/label", name).FontSize(12).TextColor(t.Palette().Muted), t.DatePicker(key, name, state, opts).Width(0)).Gap(6))
	}
	body := ui.Row(id+"/range", one(id+"/from", fieldLang(o.Chinese, "Start date", "开始日期"), &s.Start, left), one(id+"/to", fieldLang(o.Chinese, "End date", "结束日期"), &s.End, right)).Gap(12)
	return t.fieldHeading(id, label, body)
}

// CalendarEvent uses a civil date and 24-hour HH:MM time in the application's
// local schedule. It does not infer a location or apply timezone conversions.
type CalendarEvent struct {
	Date                  ui.Date
	Time, Title, Location string
}

type CalendarView string

const (
	Week  CalendarView = "week"
	Month CalendarView = "month"
)

type CalendarState struct {
	Value                 ui.Date
	View                  CalendarView
	SundayFirst, HideDots bool
	Events                []CalendarEvent
	panel                 string
	jump                  DatePickerState
	title, place          *ui.TextBuffer
	at                    TimePickerState
	scroll                ui.ScrollState
}
type CalendarOptions struct {
	Today        ui.Date
	Chinese      bool
	Width        float64
	OnChange     func(ui.Date)
	OnViewChange func(CalendarView)
	// OnAdd transfers responsibility for inserting events to the caller.
	// Without it, submitted events are appended to CalendarState.Events.
	OnAdd func(CalendarEvent)
}

func (t Theme) Calendar(id string, s *CalendarState, o CalendarOptions) *ui.Element {
	if !s.Value.Valid() {
		s.Value = o.Today
	}
	if !s.Value.Valid() {
		panic("ceraui: supply CalendarState.Value or CalendarOptions.Today")
	}
	if s.View == "" {
		s.View = Week
	}
	d, zh := s.Value, o.Chinese
	width := o.Width
	if width <= 0 {
		width = 400
	}
	width = max(240, min(562, width))
	pal := t.Palette()
	unit := width / 100
	buttonSize := max(34, 9*unit)
	month := s.View == Month
	choose := func(next ui.Date) {
		next = dateBounds(next, ui.Date{}, ui.Date{})
		if next == s.Value {
			return
		}
		s.Value = next
		if o.OnChange != nil {
			o.OnChange(next)
		}
	}
	settings := func() { s.panel = "settings"; s.jump = DatePickerState{Value: s.Value} }
	add := func() {
		s.panel = "add"
		s.title = ui.NewTextBuffer("")
		s.title.Limit = 120
		s.place = ui.NewTextBuffer("")
		s.place.Limit = 120
		s.at = TimePickerState{Value: "09:00", Locale: fieldLang(zh, "en", "zh")}
	}
	settingsTitle := fieldLang(zh, "Calendar settings", "日历设置")
	addTitle := fieldLang(zh, "Add event", "添加日程")
	choices := []Choice{{Value: string(Week), Label: fieldLang(zh, "Week", "周")}, {Value: string(Month), Label: fieldLang(zh, "Month", "月")}}
	modes := t.SegmentedControl(id+"/view", choices, string(s.View), func(v string) {
		if s.View != CalendarView(v) {
			s.View = CalendarView(v)
			if o.OnViewChange != nil {
				o.OnViewChange(s.View)
			}
		}
	}).Width(width * .5295)
	prefs := t.IconButton(id+"/settings", settingsTitle, lucide.Must("sliders-horizontal"), settings).Width(buttonSize).Height(buttonSize)
	top := ui.Row(id+"/top", modes, ui.Column(id+"/space").Grow(1), prefs).Gap(0).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
	dayName, stamp := dateWeekday(d, zh, false), dateTitle(d, zh)
	heading := ui.Canvas(id+"/heading", dayName+" "+stamp, func(p *ui.Painter, r ui.Rect) {
		n := min(96., 23.8*unit)
		p.StyledText(r.X, r.Y+r.H/2+.35*n, strconv.Itoa(d.Day), ui.TextSpan{}, n, pal.Ink)
		for i, line := range []string{dayName, stamp} {
			size, weight, dy, c := max(16, 4.15*unit), 600, -2*unit, pal.Ink
			if i == 1 {
				size, weight, dy, c = max(12, 2.9*unit), 500, 3*unit, pal.Muted
			}
			p.WithFont(size, weight, func(q *ui.Painter) { q.Text(r.X+r.W-q.TextWidth(line), r.Y+r.H/2+dy+size*.35, line, c) })
		}
	}).Height(33.2 * unit).OnActivate(settings).Role("button")
	events := make(map[ui.Date][]CalendarEvent)
	for _, event := range s.Events {
		events[event.Date] = append(events[event.Date], event)
	}
	today := events[d]
	slices.SortStableFunc(today, func(a, b CalendarEvent) int { return strings.Compare(a.Time, b.Time) })
	start := d.AddDays(-dateOffset(d, s.SundayFirst))
	cellH := max(32, 11.05*unit)
	rowCount := 1
	topH, bottomH := 5.6*unit, 3.25*unit
	if month {
		first := ui.Date{Year: d.Year, Month: d.Month, Day: 1}
		start = first.AddDays(-dateOffset(first, s.SundayFirst))
		rowCount = (dateOffset(first, s.SundayFirst) + first.AddMonths(1).AddDays(-1).Day + 6) / 7
		topH, bottomH = max(19, 4.65*unit), 1.6*unit
	}
	var days, rows []*ui.Element
	for col := range 7 {
		name := dateWeekday(start.AddDays(col), zh, true)
		days = append(days, calendarTitle(id+"/weekday/"+strconv.Itoa(col), name, topH, max(9, 2*unit), t))
	}
	rows = append(rows, ui.Row(id+"/weekdays", days...).Gap(0))
	for row := range rowCount {
		var cells []*ui.Element
		for col := range 7 {
			day := start.AddDays(row*7 + col)
			active := day == d
			cellID := id + "/day/" + day.String()
			if active {
				cellID = id + "/active"
			}
			dots := min(3, len(events[day]))
			if s.HideDots {
				dots = 0
			}
			label := day.String()
			if n := len(events[day]); n > 0 {
				label += fmt.Sprintf(fieldLang(zh, ", %d events", "，%d 项日程"), n)
			}
			cell := ui.Canvas(cellID, label, nil).Role("gridcell").Height(cellH).FontWeight(600).FontSize(max(13, 3.65*unit)).Disabled(!day.Valid()).FocusGroup(id+"/grid", active)
			if active {
				cell.FontWeight(700)
			}
			cell.OnActivate(func() { choose(day) }).OnKey(func(e ui.KeyEvent) bool {
				if next, ok := dateMove(e, day, 7, col, 0); ok {
					choose(next)
					e.RequestFocus(id + "/active")
					return true
				}
				return false
			}).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
				r := a.Bounds
				fg := pal.Ink
				if active {
					box := ui.Rect{X: r.X + r.W*.13, Y: r.Y + r.H*.09, W: r.W * .74, H: r.H * .86}
					t.paint(p, box, keycap, 3.7*unit)
					fg = pal.AccentInk
				} else if a.Hovered {
					fg = pal.Accent
				}
				if month && day.Month != d.Month {
					fg = alpha(fg, .5)
				}
				p.CenteredText(r, strconv.Itoa(day.Day), fg)
				diameter := max(2.5, .64*unit)
				for j := range dots {
					x := r.X + r.W*.5 + (float64(j)-float64(dots-1)*.5)*(diameter+.65*unit)
					p.Fill(ui.Rect{X: x - diameter*.5, Y: r.Y + r.H*.77, W: diameter, H: diameter}, pal.Accent, diameter*.5)
				}
				return true
			}, false)
			cells = append(cells, fieldFlex(cell))
		}
		rows = append(rows, ui.Row(id+"/week/"+strconv.Itoa(row), cells...).Gap(0).Height(cellH))
	}
	grid := t.skin(ui.Column(id+"/grid", rows...).Gap(0).Role("grid").BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingTop: 1.2 * unit, PaddingBottom: max(0, bottomH-1.2*unit)}), socket, 6*unit)
	var footer []*ui.Element
	eventText := fieldLang(zh, "Nothing planned", "暂无日程")
	if len(today) == 0 {
		footer = append(footer, fieldFlex(ui.Label(id+"/empty", eventText).TextColor(pal.Muted)))
	} else {
		event := today[0]
		info := event.Location
		if len(today) > 1 {
			info = "+" + strconv.Itoa(len(today)-1)
		}
		eventText = event.Time + " " + event.Title + " " + info
		marker := ui.Canvas(id+"/marker", "", func(p *ui.Painter, r ui.Rect) { p.Fill(r, pal.Accent, 2) }).Width(.65 * unit).Height(4 * unit)
		footer = append(footer, marker, ui.Label(id+"/time", event.Time).FontSize(max(10, 2.5*unit)).TextColor(pal.Muted), fieldFlex(ui.Label(id+"/name", event.Title).TextColor(pal.Ink).FontWeight(600)))
		if info != "" {
			footer = append(footer, ui.Text(id+"/location", info).FontSize(12).TextColor(pal.Muted).BoxLayout(ui.BoxLayout{MaxWidth: .16 * width}))
		}
	}
	footH := max(40, 12*unit)
	event := ui.Row(id+"/events", footer...).Gap(2 * unit).Height(footH).Grow(1).BoxLayout(fieldBox(3.5*unit, 3.5*unit)).Role("button").Label(eventText).OnActivate(func() {
		if len(today) == 0 {
			add()
		} else {
			s.panel = "list"
		}
	})
	plus := t.IconButton(id+"/add", addTitle, lucide.Must("plus"), add).Width(footH).Height(footH)
	foot := ui.Row(id+"/footer", t.skin(event, socket, 4*unit), plus).Gap(2.8 * unit)
	body := []*ui.Element{top, heading, grid, ui.Column(id + "/gap").Height(4.25 * unit), foot}
	if s.panel != "" {
		prefix := id + "/dialog"
		closeDialog := func() {
			if s.panel == "settings" && s.jump.Open {
				s.jump.Open = false
				return
			}
			s.panel = ""
		}
		title := settingsTitle
		var content []*ui.Element
		switch s.panel {
		case "settings":
			s.jump.Value = d
			jumpLabel := fieldLang(zh, "Go to date", "跳转到日期")
			picker := t.dateField(prefix+"/date", jumpLabel, &s.jump, DatePickerOptions{Today: o.Today, Chinese: zh, SundayFirst: s.SundayFirst, Required: true, OnChange: choose}, true)
			content = append(content, t.Field(prefix+"/jump", jumpLabel, picker, "", ""))
			if !s.jump.Open {
				prev := t.IconButton(prefix+"/prev", fieldLang(zh, "Previous month", "上月"), lucide.Must("chevron-left"), func() { choose(d.AddMonths(-1)) }).Disabled(!d.AddMonths(-1).Valid())
				now := t.Button(prefix+"/today", fieldLang(zh, "Today", "今天"), func() { choose(o.Today) }).Disabled(!o.Today.Valid())
				next := t.IconButton(prefix+"/next", fieldLang(zh, "Next month", "下月"), lucide.Must("chevron-right"), func() { choose(d.AddMonths(1)) }).Disabled(!d.AddMonths(1).Valid())
				content = append(content, ui.Row(prefix+"/nav", prev, now.Grow(1), next).Gap(12),
					t.Checkbox(prefix+"/sunday", fieldLang(zh, "Start weeks on Sunday", "一周从周日开始"), s.SundayFirst, func(v bool) { s.SundayFirst = v }),
					t.Checkbox(prefix+"/dots", fieldLang(zh, "Show event dots", "显示日程标记"), !s.HideDots, func(v bool) { s.HideDots = !v }),
					t.Button(prefix+"/done", fieldLang(zh, "Done", "完成"), closeDialog, ButtonOptions{Variant: Primary}))
			}
		case "list":
			title = dateLabel(d, zh)
			var list []*ui.Element
			for i, v := range today {
				list = append(list, ui.Label(prefix+"/item/"+strconv.Itoa(i), v.Time+"   "+v.Title+"   "+v.Location).Wrap(true))
			}
			content = append(content, ui.ScrollArea(prefix+"/list", &s.scroll, list...).Height(min(240, 36*float64(len(list)))), t.Button(prefix+"/add", addTitle, add))
		case "add":
			title = addTitle
			submit := func() {
				name := strings.TrimSpace(s.title.String())
				if name == "" {
					return
				}
				entry := CalendarEvent{Date: d, Time: s.at.Value, Title: name, Location: strings.TrimSpace(s.place.String())}
				if o.OnAdd != nil {
					o.OnAdd(entry)
				} else {
					s.Events = append(s.Events, entry)
				}
				closeDialog()
			}
			one := func(key, name string, b *ui.TextBuffer) *ui.Element {
				return t.Field(key+"/field", name, t.Input(key, name, b).Width(0).OnSubmit(submit), "", "")
			}
			content = append(content, ui.Label(prefix+"/day", dateLabel(d, zh)), one(prefix+"/event", fieldLang(zh, "Title", "标题"), s.title),
				ui.Row(prefix+"/time", ui.Label(prefix+"/when", fieldLang(zh, "Time", "时间")).Grow(1), t.TimePicker(prefix+"/at", "Time", &s.at, nil)).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter}),
				one(prefix+"/place", fieldLang(zh, "Location", "地点"), s.place), t.Button(prefix+"/save", addTitle, submit, ButtonOptions{Variant: Primary}).Disabled(strings.TrimSpace(s.title.String()) == ""))
		}
		dialog := t.Dialog(prefix, title, true, closeDialog, content...)
		if s.panel == "add" {
			dialog.AutoFocus(prefix + "/event")
		}
		body = append(body, dialog)
	}
	return t.skin(ui.Column(id, body...).Width(width).Padding(7.3*unit).Gap(0), panel, 9.6*unit)
}
