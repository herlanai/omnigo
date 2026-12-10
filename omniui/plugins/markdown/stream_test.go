package markdown

import (
	"fmt"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/yuin/goldmark/ast"
	"strings"
	"testing"
)

func fingerprint(d *Document) string {
	var b strings.Builder
	ast.Walk(d.root, func(n ast.Node, enter bool) (ast.WalkStatus, error) {
		if enter {
			fmt.Fprintf(&b, "(%s:%q", n.Kind(), n.Text(d.source))
			switch v := n.(type) {
			case *ast.Link:
				fmt.Fprintf(&b, " link=%q", v.Destination)
			case *ast.FencedCodeBlock:
				fmt.Fprintf(&b, " code=%q", v.Lines().Value(d.source))
			}
		} else {
			b.WriteByte(')')
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}
func TestStreamingMatchesFullParse(t *testing.T) {
	samples := []string{"First **bold** paragraph.\n\nSecond _italic_ 中文.\n\nThird ~~strike~~ tail", "First paragraph.\n\n[label][ref]\n\n[ref]: https://example.com", "First paragraph.\n\n```go\ncode\n```\n\nAfter", "First paragraph.\n\nTitle\n-----\n", "First paragraph.\n\n- a\n- b\n", "First paragraph.\n\n<div>\nhtml\n</div>", "First paragraph.\n\nName | Value\n---|---\na | b\n"}
	for _, source := range samples {
		var state State
		for i := 1; i <= len(source); i++ {
			part := source[:i]
			if _, err := state.View("doc", part, Options{}); err != nil {
				t.Fatal(err)
			}
			want, err := Parse(part)
			if err != nil {
				t.Fatal(err)
			}
			if a, b := fingerprint(state.doc), fingerprint(want); a != b {
				t.Fatalf("source=%q\ngot %s\nwant %s", part, a, b)
			}
		}
	}
}
func TestAppendParagraphsPreservesCompletedNodeAndFallsBack(t *testing.T) {
	var s State
	s.View("md", "First **bold**.\n\nTail", Options{})
	first := s.doc.root.FirstChild()
	s.View("md", "First **bold**.\n\nTail more", Options{})
	if s.doc.root.FirstChild() != first {
		t.Fatal("completed node reparsed")
	}
	s.View("md", "Changed **bold**.\n\nTail more", Options{})
	if s.doc.root.FirstChild() == first {
		t.Fatal("middle edit kept stale node")
	}
	surface, _ := ui.NewSurface(600, 400, ui.NewTheme(false))
	defer surface.Close()
	view, _ := s.View("md", "Changed **bold**.\n\nTail more", Options{})
	if err := surface.Mount(view); err != nil {
		t.Fatal(err)
	}
	if _, err := surface.Render(); err != nil {
		t.Fatal(err)
	}
}
