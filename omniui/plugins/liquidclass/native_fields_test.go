package liquidclass_test

import (
	"image/color"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	lc "github.com/herlanai/omnigo/omniui/plugins/liquidclass"
)

func TestNativeFieldDraftsAndGrouping(t *testing.T) {
	s := newOverlayScene(t, false)
	decimal := &ui.DecimalInputState{Value: "9007199254740992.00"}
	editable := &ui.EditableTextState{Value: "draft.txt"}
	details := ui.NewTextBuffer("Notes")
	otp := ui.NewTextBuffer("")
	mount := func() {
		s.mount(lc.Form("form",
			lc.DecimalInput("price", "Price", decimal, ui.DecimalInputOptions{Step: ".01", Max: "9007199254740992.01"}),
			lc.EditableText("doc", "Document", editable, nil),
			lc.InputGroup("details", ui.Label("prefix", "Details"), lc.Textarea("body", "Body", details), nil),
			lc.InputOTP("pin", "Code", otp, 4), lc.KbdGroup("keys", "Ctrl", "K"),
			lc.Meter("meter", "Capacity", 4, 0, 8),
		).Width(370))
	}
	mount()
	if s.box("details").H < s.box("body").H || s.box("body").H < 96 {
		t.Fatal("text area height lost inside group")
	}
	s.key("price/input", "Up")
	mount()
	if decimal.Value != "9007199254740992.01" || s.Focus("price/increase") {
		t.Fatal("decimal precision or bound", decimal.Value)
	}
	s.key("doc/input", "F2")
	mount()
	s.check(s.TextInput("新稿"))
	s.check(s.Key(ui.KeyEvent{Key: "Enter"}))
	mount()
	if editable.Value != "新稿.txt" || editable.Editing {
		t.Fatal("rename should preserve file extension", editable.Value)
	}
	if !s.Focus("pin") {
		t.Fatal("no code focus")
	}
	s.check(s.Paste("x4-2"))
	if otp.String() != "42" {
		t.Fatal("filtered paste", otp.String())
	}
	s.render()
}

func TestNativeFieldCalendarAndWells(t *testing.T) {
	s := newOverlayScene(t, true)
	initial := time.Date(2028, time.February, 20, 12, 30, 0, 0, time.FixedZone("Desk", 8*3600))
	date := &ui.DateInputState{Value: initial}
	well := &ui.ColorPickerState{Value: color.NRGBA{R: 100, B: 225, A: 255}}
	grid := ui.NewCalendarState(ui.DateOf(initial))
	mount := func() {
		s.mount(lc.DateInput("date", "Day", date, ui.DateInputOptions{}).Width(236),
			lc.ColorWell("well", "Color", well, ui.ColorPickerOptions{}).Width(198),
			lc.Calendar("cal", grid, ui.CalendarOptions{}))
	}
	mount()
	s.key("date/trigger", "Enter")
	mount()
	s.key("date/calendar/date/2028-02-29", "Enter")
	mount()
	if date.Open || date.Value.Day() != 29 || date.Value.Hour() != 12 || date.Value.Minute() != 30 || date.Value.Location() != initial.Location() {
		t.Fatal("date edit changed local time", date.Value)
	}
	s.key("well/trigger", "Enter")
	mount()
	s.key("well/picker/swatch/0", "Enter")
	mount()
	if well.Value != (color.NRGBA{A: 255}) {
		t.Fatal("swatch not applied", well.Value)
	}
	s.check(s.Key(ui.KeyEvent{Key: "Escape"}))
	mount()
	s.key("cal/date/2028-02-20", "PageDown")
	mount()
	s.check(s.Key(ui.KeyEvent{Key: "Enter"}))
	if grid.Value.Month != time.March || grid.Value.Day != 20 {
		t.Fatal("calendar page navigation", grid.Value)
	}
	s.render()
}

func TestNativeSelectionAndAggregateCheckbox(t *testing.T) {
	s := newOverlayScene(t, false)
	selected := map[string]bool{"a": true}
	options := []ui.Option{{ID: "a", Label: "Apple"}, {ID: "b", Label: "Banana", Disabled: true}, {ID: "c", Label: "Cherry"}}
	choice := &ui.SelectState{Value: "a"}
	mount := func() {
		s.mount(lc.CheckboxGroup("fruit", "All", selected, options, func(m map[string]bool) { selected = m }).Width(240),
			lc.NativeSelect("favorite", "Favorite", choice, options).Width(240))
	}
	mount()
	if a, ok := s.AccessibilityByID("fruit/all"); !ok || !a.Mixed {
		t.Fatal("missing mixed selection")
	}
	s.key("fruit/all", "Enter")
	mount()
	if !selected["a"] || selected["b"] || !selected["c"] {
		t.Fatal("disabled option changed", selected)
	}
	s.SetNativeSelectPresenter(func(items []ui.MenuItem, x, y float64) bool {
		r := s.box("favorite/trigger")
		if x != r.X || y != r.Y+r.H || len(items) != 3 || !items[1].Disabled {
			t.Fatal("incorrect menu geometry or options")
		}
		items[2].Action()
		return true
	})
	s.key("favorite/trigger", "Down")
	if choice.Value != "c" || choice.Open {
		t.Fatal("presenter selection", choice.Value)
	}
	s.SetNativeSelectPresenter(nil)
	mount()
	s.key("favorite/trigger", "Enter")
	mount()
	if !choice.Open || s.Focused() != "favorite/option/c" {
		t.Fatal("missing Go fallback", s.Focused())
	}
	s.render()
}

func TestShortcutAndSplitButton(t *testing.T) {
	s := newOverlayScene(t, true)
	record := &ui.ShortcutRecorderState{}
	menu := &ui.MenuState{}
	actions := 0
	disabled := false
	mount := func() {
		s.mount(lc.ShortcutRecorder("shortcut", "Quick action", record).Width(270).Disabled(disabled),
			lc.SplitButton("save", "Save", func() { t.Fatal("disabled main action fired") }, menu,
				[]ui.MenuItem{{ID: "copy", Label: "Save copy", Action: func() { actions++ }}},
				ui.SplitButtonOptions{ActionDisabled: true, Variant: ui.Primary}).Width(126))
	}
	mount()
	s.key("shortcut", "Enter")
	mount()
	s.check(s.Key(ui.KeyEvent{Key: "k", Ctrl: true}))
	mount()
	if record.Recording() || record.Shortcut.Accelerator() != "Ctrl+K" {
		t.Fatal("invalid recorded shortcut", record.Shortcut)
	}
	s.key("shortcut", "Enter")
	disabled = true
	mount()
	if record.Recording() {
		t.Fatal("disabled recorder held keyboard capture")
	}
	if s.Focus("save/action") {
		t.Fatal("disabled action accepted focus")
	}
	s.key("save/menu", "Down")
	mount()
	if s.Focused() != "save/item/copy" {
		t.Fatal("split action menu failed to open", s.Focused())
	}
	s.render()
	s.check(s.Key(ui.KeyEvent{Key: "Enter"}))
	mount()
	if menu.Open || actions != 1 || s.Focused() != "save/menu" {
		t.Fatal("split action did not restore focus", actions, s.Focused())
	}
}
