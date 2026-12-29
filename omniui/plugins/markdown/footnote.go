package markdown

import (
	"fmt"
	"strings"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	ext "github.com/yuin/goldmark/extension/ast"
)

// Reserved schemes cannot come from Markdown links because SafeLink
// rejects them. These identifiers are never sent to an external opener.
const (
	footnotePrefix  = "footnote:"
	referencePrefix = "reference:"
)

type footnoteJump struct {
	doc      *Document
	id, link string
}

func isFootnote(link string) bool {
	return strings.HasPrefix(link, footnotePrefix) || strings.HasPrefix(link, referencePrefix)
}

func footnoteDestination(link string) string {
	if key, ok := strings.CutPrefix(link, footnotePrefix); ok {
		return referencePrefix + key
	}
	if key, ok := strings.CutPrefix(link, referencePrefix); ok {
		return footnotePrefix + key
	}
	return ""
}

func backlink(v *ext.FootnoteBacklink) ui.TextSpan {
	label := " ↩"
	if v.RefCount > 1 {
		label = fmt.Sprintf(" ↩%d", v.RefIndex+1)
	}
	return ui.TextSpan{Text: label, Link: fmt.Sprintf("%s%d-%d", referencePrefix, v.Index, v.RefIndex+1)}
}
