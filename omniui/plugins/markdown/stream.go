package markdown

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"strings"
	"unicode"
	"unicode/utf8"
)

// paragraphStream permits only independent prose blocks. Anything that can
// introduce global references or change block interpretation uses full parsing.
// This intentionally excludes lists, fences, tables, HTML and link syntax.
func paragraphStream(source string) bool {
	if strings.ContainsAny(source, "[]`<>|\\\t\r") {
		return false
	}
	start := true
	indent := 0
	for _, r := range source {
		if r == '\n' {
			start = true
			indent = 0
			continue
		}
		if start {
			if r == ' ' {
				indent++
				if indent >= 4 {
					return false
				}
				continue
			}
			if !unicode.IsLetter(r) {
				return false
			}
			start = false
		}
	}
	return utf8.ValidString(source)
}
func (s *State) appendParagraphs(source string) (*Document, bool) {
	old := s.doc
	if old == nil || len(source) <= len(old.source) || !strings.HasPrefix(source, string(old.source)) || !paragraphStream(source) {
		return nil, false
	}
	boundary := strings.LastIndex(string(old.source), "\n\n")
	if boundary < 0 {
		return nil, false
	}
	boundary += 2
	data := []byte(source)
	reader := text.NewReader(data)
	reader.Advance(boundary)
	root := s.parser.Parser().Parse(reader)
	// Check before mutating the old tree: only complete paragraph blocks qualify.
	var prefix []ast.Node
	for n := old.root.FirstChild(); n != nil; n = n.NextSibling() {
		p, ok := n.(*ast.Paragraph)
		if !ok {
			return nil, false
		}
		if p.Lines().Len() == 0 {
			return nil, false
		}
		if p.Lines().At(p.Lines().Len()-1).Stop > boundary {
			break
		}
		prefix = append(prefix, n)
	}
	if len(prefix) == 0 {
		return nil, false
	}
	spans := make(map[inlineKey][]ui.TextSpan, len(prefix))
	first := root.FirstChild()
	for _, n := range prefix {
		old.root.RemoveChild(old.root, n)
		if first == nil {
			root.AppendChild(root, n)
		} else {
			root.InsertBefore(root, first, n)
		}
		for _, bold := range []bool{false, true} {
			key := inlineKey{n, bold}
			if value, ok := old.spans[key]; ok {
				spans[key] = value
			}
		}
	}
	doc := &Document{source: data, root: root, spans: spans, builds: 1}
	// The same source/AST limits apply to the incremental result.
	count, depth := 0, 0
	valid := true
	ast.Walk(root, func(_ ast.Node, enter bool) (ast.WalkStatus, error) {
		if enter {
			count++
			depth++
			if count > 20000 || depth > 64 {
				valid = false
				return ast.WalkStop, nil
			}
		} else {
			depth--
		}
		return ast.WalkContinue, nil
	})
	if !valid {
		return nil, false
	}
	return doc, true
}
