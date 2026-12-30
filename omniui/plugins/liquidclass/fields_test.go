package liquidclass_test

import (
	"image/color"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	lc "github.com/herlanai/omnigo/omniui/plugins/liquidclass"
)

func TestSearchAndPasswordEdits(t *testing.T) {
	s := newOverlayScene(t, false)
	search, password := ui.NewTextBuffer("Lake"), ui.NewTextBuffer("u😀雪")
	var query string
	var visible, readonly bool
	mount := func() {
		s.mount(
			lc.SearchField("city", "Location", search, func(v string) { query = v }).Width(270),
			lc.PasswordInput("pass", "Password", password, &visible).Width(250).ReadOnly(readonly),
		)
	}
	mount()
	s.render()
	if !s.Focus("city/input") {
		t.Fatal("search editor did not accept focus")
	}
	s.SetComposition("湖")
	s.check(s.Key(ui.KeyEvent{Key: "Enter"}))
	if query != "" {
		t.Fatal("submitted an active composition")
	}
	s.check(s.Key(ui.KeyEvent{Key: "Escape"}))
	if search.String() != "Lake" {
		t.Fatalf("Escape cleared the query during composition: %q", search.String())
	}
	s.key("city/input", "Enter")
	if query != "Lake" {
		t.Fatalf("submitted %q", query)
	}
	s.key("city/input", "Escape")
	mount()
	if _, ok := s.Bounds("city/clear"); ok || search.String() != "" {
		t.Fatal("clear left a stale value or button")
	}
	if !s.Focus("pass/input") {
		t.Fatal("password editor did not accept focus")
	}
	password.Select(0, 3)
	if _, ok := s.CopySelection(); ok {
		t.Fatal("hidden password copied")
	}
	if _, secure := s.NativeTextTraits(); !secure {
		t.Fatal("missing secure keyboard trait")
	}
	if a, ok := s.AccessibilityByID("pass/input"); !ok || a.Value != "•••" {
		t.Fatal("password exposed through accessibility")
	}
	s.key("pass/reveal", "Enter")
	mount()
	if a, ok := s.AccessibilityByID("pass/input"); !ok || !visible || a.Value != password.String() {
		t.Fatal("reveal did not update the mounted editor")
	}
	readonly = true
	mount()
	s.key("pass/reveal", "Enter")
	if !visible {
		t.Fatal("read-only reveal changed")
	}
}

func TestPinFieldAndNumericDraft(t *testing.T) {
	s := newOverlayScene(t, true)
	pin := ui.NewTextBuffer("")
	number := &ui.NumberInputState{Value: 1}
	calls := 0
	disabled := false
	mount := func() {
		s.mount(lc.PinInput("pin", "Code", pin, 4).Disabled(disabled),
			lc.NumberField("qty", "Quantity", number, ui.NumberInputOptions{Min: 0, Max: 2, Step: .5, OnChange: func(float64) { calls++ }}).Disabled(disabled),
			lc.Field("owner", "Owner", lc.Input("owner/name", "Name", ui.NewTextBuffer("")), "Hint", "Required"))
	}
	mount()
	if _, ok := s.Bounds("owner/description"); ok {
		t.Fatal("validation should replace the hint")
	}
	if a, ok := s.AccessibilityByID("owner/name"); !ok || !a.Invalid {
		t.Fatal("input did not expose validation state")
	}
	if !s.Focus("pin") {
		t.Fatal("pin focus")
	}
	s.check(s.Paste("3r５1-428"))
	if pin.String() != "3142" {
		t.Fatalf("invalid pasted digits %q", pin.String())
	}
	s.check(s.Key(ui.KeyEvent{Key: "Z", Command: true}))
	if pin.String() != "" {
		t.Fatal("paste did not undo as one operation")
	}
	s.key("qty/input", "Up")
	mount()
	s.key("qty/increase", "Enter")
	mount()
	if number.Value != 2 || calls != 2 || s.Focus("qty/increase") {
		t.Fatal("upper bound or callback count", number.Value, calls)
	}
	if !s.Focus("qty/input") {
		t.Fatal("numeric draft focus")
	}
	number.Text.Select(0, 1)
	s.check(s.TextInput("-"))
	mount()
	if number.Value != 2 || number.Text.String() != "-" {
		t.Fatal("incomplete numeric draft committed")
	}
	s.key("qty/input", "Escape")
	if number.Text.String() != "2" {
		t.Fatal("draft was not restored")
	}
	disabled = true
	mount()
	if s.Focus("pin") || s.Focus("qty/decrease") {
		t.Fatal("disabled fields accepted focus")
	}
	s.render()
}

