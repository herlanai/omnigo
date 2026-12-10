package baseui

import "testing"

func TestCanvasInputMethodCommitCancelAndGeometry(t *testing.T) {
	s, _ := NewSurface(400, 200, NewTheme(false))
	defer s.Close()
	b := NewTextBuffer("")
	var sent []string
	build := func(disabled bool) *Element {
		return Canvas("terminal", "terminal", func(*Painter, Rect) {}).Width(400).Height(200).InputMethod(b, Rect{X: 120, Y: 60, W: 8, H: 20}).OnTextInput(func(text string) { sent = append(sent, text) }).Disabled(disabled)
	}
	s.Mount(build(false))
	s.Focus("terminal")
	selected := TextRange{Location: 2}
	if err := s.EditNativeText("中文", TextRange{Location: -1}, &selected); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 0 || b.Composition() != "中文" {
		t.Fatal("preedit sent to external model")
	}
	r, ok := s.NativeTextRect(0)
	if !ok || r.X != 120 || r.Y != 60 || r.H != 20 {
		t.Fatalf("candidate anchor=%+v", r)
	}
	s.Mount(build(false))
	if b.Composition() != "中文" {
		t.Fatal("remount lost composition")
	}
	if err := s.EditNativeText("中文", TextRange{Location: -1}, nil); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || sent[0] != "中文" || b.String() != "" || b.Composition() != "" {
		t.Fatalf("commit=%v buffer=%q mark=%q", sent, b.String(), b.Composition())
	}
	s.CommitComposition()
	if len(sent) != 1 {
		t.Fatal("unmark duplicated commit")
	}
	selected = TextRange{Location: 1}
	s.EditNativeText("中", TextRange{Location: -1}, &selected)
	s.CancelComposition()
	if len(sent) != 1 {
		t.Fatal("cancel sent text")
	}
	s.Paste("paste\n")
	if len(sent) != 2 || sent[1] != "paste\n" {
		t.Fatal(sent)
	}
	s.Mount(build(true))
	s.TextInput("blocked")
	if len(sent) != 2 {
		t.Fatal("disabled canvas sent input")
	}
}

func TestCanvasPasteIsDistinctFromTypingAndComposition(t *testing.T) {
	s, _ := NewSurface(300, 100, NewTheme(false))
	defer s.Close()
	buffer := NewTextBuffer("")
	typed, pasted := "", ""
	build := func(readOnly bool) *Element {
		return Canvas("term", "term", func(*Painter, Rect) {}).InputMethod(buffer, Rect{H: 20}).OnTextInput(func(v string) { typed += v }).OnPaste(func(v string) { pasted += v }).ReadOnly(readOnly).Width(300).Height(100)
	}
	s.Mount(build(false))
	s.Focus("term")
	s.TextInput("a")
	s.Paste("line\n")
	selection := TextRange{Location: 1}
	s.EditNativeText("中", TextRange{Location: -1}, &selection)
	s.CommitComposition()
	if typed != "a中" || pasted != "line\n" {
		t.Fatalf("typed=%q pasted=%q", typed, pasted)
	}
	s.Mount(build(true))
	s.Paste("blocked")
	if pasted != "line\n" {
		t.Fatal("read-only paste was delivered")
	}
}

func TestCanvasSelectionClipboardAndPointerCapture(t *testing.T) {
	s, _ := NewSurface(300, 100, NewTheme(false))
	defer s.Close()
	var events []string
	selected := "terminal selection"
	build := func(disabled bool) *Element {
		return Canvas("term", "term", func(*Painter, Rect) {}).Width(100).Height(80).OnPointer(func(e PointerEvent, _ Rect) { events = append(events, e.Kind) }).OnCopySelection(func() string { return selected }).Disabled(disabled)
	}
	s.Mount(build(false))
	s.Pointer(PointerEvent{Kind: "down", X: 10, Y: 10})
	s.Pointer(PointerEvent{Kind: "move", X: 240, Y: 90})
	s.Pointer(PointerEvent{Kind: "up", X: 240, Y: 90})
	if len(events) != 3 || events[0] != "down" || events[2] != "up" {
		t.Fatal("pointer capture lost", events)
	}
	if got, ok := s.CopySelection(); !ok || got != selected {
		t.Fatal("custom clipboard selection lost", got)
	}
	s.Mount(build(true))
	if _, ok := s.CopySelection(); ok {
		t.Fatal("disabled custom control exported selection")
	}
}
