package richclipboard

import (
	"slices"
	"strings"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestClipboardRoundTrip(t *testing.T) {
	source := ui.NewRichEditor("")
	want := []ui.TextSpan{
		{Text: "你好<&\"\r\n😀", Link: "https://example.org/?query=a&x=b", Bold: true, Italic: true, Code: true, Strike: true, Monospace: true},
		{Text: "<script>alert(1)</script>"},
	}
	if err := source.ReplaceSelection(want); err != nil {
		t.Fatal(err)
	}
	source.Text.Select(source.Text.Snapshot().Summary().Runes, 0)
	fragment := SelectionHTML(source)
	if strings.Contains(fragment, "<script>") || !strings.Contains(fragment, "&amp;") {
		t.Fatal(fragment)
	}
	dest := ui.NewRichEditor("x")
	dest.Text.Select(0, 1)
	if err := PasteHTML(dest, fragment); err != nil || !slices.Equal(dest.Spans(), want) {
		t.Fatal(err, dest.Spans(), fragment)
	}
	if !dest.Undo() || dest.Text.Selected() != "x" || !dest.Redo() || !slices.Equal(dest.Spans(), want) {
		t.Fatal(dest.Spans())
	}
}

func TestClipboardHTMLSubset(t *testing.T) {
	s := ui.NewRichEditor("foo")
	s.Text.Select(0, 3)
	for _, bad := range []string{"\xff", "<style>body{}</style>", `<a href="javascript:bad()">Click</a>`, strings.Repeat("<div>", 70) + "x", strings.Repeat("x", 1<<20+1), strings.Repeat("<br>", 4097)} {
		if err := PasteHTML(s, bad); err == nil || s.Text.Selected() != "foo" || s.Undo() {
			t.Fatal("invalid HTML changed document", err, s.Text.String())
		}
	}
	if err := PasteHTML(s, `<div><b>hi</b><script>bad()</script><img src="https://example.org"></div><p><i>a</i><br>b</p>`); err != nil {
		t.Fatal(err)
	}
	if s.Text.String() != "hi\na\nb" || !s.Spans()[0].Bold || !s.Spans()[2].Italic {
		t.Fatal(s.Spans())
	}
}
