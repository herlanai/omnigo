package glass_test

import (
	"errors"
	"image"
	"image/color"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/baseui/glass"
)

type fixture struct {
	*ui.Surface
	t *testing.T
}

func scene(t *testing.T) *fixture {
	t.Helper()
	s, err := ui.NewSurface(520, 520, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return &fixture{s, t}
}
func (f *fixture) ok(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}
func (f *fixture) mount(children ...*ui.Element) {
	f.t.Helper()
	f.ok(f.Mount(ui.Column("root", children...).Padding(8)))
}
func (f *fixture) key(id, key string) {
	f.t.Helper()
	if !f.Focus(id) {
		f.t.Fatalf("missing focus target %q", id)
	}
	f.ok(f.Key(ui.KeyEvent{Key: key}))
}
func (f *fixture) pointer(id, kind string, x, y float64) {
	f.t.Helper()
	b, ok := f.Bounds(id)
	if !ok || b.W <= 0 || b.H <= 0 {
		f.t.Fatalf("no bounds for %s: %+v", id, b)
	}
	f.ok(f.Pointer(ui.PointerEvent{Kind: kind, X: b.X + x*b.W, Y: b.Y + y*b.H}))
}
func (f *fixture) click(id string) {
	f.t.Helper()
	f.pointer(id, "down", .5, .5)
	f.pointer(id, "up", .5, .5)
}
func (f *fixture) tick(ms time.Duration) { f.t.Helper(); f.ok(f.Advance(ms * time.Millisecond)) }
func (f *fixture) render(scale float64) *image.RGBA {
	f.t.Helper()
	img, err := f.RenderScaled(scale, nil)
	f.ok(err)
	return img
}

func TestActionOwnsOneCompletion(t *testing.T) {
	f := scene(t)
	var a glass.ActionState
	var finish []func(error)
	mount := func() {
		f.mount(glass.ActionButton("go", "Apply", &a, glass.ActionOptions{Start: func(done func(error)) { finish = append(finish, done) }}))
	}
	mount()
	f.click("go")
	mount()
	f.tick(72)
	f.render(1.25)
	f.key("go", "Enter")
	if len(finish) != 1 || !a.Pending() {
		t.Fatal("pending action was started twice")
	}
	fail := errors.New("offline")
	finish[0](fail)
	finish[0](nil)
	if a.Err() != fail || a.Pending() || a.Succeeded() {
		t.Fatal("retry state lost")
	}
	mount()
	f.key("go", "Enter")
	a.Reset()
	f.key("go", "Enter")
	finish[1](nil)
	if !a.Pending() {
		t.Fatal("old completion replaced the active request")
	}
	finish[2](nil)
	mount()
	f.key("go", "Enter")
	f.tick(500)
	f.render(2)
	if len(finish) != 3 || !a.Succeeded() || f.NeedsAnimation() {
		t.Fatal("success must settle and remain latched")
	}
}

func TestSlideRequiresDeliberateGesture(t *testing.T) {
	f := scene(t)
	var state glass.SlideState
	calls := 0
	mount := func(disabled, readOnly bool) {
		f.mount(glass.SlideToConfirm("send", "Send", &state, glass.ActionOptions{Start: func(done func(error)) { calls++; done(nil) }}).Disabled(disabled).ReadOnly(readOnly), ui.Button("next", "Next", nil))
	}
	mount(false, false)
	drag := func(start, end, y float64, kind string) {
		f.pointer("send", "down", start, .5)
		f.pointer("send", "move", end, .5)
		mount(false, false)
		f.render(1)
		f.pointer("send", kind, end, y)
	}
	drag(.95, .99, .5, "up")
	drag(.08, .64, .5, "up")
	drag(.08, .94, .5, "cancel")
	drag(.08, .97, 2, "up")
	f.pointer("send", "down", .08, .5)
	mount(true, false)
	mount(false, false)
	f.pointer("send", "up", .98, .5)
	f.key("send", "End")
	f.key("next", "Enter")
	f.key("send", "Enter")
	if calls != 0 {
		t.Fatal("accidental confirmation")
	}
	drag(.08, .97, .5, "up")
	if calls != 1 || !state.Succeeded() {
		t.Fatal("drag to end failed")
	}
	state.Reset()
	mount(false, true)
	f.key("send", "End")
	f.key("send", "Enter")
	mount(false, false)
	f.key("send", "Right")
	f.key("send", "Escape")
	f.key("send", "Enter")
	if calls != 1 {
		t.Fatal("read-only or cancelled action fired")
	}
	f.key("send", "End")
	f.key("send", "Enter")
	f.tick(400)
	if calls != 2 || f.NeedsAnimation() {
		t.Fatal("keyboard confirmation did not settle")
	}
}

func TestDateReelCalendarAndGestures(t *testing.T) {
	f := scene(t)
	loc := time.FixedZone("Local", 8*3600)
	s := glass.DateReelState{Value: time.Date(2024, 1, 31, 10, 0, 23, 456, loc)}
	calls := 0
	mount := func(ro bool) {
		f.mount(glass.DateReel("reel", "Date", &s, glass.DateReelOptions{Mode: glass.DateAndTime, MinYear: 2020, MaxYear: 2026, OnChange: func(time.Time) { calls++ }}).ReadOnly(ro))
	}
	mount(false)
	f.key("reel/month", "Up")
	mount(false)
	if s.Value.Day() != 29 || s.Value.Month() != 2 {
		t.Fatal(s.Value)
	}
	f.key("reel/year", "Up")
	mount(false)
	if s.Value.Day() != 28 {
		t.Fatal("year clamped to wrong month", s.Value)
	}
	f.key("reel/year", "End")
	f.key("reel/year", "Up")
	if s.Value.Year() != 2026 || calls != 3 {
		t.Fatal(s.Value, calls)
	}
	f.key("reel/minute", "Home")
	f.ok(f.TextInput("47"))
	if s.Value.Minute() != 47 || s.Value.Location() != loc || s.Value.Nanosecond() != 456 || s.Value.Second() != 23 {
		t.Fatal(s.Value)
	}
	f.tick(400)
	f.pointer("reel/minute", "down", .5, .5)
	f.pointer("reel/minute", "move", .5, -2)
	mount(false)
	f.render(2)
	f.pointer("reel/minute", "cancel", .5, -2)
	if s.Value.Minute() != 47 {
		t.Fatal("cancel should not commit", s.Value)
	}
	f.tick(800)
	f.pointer("reel/minute", "down", .5, .5)
	f.tick(890)
	f.pointer("reel/minute", "up", .5, .22)
	if s.Value.Minute() <= 47 {
		t.Fatal("flick had no effect")
	}
	b, _ := f.Bounds("reel/hour")
	wheel := func() { f.ok(f.Wheel(ui.WheelEvent{X: b.X + 5, Y: b.Y + 5, DeltaY: 16})) }
	wheel()
	mount(true)
	wheel()
	f.key("reel/hour", "Up")
	if s.Value.Hour() != 11 {
		t.Fatal("wheel or readonly", s.Value)
	}
	mount(false)
	f.tick(1400)
	f.render(1.25)
	if f.NeedsAnimation() {
		t.Fatal("reel continued ticking")
	}
}

func TestSearchLayersAndComposition(t *testing.T) {
	f := scene(t)
	var state glass.SearchState
	var jobs []func([]ui.Option, error)
	var picked string
	layers := []glass.SearchLayer{
		{ID: "local", Label: "Local", Items: []ui.Option{{ID: "a", Label: "一二"}, {ID: "b", Label: "一二 skip", Disabled: true}}},
		{ID: "remote", Label: "Remote", Search: func(q string, done func([]ui.Option, error)) { jobs = append(jobs, done) }},
	}
	mount := func() {
		f.mount(glass.Search("find", "Find", &state, layers, func(layer string, item ui.Option) { picked = layer + "-" + item.ID }))
	}
	mount()
	const field = "find/query/input"
	f.key(field, "End")
	f.SetComposition("一")
	mount()
	f.render(1)
	if len(jobs) != 0 {
		t.Fatal("preedit triggered search")
	}
	f.ok(f.CommitComposition())
	mount()
	f.ok(f.TextInput("二"))
	mount()
	if len(jobs) != 2 {
		t.Fatal(len(jobs))
	}
	jobs[1]([]ui.Option{{ID: "b", Label: "Remote result"}}, nil)
	jobs[0]([]ui.Option{{ID: "stale", Label: "Stale"}}, nil)
	mount()
	f.render(2)
	if _, ok := f.Bounds("find/layer/remote/option/stale"); ok {
		t.Fatal("stale result visible")
	}
	f.key(field, "Down")
	mount()
	f.key(field, "Enter")
	if picked != "remote-b" {
		t.Fatal("disabled item not skipped", picked)
	}
	f.key(field, "Escape")
	mount()
	f.click("find/layer/local")
	mount()
	f.key(field, "End")
	f.ok(f.TextInput("一"))
	mount()
	if len(jobs) != 2 {
		t.Fatal("inactive layer queried")
	}
	f.click("find/query/clear")
	mount()
	if state.Query.String() != "" || !state.Query.Undo() || state.Query.String() != "一" {
		t.Fatal("undo after clear")
	}
}

func TestGroupAndPopupFocus(t *testing.T) {
	f := scene(t)
	var open bool
	var n int
	mount := func() {
		f.mount(glass.ButtonGroup("group", "Actions", []ui.ToolbarItem{
			{ID: "a", Label: "First", Action: func() {}}, {ID: "b", Label: "Disabled", Disabled: true, Action: func() { t.Fatal("disabled action") }}, {ID: "c", Label: "Last", Action: func() { n++ }},
		}, false), glass.Popup("details", "Details", open, func(v bool) { open = v }, glass.Button("inside", "Close", func() { open = false })))
	}
	mount()
	f.key("group/a", "Right")
	mount()
	if f.Focused() != "group/c" {
		t.Fatal(f.Focused())
	}
	f.key("group/c", "Enter")
	f.ok(f.Key(ui.KeyEvent{Key: "Tab"}))
	if f.Focused() != "details/trigger" || n != 1 {
		t.Fatal(f.Focused(), n)
	}
	f.click("details/trigger")
	mount()
	if !open || !f.NeedsAnimation() {
		t.Fatal("no popup entry")
	}
	f.tick(65)
	f.render(1.25)
	f.tick(320)
	f.render(1)
	if f.NeedsAnimation() {
		t.Fatal("popup still animating")
	}
	f.key("inside", "Escape")
	mount()
	if open || f.Focused() != "details/trigger" {
		t.Fatal(f.Focused())
	}
}

func TestToasterStackSwipeAndDeadline(t *testing.T) {
	f := scene(t)
	var s glass.ToasterState
	mount := func() { f.mount(ui.Button("anchor", "Underlying", nil), glass.Toaster("toasts", &s)) }
	mount()
	f.key("anchor", "Home")
	s.Add(ui.ToastOptions{ID: "one", Title: "First"})
	s.Add(ui.ToastOptions{ID: "two", Title: "Second"})
	mount()
	f.tick(300)
	f.render(1)
	if f.Focused() != "anchor" {
		t.Fatal("toast stole focus")
	}
	f.click("toasts/expand")
	mount()
	f.render(1.25)
	if !s.Expanded {
		t.Fatal("did not expand")
	}
	f.pointer("toasts/two", "down", .22, .5)
	f.pointer("toasts/two", "move", .7, .5)
	f.pointer("toasts/two", "cancel", .7, .5)
	if s.Count() != 2 {
		t.Fatal("cancel dismissed a toast")
	}
	f.pointer("toasts/two", "down", .22, .5)
	f.pointer("toasts/two", "up", .7, .5)
	mount()
	if s.Count() != 1 {
		t.Fatal("swipe did not dismiss")
	}
	s.Add(ui.ToastOptions{ID: "three", Title: "Third"})
	mount()
	f.click("toasts/expand")
	mount()
	f.click("toasts/clear")
	mount()
	if s.Count() != 0 {
		t.Fatal("clear failed")
	}
	f.key("anchor", "Home")
	f.ok(f.Pointer(ui.PointerEvent{Kind: "leave"}))
	s.Add(ui.ToastOptions{ID: "delay", Title: "Expires", Duration: time.Second})
	mount()
	f.tick(800)
	mount()
	if s.Count() != 1 {
		t.Fatal("early expiry")
	}
	f.tick(1301)
	mount()
	if s.Count() != 0 {
		t.Fatal("missed deadline")
	}
}

func TestSweepRestAndReducedMotion(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		f := scene(t)
		theme := ui.NewTheme(true)
		theme.ReduceMotion = reduced
		f.ok(f.SetTheme(theme))
		old := image.NewRGBA(image.Rect(0, 0, 1, 1))
		old.SetRGBA(0, 0, color.RGBA{255, 0, 0, 255})
		state := glass.SweepState{From: ui.Left}
		state.Start(old)
		f.mount(glass.SweepPage("page", &state, ui.Button("under", "Under", nil)).Height(200))
		f.tick(0)
		if f.HitTest(25, 22) != "under" {
			t.Fatal("transition blocked input")
		}
		start := f.render(1)
		if reduced == state.Running() || (!reduced && start.RGBAAt(230, 110).R != 255) {
			t.Fatal("start", reduced, start.RGBAAt(230, 110))
		}
		f.tick(270)
		middle := f.render(1)
		if !reduced && (middle.RGBAAt(40, 110).R == 255 || middle.RGBAAt(450, 110).R != 255) {
			t.Fatal("wave did not reveal from left")
		}
		f.tick(600)
		f.render(2)
		if state.Running() || f.NeedsAnimation() {
			t.Fatal("retained page after completion")
		}
	}
}

