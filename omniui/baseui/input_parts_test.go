package baseui

import (
	"testing"
	"time"
)

func TestTimePartsFocusAndIntegerDraft(t *testing.T) {
	s := surface(t)
	state := &TimeInputState{Value: time.Date(2026, 1, 1, 14, 2, 8, 9, time.UTC)}
	var calls int
	build := func(twelve bool) *Element {
		parts := TimeInputParts("time", "When", state, TimeInputOptions{TwelveHour: twelve, OnChange: func(time.Time) { calls++ }})
		if (parts.Period != nil) != twelve {
			t.Fatal("period")
		}
		parts.Separator.Width(12)
		parts.Hours.FontWeight(600).Label("Start hour")
		parts.Minutes.FontWeight(600).Label("Start minute")
		return Column("form", parts.Root.Width(320), Button("other", "Other", nil))
	}
	mount(t, s, build(false))
	sep, _ := s.Bounds("time/colon")
	if sep.W != 12 || !s.Focus("time/hours/input") || !s.FocusWithin("time") || !s.FocusWithin("time/hours/input") || s.FocusWithin("time/minutes") {
		t.Fatal(sep, s.Focused())
	}
	s.Key(KeyEvent{Key: "Right"})
	mount(t, s, build(false))
	if !s.FocusWithin("time/minutes") || s.FocusWithin("time/hours") {
		t.Fatal("right", s.Focused())
	}
	state.minutes.Text.Select(0, 1)
	if err := s.TextInput("3.5"); err != nil {
		t.Fatal(err)
	}
	mount(t, s, build(false))
	item, _ := s.AccessibilityByID("time/minutes/input")
	if !item.Invalid || item.Label != "Start minute" || calls != 0 || state.Value.Minute() != 2 {
		t.Fatal(item, calls, state.Value)
	}
	s.Focus("other")
	if state.minutes.Text.String() != "2" || s.FocusWithin("time") {
		t.Fatal("invalid draft on blur")
	}
	mount(t, s, build(true))
	click(t, s, "time/period")
	if calls != 1 || state.Value.Hour() != 2 || state.Value.Nanosecond() != 9 {
		t.Fatal(state.Value, calls)
	}
	s.SetActive(false)
	if s.FocusWithin("time") {
		t.Fatal("inactive")
	}
}

func TestStepperPartsPreserveBehaviorAndNormalizeOnEditableBlur(t *testing.T) {
	s := surface(t)
	amount := &DecimalInputState{Value: "1234.30"}
	number := &NumberInputState{Value: 2}
	changes, blurs := 0, 0
	build := func(readOnly bool) *Element {
		exact := DecimalInputParts("price", "Price", amount, DecimalInputOptions{Step: "0.01", OnChange: func(string) { changes++ }})
		exact.Input.OnBlur(func() { blurs++ })
		exact.Increase.Width(56)
		exact.Decrease.Disabled(true)
		parts := NumberInputParts("count", "Count", number, NumberInputOptions{Min: 0, Max: 3, Step: .25})
		parts.Input.InputMethodEnabled(false)
		parts.Increase.Width(40)
		return Column("root", exact.Root.ReadOnly(readOnly), parts.Root)
	}
	mount(t, s, build(false))
	click(t, s, "price/decrease")
	if changes != 0 {
		t.Fatal("disabled button")
	}
	click(t, s, "price/increase")
	r, _ := s.Bounds("price/increase")
	if amount.Value != "1234.31" || changes != 1 || r.W != 56 {
		t.Fatal(amount, changes, r)
	}
	s.Focus("price/input")
	amount.Text.Select(0, len(amount.Value))
	s.TextInput("1,234.5")
	s.Focus("count/input")
	if amount.Text.String() != "1234.50" || amount.Value != "1234.50" || changes != 2 || blurs != 1 {
		t.Fatal(amount, changes, blurs, amount.Text.String())
	}
	s.Key(KeyEvent{Key: "Down"})
	click(t, s, "count/increase")
	if number.Value != 2 {
		t.Fatal(number.Value)
	}
	s.Focus("price/input")
	amount.Text.Select(0, len(amount.Value))
	s.TextInput("incomplete")
	mount(t, s, build(true))
	s.Focus("count/input")
	if amount.Text.String() != "incomplete" || changes != 2 || blurs != 2 {
		t.Fatal("read-only draft changed", amount.Text.String(), changes, blurs)
	}
	mount(t, s, build(false))
	s.Focus("price/input")
	s.Focus("count/input")
	if amount.Text.String() != amount.Value || amount.Error != "" || changes != 2 || blurs != 3 {
		t.Fatal("invalid blur", amount.Text.String(), changes, blurs)
	}
}

func TestInputMethodOptOutLeavesDirectEditing(t *testing.T) {
	for _, kind := range []string{"input", "multiline", "code"} {
		t.Run(kind, func(t *testing.T) {
			s := surface(t)
			b := NewTextBuffer("")
			editor := &CodeEditorState{Text: b}
			build := func(active bool) *Element {
				switch kind {
				case "code":
					return CodeEditor("field", editor, CodeEditorOptions{NoInputMethod: !active})
				case "multiline":
					return Textarea("field/input", "Text", b).InputMethodEnabled(active)
				default:
					return Input("field/input", "Text", b).InputMethodEnabled(active)
				}
			}
			mount(t, s, build(true))
			s.Focus("field/input")
			s.SetComposition("未提交")
			if b.Composition() == "" {
				t.Fatal("missing preedit")
			}
			mount(t, s, build(false))
			if n, ok := s.NativeText(); !ok || n.Editable || n.Marked.Location != -1 || b.Composition() != "" {
				t.Fatal(n, ok)
			}
			if a, ok := s.AccessibleText("field/input"); !ok || !a.Editable {
				t.Fatal("accessibility", a)
			}
			s.SetComposition("忽略")
			if err := s.EditNativeText("拼", TextRange{-1, 0}, &TextRange{1, 0}); err == nil {
				t.Fatal("native edit")
			}
			if b.Composition() != "" || s.CommitComposition() != nil || b.String() != "" {
				t.Fatal("unexpected commit")
			}
			if s.TextInput("A") != nil || s.Paste("二") != nil || b.String() != "A二" {
				t.Fatal("direct editing", b.String())
			}
			mount(t, s, build(true))
			s.SetComposition("三")
			s.CommitComposition()
			if b.String() != "A二三" {
				t.Fatal(b.String())
			}
		})
	}
}