func TestPickerFocusAndSelection(t *testing.T) {
	s := newOverlayScene(t, false)
	date := ui.NewDatePickerState(ui.Date{Year: 2028, Month: time.February, Day: 28})
	city := &ui.SelectState{Value: "tokyo"}
	combo := &ui.ComboboxState{}
	colorState := &ui.ColorPickerState{Value: color.NRGBA{R: 80, G: 161, B: 230, A: 255}}
	options := []ui.Option{{ID: "tokyo", Label: "Tokyo"}, {ID: "oslo", Label: "Oslo", Disabled: true}, {ID: "lima", Label: "Lima"}}
	mount := func() {
		s.mount(lc.DatePicker("date", "Date", date, ui.CalendarOptions{}).Width(250),
			lc.Select("city", "Location", city, options).Width(250),
			lc.Combobox("combo", "Search", combo, options, nil).Width(250),
			lc.ColorPicker("color", "Accent", colorState, ui.ColorPickerOptions{}).Width(250))
	}
	mount()
	s.key("date/trigger", "Down")
	mount()
	s.render()
	if s.Focused() != "date/calendar/date/2028-02-28" {
		t.Fatal("calendar focus", s.Focused())
	}
	s.check(s.Key(ui.KeyEvent{Key: "Right"}))
	mount()
	s.check(s.Key(ui.KeyEvent{Key: "Enter"}))
	mount()
	if !date.HasValue || date.Calendar.Value.Day != 29 || date.Open || s.Focused() != "date/trigger" {
		t.Fatal("leap date failed", date.Calendar.Value, s.Focused())
	}
	s.key("city/trigger", "Enter")
	mount()
	if !city.Open || s.Focused() != "city/option/tokyo" {
		t.Fatal("select activation")
	}
	s.check(s.Key(ui.KeyEvent{Key: "Down"}))
	mount()
	s.check(s.Key(ui.KeyEvent{Key: "Enter"}))
	mount()
	if city.Open || city.Value != "lima" {
		t.Fatal("select did not skip disabled entry", city.Value)
	}
	s.key("combo/toggle", "Enter")
	mount()
	if !combo.Open || s.Focused() != "combo/field/input" {
		t.Fatal("combobox activation", s.Focused())
	}
	s.check(s.TextInput("Li"))
	mount()
	s.check(s.Key(ui.KeyEvent{Key: "Enter"}))
	mount()
	if combo.Open || combo.Query.String() != "Lima" || combo.Value != "lima" {
		t.Fatal("combobox selection", combo.Query.String())
	}
	s.key("color/trigger", "Enter")
	mount()
	s.render()
	original := colorState.Value
	r := s.box("color/picker/square")
	s.check(s.Pointer(ui.PointerEvent{Kind: "down", X: r.X + 4, Y: r.Y + 5}))
	if colorState.Value == original {
		t.Fatal("color did not change during drag")
	}
	s.check(s.Pointer(ui.PointerEvent{Kind: "cancel"}))
	if colorState.Value != original {
		t.Fatal("pointer cancellation failed to restore color")
	}
	s.check(s.Key(ui.KeyEvent{Key: "Escape"}))
	mount()
	if colorState.Open || s.Focused() != "color/trigger" {
		t.Fatal("palette dismissal", s.Focused())
	}
}