func TestDropdownGroupAndRadioMenu(t *testing.T) {
	f := scene(t)
	var menu ui.MenuState
	selection := "blue"
	first := 0
	mount := func() {
		group := glass.ButtonGroup("tools", "Tools", []ui.ToolbarItem{
			{ID: "apply", Label: "Apply", Action: func() { first++ }},
			{ID: "more", Label: "More", Action: func() { t.Fatal("menu trigger action was not replaced") }},
		}, false)
		f.mount(glass.DropdownMenu("colors", group, &menu, []ui.MenuItem{
			{ID: "blue", Label: "Blue", Radio: &selection},
			{ID: "red", Label: "Red", Radio: &selection},
		}))
	}
	mount()
	f.click("tools/apply")
	if first != 1 || menu.Open {
		t.Fatal("group lost primary action")
	}
	f.key("tools/more", "Down")
	mount()
	f.tick(240)
	f.render(1.25)
	if !menu.Open || f.Focused() != "colors/item/blue" {
		t.Fatalf("open %v, focus %q", menu.Open, f.Focused())
	}
	checked := 0
	for _, item := range f.Accessibility() {
		if item.Role == "menuitemradio" && item.Checked {
			checked++
		}
	}
	if checked != 1 {
		t.Fatal("missing exclusive selection")
	}
	f.key("colors/item/red", "Enter")
	mount()
	if selection != "red" || menu.Open || f.Focused() != "tools/more" {
		t.Fatal(selection, f.Focused())
	}
	f.click("tools/more")
	mount()
	f.key("colors/item/red", "Enter")
	if selection != "red" {
		t.Fatal("radio lost its selection on repeated press")
	}
}

