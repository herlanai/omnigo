package main

import (
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
	lc "github.com/herlanai/omnigo/omniui/plugins/liquidclass"
)

type displayDemo struct {
	buffers                    map[string]*ui.TextBuffer
	visible, removed, expanded bool
	number, trailing           ui.NumberInputState
	time                       ui.TimeInputState
	tokens                     ui.TokenFieldState
	color                      ui.ColorPickerState
	date                       *ui.DatePickerState
	selectCity                 ui.SelectState
	combo                      ui.ComboboxState
	scroll                     ui.ScrollState
	slide                      ui.CarouselState
	table                      ui.TableState
	weather                    displayWeather
	accordion                  map[string]bool
	page, quantity             int
	location, search           string
}

type weatherRow struct {
	name string
	high int
}

type displayWeather []weatherRow

func (w displayWeather) Len() int           { return len(w) }
func (w displayWeather) Key(row int) string { return w[row].name }
func (w displayWeather) Cell(row int, column string) string {
	if column == "city" {
		return w[row].name
	}
	return strconv.Itoa(w[row].high) + "°C"
}

func (d *displayDemo) init() {
	d.buffers = make(map[string]*ui.TextBuffer)
	d.number.Value, d.trailing.Value = 3, 5
	d.time.Value = time.Date(2026, 9, 18, 10, 32, 0, 0, time.UTC)
	d.tokens.Tokens = []string{"Kyoto", "Paris"}
	d.color.Value = color.NRGBA{R: 86, G: 186, B: 255, A: 255}
	day := ui.Date{Year: 2026, Month: time.September, Day: 18}
	d.date = ui.NewDatePickerState(day)
	d.date.Calendar.Value = day
	d.date.HasValue = true
	d.selectCity.Value = "Kyoto"
	d.table.Limit = 5
	d.weather = displayWeather{{"Athens", 28}, {"London", 17}}
	d.page, d.quantity = 2, 3
	d.location = "Preview"
}

