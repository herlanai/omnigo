package baseui

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestParallelEditingHistoryAndClipboard(t *testing.T) {
	changes := 0
	s, st, build := editorHarness(t, "one\ntwo\nthree", CodeEditorOptions{Language: "go", OnChange: func(string) { changes++ }})
	selections := []CodeSelection{{7, 4}, {0, 3}, {8, 13}}
	if !st.SetSelections(selections...) {
		t.Fatal("invalid selections")
	}
	if text, ok := s.CopySelection(); !ok || text != "one\ntwo\nthree" {
		t.Fatal(text)
	}
	if err := s.Paste("한\r\n你\r\n😀"); err != nil || st.Text.String() != "한\n你\n😀" || changes != 1 {
		t.Fatal(err, st.Text.String(), changes)
	}
	if got := st.Selections(); !slices.Equal(got, []CodeSelection{{3, 3}, {1, 1}, {5, 5}}) {
		t.Fatal(got)
	}
	build()
	s.Key(KeyEvent{Command: true, Key: "z"})
	if st.Text.String() != "one\ntwo\nthree" || !slices.Equal(st.Selections(), selections) {
		t.Fatal(st.Text.String(), st.Selections())
	}
	if text, ok, err := s.CutSelection(); err != nil || !ok || text != "one\ntwo\nthree" || st.Text.String() != "\n\n" {
		t.Fatal(text, err, st.Text.String())
	}
	st.Text.Undo()
	st.Text.Redo()
	s.TextInput("👩‍💻")
	s.Key(KeyEvent{Key: "Backspace"})
	if st.Text.String() != "\n\n" || len(st.Selections()) != 3 {
		t.Fatal(st.Text.String(), st.Selections())
	}
	s.Key(KeyEvent{Key: "Escape"})
	if len(st.Selections()) != 1 {
		t.Fatal(st.Selections())
	}
}

func TestParallelCompositionAndReadOnly(t *testing.T) {
	s, st, _ := editorHarness(t, "a\nb", CodeEditorOptions{})
	st.Text.Select(1, 1)
	s.Key(KeyEvent{Command: true, Alt: true, Key: "Down"})
	if len(st.Selections()) != 2 {
		t.Fatal(st.Selections())
	}
	err := s.EditNativeText("候", TextRange{-1, 0}, &TextRange{1, 0})
	if err != nil || st.Text.String() != "a\nb" || len(st.Selections()) != 2 || st.AddCursor(0) {
		t.Fatal(err, st.Selections())
	}
	s.CancelComposition()
	if err := s.EditNativeText("候", TextRange{-1, 0}, &TextRange{1, 0}); err != nil {
		t.Fatal(err)
	}
	if err := s.EditNativeText("好", TextRange{-1, 0}, nil); err != nil || st.Text.String() != "a好\nb好" || len(st.Selections()) != 2 {
		t.Fatal(err, st.Text.String(), st.Selections())
	}
	st.Text.Undo()
	st.Text.Limit = 4
	s.TextInput("x")
	if st.Text.String() != "a\nb" || len(st.Selections()) != 2 {
		t.Fatal(st.Text.String())
	}
	mount(t, s, CodeEditor("code", st, CodeEditorOptions{ReadOnly: true}))
	s.Focus("code/input")
	s.Key(KeyEvent{Key: "Backspace"})
	s.Paste("text")
	if st.Text.String() != "a\nb" {
		t.Fatal("readonly")
	}
}
func TestParallelKeyboardAndPointer(t *testing.T) {
	s, st, build := editorHarness(t, "abc\nabc\nabc", CodeEditorOptions{Language: "go"})
	s.Key(KeyEvent{Command: true, Key: "D"})
	s.Key(KeyEvent{Command: true, Key: "D"})
	if len(st.Selections()) != 2 {
		t.Fatal(st.Selections())
	}
	s.TextInput("x")
	if st.Text.String() != "x\nx\nabc" {
		t.Fatal(st.Text.String())
	}
	s.Key(KeyEvent{Key: "/", Command: true})
	if st.Text.String() != "// x\n// x\nabc" {
		t.Fatal(st.Text.String())
	}
	s.Key(KeyEvent{Key: "/", Command: true})
	s.Key(KeyEvent{Key: "Home"})
	s.Key(KeyEvent{Key: "Tab"})
	if st.Text.String() != "\tx\n\tx\nabc" {
		t.Fatal(st.Text.String())
	}
	s.Key(KeyEvent{Key: "Tab", Shift: true})
	s.Key(KeyEvent{Key: "Right"})
	if st.Text.String() != "x\nx\nabc" || len(st.Selections()) != 2 {
		t.Fatal(st.Selections(), st.Text.String())
	}
	build()
	at, ok := s.NativeTextRect(6)
	if !ok {
		t.Fatal("missing point")
	}
	for _, kind := range []string{"down", "up"} {
		s.Pointer(PointerEvent{X: at.X, Y: at.Y + 4, Kind: kind, Alt: true})
	}
	if len(st.Selections()) != 3 {
		t.Fatal("alt click", st.Selections())
	}
}
func TestEditorTransactionsAtomic(t *testing.T) {
	st := &CodeEditorState{Text: NewTextBuffer("a\nb\nc\n👩‍💻")}
	snap := st.Text.Snapshot()
	if st.SetSelections(CodeSelection{7, 7}) {
		t.Fatal("split cluster")
	}
	if !st.SetSelections(CodeSelection{1, 4}, CodeSelection{2, 5}, CodeSelection{1, 4}) || !slices.Equal(st.Selections(), []CodeSelection{{1, 5}}) {
		t.Fatal(st.Selections())
	}
	for _, edits := range [][]CodeEdit{{{0, 2, ""}, {1, 3, ""}}, {{0, 0, "ok"}, {7, 20, "bad"}}, {{-1, 0, "x"}}, {{0, 1, "\xff"}}} {
		if !errors.Is(st.ApplyEdits(snap, edits), ErrInvalidEdit) || !snap.Same(st.Text.Snapshot()) || st.Text.Undo() {
			t.Fatal(edits)
		}
	}
	if err := st.ApplyEdits(snap, []CodeEdit{{4, 5, "Z"}, {0, 1, "XY"}}); err != nil || st.Text.String() != "XY\nb\nZ\n👩‍💻" {
		t.Fatal(err, st.Text.String())
	}
	if !errors.Is(st.ApplyEdits(snap, []CodeEdit{{0, 1, "bad"}}), ErrStaleEdit) || !st.Text.Undo() || !st.Text.Snapshot().Same(snap) {
		t.Fatal("stale/undo")
	}
}
func BenchmarkEditorBatchEdits100K(b *testing.B) {
	st := &CodeEditorState{Text: NewTextBuffer(strings.Repeat("value\n", 100000))}
	selections := make([]CodeSelection, 64)
	for i := range selections {
		selections[i] = CodeSelection{i * 9000, i*9000 + 5}
	}
	st.SetSelections(selections...)
	b.ReportAllocs()
	for b.Loop() {
		if err := st.ReplaceSelections("项"); err != nil || !st.Text.Undo() {
			b.Fatal(err)
		}
	}
}
