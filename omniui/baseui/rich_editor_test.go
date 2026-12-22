package baseui

import (
	"slices"
	"testing"
)

func TestRichEditorSelectionAndHistory(t *testing.T) {
	s := NewRichEditor("aaa")
	b := s.Text
	b.Limit = 5
	b.Select(1, 0)
	s.ToggleFormat("bold")
	if err := s.SetLink("https://example.org/"); err != nil {
		t.Fatal(err)
	}
	linked := []TextSpan{{Text: "a", Bold: true, Link: "https://example.org/"}}
	if got := s.SelectionSpans(); !slices.Equal(got, linked) {
		t.Fatal(got)
	}
	b.Replace("") // deleting one of several identical characters
	if got := s.Spans(); !slices.Equal(got, []TextSpan{{Text: "aa"}}) {
		t.Fatal(got)
	}
	if !s.Undo() || s.Text != b || b.Limit != 5 || !slices.Equal(s.SelectionSpans(), linked) {
		t.Fatal(s.Spans())
	}
	if a, c := b.Selection(); a != 1 || c != 0 {
		t.Fatalf("restored %d:%d", a, c)
	}
	if !s.Undo() || !s.Spans()[0].Bold || s.Spans()[0].Link != "" || !s.Redo() || !s.Redo() || b.String() != "aa" {
		t.Fatal(s.Spans())
	}
	b.Select(0, 2)
	replace := []TextSpan{{Text: "a", Italic: true}, {Text: "a", Strike: true}}
	if err := s.ReplaceSelection(replace); err != nil || !slices.Equal(s.Spans(), replace) || !s.Undo() || len(s.Spans()) != 1 || !s.Redo() || !slices.Equal(s.Spans(), replace) {
		t.Fatal(err, s.Spans())
	}
	b.Select(2, 0)
	if err := s.ReplaceSelection([]TextSpan{{Text: "中文", Code: true, Monospace: true}, {Text: "👩‍💻", Link: "mailto:a@example.org"}}); err != nil || b.String() != "中文👩‍💻" || !s.Undo() || !slices.Equal(s.Spans(), replace) {
		t.Fatal(err, s.Spans())
	}
	b.Select(1, 2)
	s.ToggleFormat("italic")
	if s.Redo() {
		t.Fatal("redo survived a divergent edit")
	}
}

func TestRichEditorRejectsInvalidFragmentAtomically(t *testing.T) {
	s := NewRichEditor("hi")
	b := s.Text
	b.Limit = 2
	b.Select(0, 2)
	changes := 0
	s.onChange = func([]TextSpan) { changes++ }
	for _, bad := range []string{"javascript:alert(1)", "/path", "data:text/html,dummy", "https://", "https://a@host", "https://ex ample.org", "https://example.org\n"} {
		if s.SetLink(bad) == nil || s.ReplaceSelection([]TextSpan{{Text: "x", Link: bad}}) == nil {
			t.Fatal(bad)
		}
	}
	for _, bad := range []string{"\xff", "123"} {
		if s.ReplaceSelection([]TextSpan{{Text: bad}}) == nil {
			t.Fatal(bad)
		}
	}
	b.SetComposition("好")
	s.ToggleFormat("bold")
	if s.SetLink("https://example.org") == nil || s.ReplaceSelection(nil) == nil || b.Composition() != "好" {
		t.Fatal("marked text changed")
	}
	b.CancelComposition()
	if s.Undo() || changes != 0 || b.Selected() != "hi" {
		t.Fatal(changes, b.Selected())
	}
	if err := s.ReplaceSelection([]TextSpan{{Text: "o", Bold: true}, {Text: "k", Code: true}}); err != nil || changes != 1 || !s.Undo() || b.Selected() != "hi" || changes != 2 {
		t.Fatal(changes, b.String(), err)
	}
}

func TestRichTypingMarksAndReplacement(t *testing.T) {
	s := NewRichEditor("plain bold")
	b := s.Text
	b.Select(6, 10)
	s.ToggleFormat("bold")
	b.Replace("strong")
	if spans := s.Spans(); len(spans) != 2 || spans[1].Text != "strong" || !spans[1].Bold {
		t.Fatal(spans)
	}
	if !s.SetTypingFormat(TextFormat{Italic: true}) {
		t.Fatal("typing")
	}
	b.Replace("X")
	b.Replace("Y")
	if spans := s.Spans(); len(spans) != 3 || !spans[2].Italic || spans[2].Text != "XY" {
		t.Fatal(spans)
	}
	if !s.SetTypingFormat(TextFormat{Code: true}) {
		t.Fatal("typing")
	}
	a, c := b.Selection()
	b.Select(0, 0)
	b.Select(a, c)
	b.Replace("Z")
	if spans := s.Spans(); len(spans) != 3 || !spans[2].Italic || spans[2].Text != "XYZ" {
		t.Fatal(spans)
	}
}