func (d *displayDemo) view(name string) *ui.Element {
	if d.buffers == nil {
		d.init()
	}
	id := "display/" + name
	buffer := func(text string) *ui.TextBuffer {
		if d.buffers[name] == nil {
			d.buffers[name] = ui.NewTextBuffer(text)
		}
		return d.buffers[name]
	}
	cities := func(labels ...string) []ui.Option {
		opts := make([]ui.Option, len(labels))
		for i, city := range labels {
			opts[i] = ui.Option{ID: city, Label: city}
		}
		return opts
	}
	switch name {
	case "Input":
		mail := ui.Icon(id+"/mail", "", lucide.Must("mail"), ui.IconOptions{Size: 18})
		return lc.InputGroup(id, mail, lc.Input(id+"/input", "Email", buffer("")).Placeholder("Email address"), nil).Width(238)
	case "Textarea":
		return lc.Textarea(id, "Message", buffer("")).Placeholder("Write a message…").Width(238).Height(83)
	case "Field":
		text := buffer("")
		err := ""
		if strings.Contains(text.String(), " ") {
			err = "Choose a name without spaces."
		}
		return lc.Field(id, "Username", lc.Input(id+"/input", "Username", text).Placeholder("@liquid"), "Choose a public name.", err).Width(238)
	case "SearchInput":
		return lc.SearchInput(id, "Search", buffer("")).Width(270)
	case "SearchField":
		search := lc.SearchField(id, "Search", buffer(""), func(v string) { d.search = v })
		return ui.Column(id+"/demo", search, ui.Text(id+"/result", d.search).Hidden(d.search == "")).Width(270)
	case "PasswordInput":
		return lc.PasswordInput(id, "Password", buffer(""), &d.visible).Width(238)
	case "PinInput":
		return lc.PinInput(id, "Verification code", buffer("28"), 4)
	case "NumberField":
		return lc.NumberField(id, "Quantity", &d.number, ui.NumberInputOptions{Min: 1, Max: 20, Step: 1})
	case "NumberInput":
		return lc.NumberInput(id, "Quantity", &d.trailing, ui.NumberInputOptions{Min: 1, Max: 20, Step: 1}).Width(210)
	case "TimeInput":
		return lc.TimeInput(id, "Departure", &d.time, ui.TimeInputOptions{TwelveHour: true})
	case "TokenField":
		return lc.TokenField(id, "Destinations", &d.tokens, ui.TokenFieldOptions{Suggestions: []string{"Seoul", "Lisbon", "Seattle"}, MaxTokens: 4}).Width(346)
	case "Stepper":
		return lc.Stepper(id, "Seats", float64(d.quantity), 1, 9, 1, func(n float64) { d.quantity = int(n) }).Width(168)
	case "ColorPicker":
		width := 126.
		if d.color.Value.A != 255 {
			width = 146
		}
		return lc.ColorPicker(id, "Accent", &d.color, ui.ColorPickerOptions{}).Width(width)
	case "DatePicker":
		return lc.DatePicker(id, "Departure", d.date, ui.CalendarOptions{}).Width(238)
	case "Select":
		return lc.Select(id, "Location", &d.selectCity, cities("Paris", "Kyoto", "Seattle")).Width(238)
	case "Combobox":
		return lc.Combobox(id, "City", &d.combo, cities("Amsterdam", "Barcelona", "Bangkok", "London", "Lisbon"), nil).Width(238)
	case "Avatar":
		return lc.Avatar(id, "River Hayes", nil).Width(72).Height(72)
	case "AvatarGroup":
		return lc.AvatarGroup(id, 3, ui.AvatarMember{Name: "Ava"}, ui.AvatarMember{Name: "Lea"}, ui.AvatarMember{Name: "Leo"}, ui.AvatarMember{Name: "Kai"}, ui.AvatarMember{Name: "Bo"})
	case "Badge":
		return lc.Badge(id, "★  Featured").Width(100)
	case "Chip":
		if d.removed {
			return lc.Button(id+"/add", "Add tag", func() { d.removed = false }).Size(ui.ControlSmall)
		}
		return lc.Chip(id, "Design", func() { d.removed = true })
	case "Kbd":
		return ui.Row(id+"/row", lc.Kbd(id, "⌘"), lc.Kbd(id+"/shift", "↑"), lc.Kbd(id+"/letter", "K")).Gap(6)
	case "Separator":
		return ui.Row(id+"/row", ui.Label(id+"/left", "Design"), lc.Separator(id, true), ui.Label(id+"/right", "Code")).Gap(12).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
	case "AspectRatio":
		return lc.AspectRatio(id, 16./9., ui.Row(id+"/center", ui.Label(id+"/text", "16 : 9")).BoxLayout(ui.BoxLayout{Justify: ui.BoxCenter})).Width(185)
	case "ScrollArea":
		var rows []*ui.Element
		for _, city := range []string{"Paris", "Tokyo", "Seattle", "Montreal", "Seoul", "London", "Milan"} {
			rows = append(rows, ui.Label(id+"/"+city, city).Height(20))
		}
		return lc.ScrollArea(id, &d.scroll, rows...).Label("Cities").Height(134).Width(190)
	case "Accordion":
		items := []ui.AccordionItem{
			{ID: "platform", Title: "Platform", Content: ui.Text(id+"/platform/text", "Native Go controls.")},
			{ID: "styling", Title: "Styling", Content: ui.Text(id+"/styling/text", "Frosted glass.")},
		}
		return lc.Accordion(id, items, d.accordion, false, func(v map[string]bool) { d.accordion = v }).Width(235)
	case "Collapsible":
		return lc.Collapsible(id, "Details", d.expanded, func(v bool) { d.expanded = v }, ui.Text(id+"/detail", "Built with OmniGo.")).Width(210)
	case "Table":
		columns := []ui.TableColumn{{ID: "city", Title: "City", Width: 81, Sortable: true}, {ID: "high", Title: "High", Width: 65, Sortable: true}}
		return lc.Table(id, &d.table, columns, d.weather, func(key string, desc bool) {
			slices.SortStableFunc(d.weather, func(a, b weatherRow) int {
				delta := strings.Compare(a.name, b.name)
				if key == "high" {
					delta = a.high - b.high
				}
				if desc {
					return -delta
				}
				return delta
			})
		}).Width(146).Label("Weather")
	case "Carousel":
		return lc.Carousel(id, "Destinations", &d.slide, []*ui.Element{
			ui.Label(id+"/oslo", "Oslo"), ui.Label(id+"/hanoi", "Hanoi"), ui.Label(id+"/berlin", "Berlin"),
		}).Width(186)
	case "Breadcrumb":
		path := []string{"Library", "Button", "Preview"}
		var links []ui.NavigationItem
		for _, part := range path {
			links = append(links, ui.NavigationItem{ID: part, Label: part, Action: func() { d.location = part }})
			if d.location == part {
				break
			}
		}
		return ui.Column(id+"/demo", lc.Breadcrumb(id, links), lc.Button(id+"/reset", "Back to preview", func() { d.location = "Preview" }).Size(ui.ControlSmall).Hidden(d.location == "Preview")).Gap(12).Width(224)
	case "Pagination":
		return lc.Pagination(id, d.page, 9, func(n int) { d.page = n })
	case "Steps":
		return lc.Steps(id, []string{"Account", "Details", "Review"}, 1)
	case "Alert":
		return lc.Alert(id, "Update complete", "All files are up to date.").Width(192)
	case "Empty":
		return lc.Empty(id, "No messages", "Your inbox is clear.").Width(170)
	case "Progress":
		return lc.Progress(id, "Upload", .68).Width(220)
	case "ProgressRing":
		return lc.ProgressRing(id, "Storage", .72)
	case "Spinner":
		return lc.Spinner(id, "Loading").Width(35).Height(35)
	case "Skeleton":
		return ui.Column(id+"/demo", lc.Skeleton(id, 170, 14), lc.Skeleton(id+"/subtitle", 110, 14)).Gap(10)
	}
	return nil
}
