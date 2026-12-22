// Package richclipboard converts HTML fragments to and from RichEditorState.
// Applications own clipboard access and decide when to read or write HTML.
package richclipboard

import (
	"errors"
	"html"
	"strings"
	"unicode/utf8"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// SelectionHTML escapes the committed selection as inline HTML. A host can
// publish this alongside the plain text returned by editor.Text.Selected().
func SelectionHTML(editor *ui.RichEditorState) string {
	var b strings.Builder
	for _, span := range editor.SelectionSpans() {
		if span.Link != "" {
			b.WriteString(`<a href="`)
			b.WriteString(html.EscapeString(span.Link))
			b.WriteString(`">`)
		}
		marks := [...]struct {
			set bool
			tag string
		}{{span.Bold, "strong"}, {span.Italic, "em"}, {span.Code, "code"}, {span.Strike, "s"}, {span.Monospace, "tt"}}
		for _, mark := range marks {
			if mark.set {
				b.WriteString("<" + mark.tag + ">")
			}
		}
		value := strings.ReplaceAll(html.EscapeString(span.Text), "\r", "&#13;")
		b.WriteString(strings.ReplaceAll(value, "\n", "<br>"))
		for i := len(marks) - 1; i >= 0; i-- {
			if marks[i].set {
				b.WriteString("</" + marks[i].tag + ">")
			}
		}
		if span.Link != "" {
			b.WriteString("</a>")
		}
	}
	return b.String()
}

// PasteHTML imports text, inline formatting, links and simple line breaks as
// a single undoable edit. External resources, CSS and scripts are ignored.
// Unsupported link targets reject the entire edit. The input is limited to
// 1 MiB, 16K markup delimiters, 64 levels and 4096 text fragments.
func PasteHTML(editor *ui.RichEditorState, fragment string) error {
	if len(fragment) > 1<<20 || !utf8.ValidString(fragment) || strings.ContainsRune(fragment, 0) || strings.Count(fragment, "<") > 16384 {
		return errors.New("richclipboard: invalid or oversized HTML")
	}
	nodes, err := xhtml.ParseFragment(strings.NewReader(fragment), &xhtml.Node{Type: xhtml.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return err
	}
	var spans []ui.TextSpan
	pendingBreak := false
	var visit func(*xhtml.Node, ui.TextSpan, int) error
	visit = func(node *xhtml.Node, span ui.TextSpan, depth int) error {
		if depth > 64 || len(spans) >= 4096 {
			return errors.New("richclipboard: document too complex")
		}
		block := false
		switch node.Type {
		case xhtml.TextNode:
			span.Text = node.Data
		case xhtml.ElementNode:
			switch node.DataAtom {
			case atom.Script, atom.Style, atom.Template, atom.Iframe, atom.Object, atom.Svg, atom.Math, atom.Noscript, atom.Title:
				return nil
			case atom.Strong, atom.B:
				span.Bold = true
			case atom.Em, atom.I:
				span.Italic = true
			case atom.Code:
				span.Code = true
			case atom.S, atom.Strike, atom.Del:
				span.Strike = true
			case atom.Tt:
				span.Monospace = true
			case atom.A:
				for _, attr := range node.Attr {
					if attr.Key == "href" {
						span.Link = attr.Val
						break
					}
				}
			case atom.Br:
				span.Text = "\n"
			case atom.P, atom.Div, atom.Li, atom.Pre, atom.Blockquote, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
				block = true
				pendingBreak = true
			}
		default:
			return nil
		}
		if span.Text != "" {
			if pendingBreak && len(spans) > 0 && !strings.HasSuffix(spans[len(spans)-1].Text, "\n") && !strings.HasPrefix(span.Text, "\n") {
				spans = append(spans, ui.TextSpan{Text: "\n"})
			}
			pendingBreak = false
			if len(spans) >= 4096 {
				return errors.New("richclipboard: too many fragments")
			}
			spans = append(spans, span)
			return nil
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if err := visit(child, span, depth+1); err != nil {
				return err
			}
		}
		if block {
			pendingBreak = true
		}
		return nil
	}
	for _, node := range nodes {
		if err := visit(node, ui.TextSpan{}, 1); err != nil {
			return err
		}
	}
	if len(spans) == 0 {
		return errors.New("richclipboard: no text")
	}
	return editor.ReplaceSelection(spans)
}
