package baseui

import (
	"golang.org/x/image/font"
	"maps"
)

// Visual rows are shared by measurement, paint, native IME geometry and pointer
// hit testing. State keys include all wrapping and folding inputs; source is the
// virtual document during composition, so marked text never uses committed rows.
type codeMeasuredLine struct {
	text  string
	width float64
}

type codeVisualCache struct {
	source, family string
	size, width    float64
	folded         map[int]bool
	rows           []codeVisualLine
}

func (s *CodeEditorState) visualRows(source string, width float64, o CodeEditorOptions, face font.Face) []codeVisualLine {
	if width >= 1e20 {
		width = 1e20
	}
	c := &s.visualCache
	if c.rows != nil && c.source == source && c.family == o.FontFamily && c.size == o.FontSize && c.width == width && maps.Equal(c.folded, s.Folded) {
		return c.rows
	}
	rows := filterCodeFolds(codeVisualLines(source, width, face), s)
	*c = codeVisualCache{source: source, family: o.FontFamily, size: o.FontSize, width: width, folded: maps.Clone(s.Folded), rows: rows}
	return rows
}
