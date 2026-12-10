package baseui

import (
	"strings"
	"testing"
)

func editorHarness(t *testing.T, source string, o CodeEditorOptions) (*Surface, *CodeEditorState, func()) {
	t.Helper()
	s, err := NewSurface(400, 220, NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	st := &CodeEditorState{Text: NewTextBuffer(source)}
	st.Text.Select(0, 0)
	if o.Height == 0 {
		o.Height = 160
	}
	build := func() { mount(t, s, CodeEditor("code", st, o)) }
	build()
	s.Focus("code/input")
	return s, st, build
}
func TestEditorCaretScrollAndManualViewport(t *testing.T) {
	source := strings.Repeat("long document line\n", 100) + strings.Repeat("x", 120)
	s, st, build := editorHarness(t, source, CodeEditorOptions{})
	if err := s.Key(KeyEvent{Key: "End", Command: true}); err != nil {
		t.Fatal(err)
	}
	build()
	_, caret := st.Text.Selection()
	if caret != len([]rune(source)) {
		t.Fatal("document end", caret)
	}
	rect, ok := s.NativeTextRect(utf16Length(source))
	viewport, _ := s.Bounds("code/scroll")
	if !ok || rect.Y < viewport.Y || rect.Y+rect.H > viewport.Y+viewport.H+1 || rect.X+rect.W > viewport.X+viewport.W {
		t.Fatal("caret not revealed", rect, viewport, st.Scroll)
	}
	if st.Scroll.X == 0 || st.Scroll.Y == 0 {
		t.Fatal("both scroll axes not moved")
	}
	s.Wheel(WheelEvent{X: viewport.X + 100, Y: viewport.Y + 30, DeltaY: -250})
	scrolled := st.Scroll.Y
	build()
	if st.Scroll.Y != scrolled {
		t.Fatal("rebuild undid user scrolling")
	}
	s.Key(KeyEvent{Key: "Left"})
	build()
	rect, _ = s.NativeTextRect(utf16Length(source) - 1)
	if rect.Y+rect.H > viewport.Y+viewport.H+1 {
		t.Fatal("typing did not return to caret", rect)
	}
}
func TestEditorPreferredColumnAndModifiers(t *testing.T) {
	s, st, build := editorHarness(t, "123456789\nx\n123456789", CodeEditorOptions{})
	st.Text.Select(8, 8)
	build()
	s.Key(KeyEvent{Key: "Down"})
	build()
	s.Key(KeyEvent{Key: "Down"})
	build()
	_, c := st.Text.Selection()
	if c != 20 {
		t.Fatal("lost preferred column across short line", c)
	}
	s.Key(KeyEvent{Key: "Left", Command: true})
	_, c = st.Text.Selection()
	if c != 12 {
		t.Fatal("command-left", c)
	}
	s.Key(KeyEvent{Key: "Right", Command: true, Shift: true})
	if st.Text.Selected() != "123456789" {
		t.Fatal("command-shift-right", st.Text.Selected())
	}
	st.Text.Set("中文 word tail")
	st.Text.Select(12, 12)
	build()
	s.Key(KeyEvent{Key: "Left", Alt: true, Shift: true})
	if st.Text.Selected() != "tail" {
		t.Fatal("word selection", st.Text.Selected())
	}
	s.Key(KeyEvent{Key: "Backspace"})
	if st.Text.String() != "中文 word " {
		t.Fatal("selection delete", st.Text.String())
	}
	s.Key(KeyEvent{Key: "Backspace", Alt: true})
	if st.Text.String() != "中文 " {
		t.Fatal("word delete", st.Text.String())
	}
}
func TestEditorIndentSelectionAtomicUndo(t *testing.T) {
	original := "one\n\ttwo\nthree"
	s, st, build := editorHarness(t, original, CodeEditorOptions{Language: "go"})
	st.Text.Select(0, 9)
	build()
	s.Key(KeyEvent{Key: "Tab"})
	build()
	if st.Text.String() != "\tone\n\t\ttwo\nthree" {
		t.Fatal("selection replaced instead of indented", st.Text.String())
	}
	s.Key(KeyEvent{Key: "Z", Command: true})
	build()
	a, c := st.Text.Selection()
	if st.Text.String() != original || a != 0 || c != 9 {
		t.Fatal("undo lost text/selection", st.Text.String(), a, c)
	}
	st.Text.Select(4, 4)
	s.Key(KeyEvent{Key: "Tab", Shift: true})
	if st.Text.String() != "one\ntwo\nthree" {
		t.Fatal("tab outdent", st.Text.String())
	}
}
func TestEditorNativeMarkedTextCommitCallbacks(t *testing.T) {
	calls := 0
	var state *CodeEditorState
	s, st, build := editorHarness(t, "a😀b", CodeEditorOptions{OnTextInput: func(text string) bool { calls++; state.Text.Replace(text); return true }})
	state = st
	st.Text.Select(1, 2)
	build()
	selected := TextRange{1, 0}
	if err := s.EditNativeText("拼", TextRange{-1, 0}, &selected); err != nil {
		t.Fatal(err)
	}
	build()
	if st.Text.String() != "a😀b" || calls != 0 {
		t.Fatal("marked input committed early")
	}
	s.Key(KeyEvent{Key: "Down"})
	s.Key(KeyEvent{Key: "Z", Command: true})
	if st.Text.String() != "a😀b" || st.Text.Composition() != "拼" {
		t.Fatal("IME keys edited document")
	}
	if err := s.EditNativeText("拼音", TextRange{-1, 0}, nil); err != nil {
		t.Fatal(err)
	}
	build()
	if st.Text.String() != "a拼音b" || calls != 1 {
		t.Fatal("native commit bypassed editor input", st.Text.String(), calls)
	}
	st.Text.Undo()
	a, c := st.Text.Selection()
	if st.Text.String() != "a😀b" || a != 1 || c != 2 {
		t.Fatal("IME undo was not atomic")
	}
}

func TestEditorNativeClickCountAndShiftSelection(t *testing.T) {
	s, st, build := editorHarness(t, "hello 中文 world\nsecond line\n", CodeEditorOptions{})
	point := func(offset int) (float64, float64) {
		r, ok := s.NativeTextRect(utf16Length(string([]rune(st.Text.String())[:offset])))
		if !ok {
			t.Fatal("missing caret rect")
		}
		return r.X + 1, r.Y + r.H/2
	}
	x, y := point(7)
	s.Pointer(PointerEvent{Kind: "down", X: x, Y: y, Clicks: 2})
	s.Pointer(PointerEvent{Kind: "up", X: x, Y: y, Clicks: 2})
	if st.Text.Selected() != "中文" {
		t.Fatal("double click word", st.Text.Selected())
	}
	build()
	x, y = point(17)
	s.Pointer(PointerEvent{Kind: "down", X: x, Y: y, Clicks: 3})
	s.Pointer(PointerEvent{Kind: "up", X: x, Y: y, Clicks: 3})
	if st.Text.Selected() != "second line\n" {
		t.Fatal("triple click line", st.Text.Selected())
	}
	st.Text.Select(0, 0)
	build()
	x, y = point(5)
	s.Pointer(PointerEvent{Kind: "down", X: x, Y: y, Shift: true})
	s.Pointer(PointerEvent{Kind: "up", X: x, Y: y})
	if st.Text.Selected() != "hello" {
		t.Fatal("shift click", st.Text.Selected())
	}
}
func TestEditorContextPreservesTextFocus(t *testing.T) {
	s, _ := NewSurface(400, 250, NewTheme(false))
	defer s.Close()
	st := &CodeEditorState{Text: NewTextBuffer("hello world")}
	menu := &ContextMenuState{}
	build := func() {
		mount(t, s, ContextMenu("menu", CodeEditor("code", st, CodeEditorOptions{Height: 180}), menu, []MenuItem{{ID: "inspect", Label: "Inspect"}}))
	}
	build()
	s.Focus("code/input")
	st.Text.Select(0, 5)
	r, _ := s.NativeTextRect(2)
	s.Pointer(PointerEvent{Kind: "down", Button: 1, X: r.X, Y: r.Y + 5})
	build()
	if st.Text.Selected() != "hello" {
		t.Fatal("context click destroyed selection")
	}
	s.Key(KeyEvent{Key: "Escape"})
	build()
	if s.Focused() != "code/input" {
		t.Fatal("context menu lost editor focus", s.Focused())
	}
	s.TextInput("changed")
	if st.Text.String() != "changed world" {
		t.Fatal("typing after menu", st.Text.String())
	}
}

func TestEditorMarkedTextViewport(t *testing.T) {
	for _, wrap := range []bool{false, true} {
		s, st, build := editorHarness(t, "abc", CodeEditorOptions{SoftWrap: wrap})
		st.Text.Select(3, 3)
		marked := strings.Repeat("中文预编辑\n", 20) + strings.Repeat("候选", 50)
		selected := TextRange{Location: utf16Length(marked)}
		if err := s.EditNativeText(marked, TextRange{Location: -1}, &selected); err != nil {
			t.Fatal(err)
		}
		build()
		if st.Text.String() != "abc" {
			t.Fatal("preedit mutated source")
		}
		r, ok := s.NativeTextRect(3 + utf16Length(marked))
		if !ok || r.X < 0 || r.X > 400 || r.Y < 0 || r.Y+r.H > 170 {
			t.Fatalf("wrap %v candidate outside viewport: %+v scroll %+v", wrap, r, st.Scroll)
		}
		if err := s.EditNativeText("中文", TextRange{Location: -1}, nil); err != nil {
			t.Fatal(err)
		}
		if st.Text.String() != "abc中文" {
			t.Fatal(st.Text.String())
		}
		st.Text.Undo()
		if st.Text.String() != "abc" {
			t.Fatal("IME undo")
		}
	}
}
