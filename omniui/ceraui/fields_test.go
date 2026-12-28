package ceraui

import (
	"image/color"
	"slices"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

type fieldHarness struct {
	*testing.T
	*ui.Surface
	view func() *ui.Element
}

func fieldTest(t *testing.T, theme Theme, view func() *ui.Element) fieldHarness {
	t.Helper()
	s, err := ui.NewSurface(560, 740, theme.Base())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	h := fieldHarness{t, s, view}
	h.mount()
	return h
}
func (h fieldHarness) mount() {
	h.Helper()
	if err := h.Mount(ui.Column("fields-root", h.view()).Padding(24)); err != nil {
		h.Fatal(err)
	}
}
func (h fieldHarness) key(k string) {
	h.Helper()
	if err := h.Key(ui.KeyEvent{Key: k}); err != nil {
		h.Fatal(err)
	}
	h.mount()
}
func (h fieldHarness) click(id string) {
	h.Helper()
	r, ok := h.VisibleBounds(id)
	if !ok || r.W <= 0 || r.H <= 0 {
		h.Fatalf("invisible %q %+v", id, r)
	}
	for _, kind := range []string{"down", "up"} {
		if err := h.Pointer(ui.PointerEvent{Kind: kind, X: r.X + r.W/2, Y: r.Y + r.H/2}); err != nil {
			h.Fatal(err)
		}
	}
	h.mount()
}
func (h fieldHarness) render() {
	h.Helper()
	if err := h.Advance(time.Second); err != nil {
		h.Fatal(err)
	}
	if _, err := h.Render(); err != nil {
		h.Fatal(err)
	}
}

func TestFieldsEditingAndVisibility(t *testing.T) {
	th := Theme{}
	b := ui.NewTextBuffer("秘密")
	visible := false
	h := fieldTest(t, th, func() *ui.Element { return th.PasswordInput("pass", "Password", b, &visible) })
	if !h.Focus("pass") || h.Focused() != "pass/input" {
		t.Fatal("composite did not forward focus", h.Focused())
	}
	b.Select(0, 2)
	if _, allowed := h.CopySelection(); allowed {
		t.Fatal("copied masked text")
	}
	h.click("pass/visibility")
	if !visible || !h.Focus("pass/input") {
		t.Fatal("reveal")
	}
	b.Select(0, 2)
	if value, allowed := h.CopySelection(); !allowed || value != "秘密" {
		t.Fatal("reveal clipboard", value)
	}
	h.SetComposition("预编辑")
	h.key("Escape")
	if b.String() != "秘密" || b.Composition() != "" {
		t.Fatal("preedit escaped into committed text")
	}
	h.view = func() *ui.Element { return th.SearchInput("search", "Search", b).ReadOnly(true) }
	h.mount()
	h.click("search/clear")
	if b.String() != "秘密" {
		t.Fatal("cleared read-only text")
	}
	h.view = func() *ui.Element { return th.SearchInput("search", "Search", b) }
	h.mount()
	h.click("search/clear")
	if b.String() != "" {
		t.Fatal("search did not clear")
	}
	b = ui.NewTextBuffer("")
	h.view = func() *ui.Element { return th.PinInput("pin", "Code", b, 4) }
	h.mount()
	h.Focus("pin")
	if err := h.Paste("12a345"); err != nil || b.String() != "1234" {
		t.Fatal("PIN filter", err, b.String())
	}
	h.render()
}

func TestFieldsNumberTagsAndTransfer(t *testing.T) {
	th := Theme{Dark: true, Glaze: Celadon}
	n := &NumberFieldState{Value: .2}
	h := fieldTest(t, th, func() *ui.Element {
		return th.NumberField("num", "number", n, NumberFieldOptions{Min: .1, Max: .3, Step: .1})
	})
	h.click("num/increase")
	h.click("num/increase")
	if n.Value != .3 {
		t.Fatal(n.Value)
	}
	h.Focus("num/input")
	h.key("Down")
	if n.Value != .2 {
		t.Fatal(n.Value)
	}
	n.draft.Select(0, 3)
	if err := h.TextInput("5"); err != nil {
		t.Fatal(err)
	}
	h.key("Enter")
	if n.Value != .3 || n.draft.String() != "0.3" {
		t.Fatal("clamp", n.Value, n.draft.String())
	}
	state := &TagsInputState{}
	h.view = func() *ui.Element {
		return th.TagsInput("tags", "Tags", state, "Add", func(v []string) {
			if len(v) > 0 {
				v[0] = "mutated"
			}
		})
	}
	h.mount()
	h.Focus("tags/input")
	if err := h.Paste("青瓷, 青瓷， 细瓷\n茶盏"); err != nil {
		t.Fatal(err)
	}
	h.mount()
	h.key("Backspace")
	if !slices.Equal(state.Values, []string{"青瓷", "细瓷"}) || state.Draft.String() != "" {
		t.Fatal(state.Values, state.Draft.String())
	}
	h.click("tags/tag/1")
	if !slices.Equal(state.Values, []string{"青瓷"}) {
		t.Fatal(state.Values)
	}
	items := []Choice{{Value: "a", Label: "Tea"}, {Value: "b", Label: "Cup", Disabled: true}}
	x := &TransferState{}
	h.view = func() *ui.Element { return th.Transfer("x", "Transfer", x, items, nil) }
	h.mount()
	h.click("x/0/item/0")
	h.click("x/0/item/1")
	h.click("x/0/move")
	if !slices.Equal(x.Values, []string{"a"}) || len(x.Pending) != 0 {
		t.Fatal(x.Values, x.Pending)
	}
	h.render()
	h.click("x/1/item/0")
	h.click("x/1/move")
	if len(x.Values) != 0 {
		t.Fatal(x.Values)
	}
}

func TestFieldsMenusAndComposition(t *testing.T) {
	th := Theme{}
	items := []Choice{{Value: "a", Label: "A"}, {Value: "b", Label: "B", Disabled: true}, {Value: "c", Label: "C"}}
	state := &SelectionListState{Value: "a"}
	h := fieldTest(t, th, func() *ui.Element { return th.Select("one", "One", state, items, nil) })
	h.click("one/trigger")
	h.key("Down")
	if h.Focused() != "one/option/2" {
		t.Fatal(h.Focused())
	}
	h.key("Enter")
	if state.Open || state.Value != "c" || h.Focused() != "one/trigger" {
		t.Fatal(state, h.Focused())
	}
	h.view = func() *ui.Element { return th.MultiSelect("many", "Many", state, items, nil) }
	h.mount()
	h.click("many/trigger")
	h.key("Enter")
	h.key("End")
	h.key("Enter")
	if !state.Open || !slices.Equal(state.Values, []string{"a", "c"}) {
		t.Fatal(state)
	}
	h.key("Escape")
	if state.Open || h.Focused() != "many/trigger" {
		t.Fatal(h.Focused())
	}
	combo := &ComboboxState{}
	h.view = func() *ui.Element {
		return th.Combobox("combo", "Origin", combo, []string{"景德镇", "龙泉", "龙岩"})
	}
	h.mount()
	h.Focus("combo/input")
	h.SetComposition("龙")
	if combo.Open || combo.Query.String() != "" {
		t.Fatal("preedit filtered prematurely")
	}
	if err := h.CommitComposition(); err != nil {
		t.Fatal(err)
	}
	h.mount()
	if !combo.Open || h.Focused() != "combo/input" {
		t.Fatal(h.Focused())
	}
	h.key("Down")
	h.key("Enter")
	if combo.Open || combo.Query.String() != "龙泉" {
		t.Fatal(combo.Query.String())
	}
}

func TestFieldsDatePickerCalendarAndRange(t *testing.T) {
	th := Theme{Dark: true, Glaze: Mist}
	day := func(year, month, day int) ui.Date { return ui.Date{Year: year, Month: time.Month(month), Day: day} }
	first := day(2024, 1, 31)
	leap := day(2024, 2, 29)
	state := &DatePickerState{Value: first}
	h := fieldTest(t, th, func() *ui.Element { return th.DatePicker("date", "Date", state, DatePickerOptions{Today: first}) })
	h.click("date/trigger")
	h.key("PageDown")
	if state.cursor != leap || state.Value != first {
		t.Fatal(state)
	}
	h.click("date/caption")
	h.click("date/caption")
	if state.mode != 2 {
		t.Fatal("year grid", state.mode)
	}
	h.key("Escape")
	if state.Open || state.Value != first {
		t.Fatal("escape", state)
	}
	h.click("date/trigger")
	h.key("PageDown")
	h.key("Enter")
	if state.Value != leap {
		t.Fatal(state)
	}
	pair := &DateRangeState{Start: DatePickerState{Value: first}, End: DatePickerState{Value: leap}}
	h.view = func() *ui.Element { return th.DateRangePicker("range", "Show", pair, DateRangeOptions{Today: first}) }
	h.mount()
	h.click("range/to/trigger")
	h.key("PageUp")
	h.key("Left")
	h.key("Enter")
	if pair.End.Value != first {
		t.Fatal("range crossed", pair)
	}
	cal := &CalendarState{Value: first, View: Month}
	h.view = func() *ui.Element { return th.Calendar("cal", cal, CalendarOptions{Today: first, Chinese: true}) }
	h.mount()
	if !h.Focus("cal/active") {
		t.Fatal("calendar active focus")
	}
	h.key("PageDown")
	if cal.Value != leap {
		t.Fatal("leap", cal.Value)
	}
	h.click("cal/settings")
	h.click("cal/dialog/date/trigger")
	h.render()
	h.key("Escape")
	if cal.jump.Open || cal.panel != "settings" {
		t.Fatal("inline dismiss", cal)
	}
	h.key("Escape")
	h.click("cal/add")
	if h.Focused() != "cal/dialog/event" {
		t.Fatal("title focus", h.Focused())
	}
	if err := h.TextInput("  冬季展  "); err != nil {
		t.Fatal(err)
	}
	h.mount()
	h.click("cal/dialog/save")
	if len(cal.Events) != 1 || cal.Events[0].Title != "冬季展" || cal.Events[0].Time != "09:00" || cal.Events[0].Date != leap {
		t.Fatal(cal.Events)
	}
	cal.Value = day(1, 1, 1)
	h.mount()
	h.Focus("cal/active")
	h.key("Left")
	if cal.Value != day(1, 1, 1) {
		t.Fatal(cal.Value)
	}
}

func TestFieldsColorPicker(t *testing.T) {
	th := Theme{}
	state := &ColorPickerState{}
	h := fieldTest(t, th, func() *ui.Element { return th.ColorPicker("color", "Glaze", state, ColorPickerOptions{}) })
	original := state.Value
	h.click("color/trigger")
	h.render()
	h.key("Left")
	if state.Value == original {
		t.Fatal("HSV unchanged")
	}
	h.key("Escape")
	if state.Value != original || state.Open {
		t.Fatal("cancel failed", state.Value)
	}
	h.click("color/trigger")
	h.click("color/preset/1")
	h.click("color/done")
	if state.Value != rgb(0xddcfb8) || state.Open {
		t.Fatal("preset", state.Value)
	}
	h.click("color/trigger")
	h.Focus("color/HEX/input")
	state.channels[0].Select(0, 7)
	if err := h.Paste("#abc"); err != nil {
		t.Fatal(err)
	}
	h.key("Enter")
	if state.Value != (color.NRGBA{R: 170, G: 187, B: 204, A: 255}) {
		t.Fatal("HEX", state.Value)
	}
}

func TestFieldsFileAndScrollCallbacks(t *testing.T) {
	th := Theme{Glaze: Lilac}
	opened := 0
	o := FileInputOptions{OnChoose: func() { opened++ }, Chinese: true}
	locked := true
	h := fieldTest(t, th, func() *ui.Element {
		return th.Field("file", "照片", th.FileInput("choose", "照片", o), "图片", "").Disabled(locked)
	})
	h.click("choose")
	if opened != 0 {
		t.Fatal("disabled chooser opened")
	}
	locked = false
	h.mount()
	h.click("choose")
	if opened != 1 {
		t.Fatal("chooser did not delegate")
	}
	o.Names = []string{"one.png", "two.png"}
	h.mount()
	h.render()
	found := false
	for _, item := range h.Accessibility() {
		if item.ID == "choose" && item.Description == "图片" {
			found = true
		}
	}
	if !found {
		t.Fatal("field caption missing")
	}
	scroll := &ui.ScrollState{}
	h.view = func() *ui.Element {
		return th.ScrollArea("pieces", scroll, ui.Label("top", "Top").Height(100), ui.Label("bottom", "Bottom").Height(100)).Height(110)
	}
	h.mount()
	r, _ := h.Bounds("pieces")
	if err := h.Wheel(ui.WheelEvent{X: r.X + 30, Y: r.Y + 30, DeltaY: 30}); err != nil || scroll.Y != 30 {
		t.Fatal("scroll", err, scroll.Y)
	}
}
