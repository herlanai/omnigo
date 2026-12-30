package liquidclass_test

import (
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/baseui/glass"
	lc "github.com/herlanai/omnigo/omniui/plugins/liquidclass"
)

func TestFrostedActionSurvivesFinishChange(t *testing.T) {
	s := newOverlayScene(t, false)
	var action glass.ActionState
	var completions []func(error)
	opts := lc.ActionOptions{Start: func(done func(error)) { completions = append(completions, done) }}
	s.mount(glass.ActionButton("save", "Save", &action, opts))
	s.key("save", "Enter")
	s.mount(lc.ActionButton("save", "Save", &action, opts))
	s.key("save", "Enter")
	s.render()
	if !action.Pending() || len(completions) != 1 {
		t.Fatal("remount duplicated the request")
	}
	action.Reset()
	s.key("save", "Enter")
	completions[0](nil)
	if !action.Pending() || action.Succeeded() {
		t.Fatal("stale completion replaced the new action")
	}
	completions[1](nil)
	s.check(s.Advance(time.Second))
	if !action.Succeeded() || s.NeedsAnimation() {
		t.Fatal("completed action failed to settle")
	}

	var slide lc.SlideState
	mount := func(readOnly bool) {
		s.mount(lc.SlideToConfirm("slide", "Save", &slide, opts).ReadOnly(readOnly))
	}
	mount(false)
	r := s.box("slide")
	s.check(s.Pointer(ui.PointerEvent{Kind: "down", X: r.X + 10, Y: r.Y + 15}))
	s.check(s.Pointer(ui.PointerEvent{Kind: "move", X: r.X + r.W - 10, Y: r.Y + 15}))
	s.render()
	s.check(s.Pointer(ui.PointerEvent{Kind: "cancel"}))
	mount(true)
	s.key("slide", "End")
	s.key("slide", "Enter")
	if len(completions) != 2 {
		t.Fatal("cancelled or read-only slide committed")
	}
	mount(false)
	s.key("slide", "End")
	s.key("slide", "Enter")
	if len(completions) != 3 || !slide.Pending() {
		t.Fatal("keyboard confirmation failed")
	}
	completions[2](nil)
}

func TestFrostedSearchAndClearableInput(t *testing.T) {
	s := newOverlayScene(t, true)
	var search lc.SearchState
	var callbacks []func([]ui.Option, error)
	layers := []lc.SearchLayer{{ID: "remote", Label: "Archives", Search: func(_ string, done func([]ui.Option, error)) { callbacks = append(callbacks, done) }}}
	picked := ""
	mount := func() {
		s.mount(lc.Search("find", "Find", &search, layers, func(_ string, item ui.Option) { picked = item.ID }))
	}
	mount()
	s.key("find/query/input", "Home")
	s.SetComposition("水")
	mount()
	if len(callbacks) != 0 {
		t.Fatal("search ran before IME commit")
	}
	s.check(s.CommitComposition())
	mount()
	s.check(s.TextInput("面"))
	mount()
	if len(callbacks) != 2 {
		t.Fatal("query changes", len(callbacks))
	}
	callbacks[1]([]ui.Option{{ID: "new", Label: "水面"}}, nil)
	callbacks[0]([]ui.Option{{ID: "old", Label: "水"}}, nil)
	mount()
	s.render()
	s.key("find/query/input", "Enter")
	if picked != "new" {
		t.Fatal("stale result", picked)
	}

	submits := 0
	options := lc.InputOptions{Validate: func(v string) string {
		if v == "" {
			return "Required"
		}
		return ""
	}, OnSubmit: func(string) { submits++ }}
	field := func() {
		s.mount(lc.InputWithOptions("title", "Title", search.Query, options))
	}
	field()
	s.key("title/clear", "Enter")
	field()
	s.box("title/error")
	s.key("title/input", "Enter")
	if submits != 0 || !search.Query.Undo() || search.Query.String() != "水面" {
		t.Fatal("invalid submit or lost undo")
	}
}

func TestFrostedReelAndSweepReduceMotion(t *testing.T) {
	s := newOverlayScene(t, false)
	theme := lc.Theme(false)
	theme.ReduceMotion = true
	s.check(s.SetTheme(theme))
	reel := lc.DateReelState{Value: time.Date(2028, 2, 29, 10, 15, 1, 0, time.UTC)}
	var sweep lc.SweepState
	sweep.Start(nil)
	s.mount(lc.SweepPage("scene", &sweep, lc.DateReel("date", "Departure", &reel, lc.DateReelOptions{Mode: lc.DateAndTime})))
	s.check(s.Advance(0))
	s.render()
	s.check(s.AccessibilityAction("date/year", "increment", ""))
	if reel.Value.Day() != 28 || reel.Value.Year() != 2029 || reel.Value.Second() != 1 {
		t.Fatal("leap day adjustment", reel.Value)
	}
	if sweep.Running() || s.NeedsAnimation() {
		t.Fatal("motion continued after ReduceMotion")
	}
}
