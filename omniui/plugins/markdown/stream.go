package markdown

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// Reuse only self-contained root blocks followed by a blank line. References,
// lazy list continuations and HTML can change earlier interpretation. Stop at
// the first ambiguous block and let the full parser handle the entire suffix.
// A paragraph may contain inline markup but cannot start with a block marker.
func stableBlock(part string, n ast.Node) bool {
	if part == "" || !utf8.ValidString(part) || strings.ContainsAny(part, "\r\t") {
		return false
	}
	switch n.(type) {
	case *ast.Paragraph:
		if strings.ContainsAny(part, "[<") {
			return false
		}
		for line := range strings.SplitSeq(part, "\n") {
			r, _ := utf8.DecodeRuneInString(line)
			if !unicode.IsLetter(r) {
				return false
			}
		}
		return true
	case *ast.Heading:
		return strings.HasPrefix(part, "#") && !strings.ContainsAny(part, "\n[<")
	case *ast.FencedCodeBlock:
		// Accept only unindented three-character fences with a complete closing
		// line. An internal blank line or a longer fence simply disables reuse.
		if !strings.HasPrefix(part, "~~~") && !strings.HasPrefix(part, "```") {
			return false
		}
		fence := part[:3]
		first, rest, ok := strings.Cut(part, "\n")
		if !ok || strings.Contains(first[3:], fence[:1]) {
			return false
		}
		for line := range strings.SplitSeq(rest, "\n") {
			if strings.HasPrefix(strings.TrimLeft(line, " "), fence) {
				return line == fence && rest == fence
			}
			_, rest, _ = strings.Cut(rest, "\n")
		}
	}
	return false
}

func (s *State) appendParagraphs(source string) (*Document, bool) {
	old := s.doc
	if old == nil || len(source) <= len(old.source) || !strings.HasPrefix(source, string(old.source)) {
		return nil, false
	}
	boundary := 0
	var prefix []ast.Node
	for n := old.root.FirstChild(); n != nil; n = n.NextSibling() {
		// The separator must already have been seen on the previous frame.
		next := strings.Index(source[boundary:len(old.source)], "\n\n")
		if next < 0 || !stableBlock(source[boundary:boundary+next], n) {
			break
		}
		boundary += next + 2
		prefix = append(prefix, n)
	}
	if len(prefix) == 0 {
		return nil, false
	}
	data := append(old.source, source[len(old.source):]...)
	reader := text.NewReader(data)
	reader.Advance(boundary)
	root := s.parser.Parser().Parse(reader)
	// Validate before moving any nodes. A failed append must leave the
	// last successfully displayed document intact, including all its children.
	count, depth := 0, 0
	valid := true
	visit := func(_ ast.Node, enter bool) (ast.WalkStatus, error) {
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
	}
	ast.Walk(root, visit)
	for _, n := range prefix {
		if !valid {
			return nil, false
		}
		depth = 1
		ast.Walk(n, visit)
	}
	if !valid {
		return nil, false
	}
	first := root.FirstChild()
	for _, n := range prefix {
		old.root.RemoveChild(old.root, n)
		if first == nil {
			root.AppendChild(root, n)
		} else {
			root.InsertBefore(root, first, n)
		}
	}
	return &Document{source: data, root: root, builds: 1}, true
}