func TestDateReelAccessibility(t *testing.T) {
	f := scene(t)
	state := glass.DateReelState{Value: time.Date(2028, 2, 28, 0, 0, 0, 0, time.UTC)}
	mount := func(ro bool) { f.mount(glass.DateReel("date", "Date", &state, glass.DateReelOptions{}).ReadOnly(ro)) }
	mount(false)
	f.ok(f.AccessibilityAction("date/day", "increment", ""))
	mount(false)
	found := false
	for _, node := range f.Accessibility() {
		if node.ID == "date/day" {
			found = node.CanAdjust && node.Maximum == 29 && node.Minimum == 1 && node.Value == "29"
		}
	}
	if !found {
		t.Fatal("day increment or accessible bounds incorrect")
	}
	mount(true)
	if err := f.AccessibilityAction("date/day", "decrement", ""); err == nil || state.Value.Day() != 29 {
		t.Fatal("assistive action bypassed read-only")
	}
}

func TestClearableInputValidation(t *testing.T) {
	f := scene(t)
	buffer := ui.NewTextBuffer("valid")
	edits, submits := 0, 0
	mount := func(ro bool) {
		f.mount(glass.InputWithOptions("title", "Title", buffer, glass.InputOptions{
			Validate: func(v string) string {
				if v == "" {
					return "Required"
				}
				return ""
			},
			OnChange: func(string) { edits++ }, OnSubmit: func(string) { submits++ },
		}).ReadOnly(ro))
	}
	mount(true)
	f.click("title/clear")
	if buffer.String() != "valid" {
		t.Fatal("read-only clear mutated buffer")
	}
	mount(false)
	f.click("title/clear")
	mount(false)
	f.tick(80)
	f.render(2)
	f.key("title/input", "Enter")
	if _, ok := f.Bounds("title/error"); !ok || submits != 0 || edits != 1 {
		t.Fatal("invalid input submitted")
	}
	f.ok(f.TextInput("New title"))
	mount(false)
	f.key("title/input", "Enter")
	if _, ok := f.Bounds("title/error"); ok || submits != 1 || edits != 2 {
		t.Fatal("valid input was rejected")
	}
}
