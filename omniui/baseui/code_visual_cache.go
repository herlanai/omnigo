package baseui

import (
	"maps"
	"sort"
	"strings"

	"golang.org/x/image/font"
)

// Visual rows are shared by measurement, paint, native IME geometry and pointer
// hit testing. State keys include all wrapping and folding inputs; source is the
// virtual document during composition, so marked text never uses committed rows.
type codeMeasuredLine struct {
	text  string
	width float64
	count int
}

// Keep a count for each distinct width-cache key. This lets one changed
// line shrink as well as grow, without retaining obsolete source strings.
func (s *CodeEditorState) measureDocument(source string, o CodeEditorOptions, fontKey textFaceKey) {
	snap := s.Text.Snapshot()
	composition := s.Text.Composition()
	a, c := s.Text.Selection()
	sameFont := s.measuredFont == fontKey && s.measuredShape == s.Text.shapeVersion
	if sameFont && s.measuredSnapshot.Same(snap) && s.measuredComposition == composition &&
		(composition == "" || a == s.measuredAnchor && c == s.measuredCaret) {
		return
	}
	face := codeEditorFace(o, o.FontSize)
	defer face.Close()
	var metrics *codeMeasureFace
	s.measuredLineHeight = float64(face.Metrics().Height.Ceil()) + 4
	previous := s.measuredLines
	if !sameFont {
		previous = nil
	}
	add := func(line string) {
		entry, ok := s.measuredLines[line]
		if !ok {
			entry, ok = previous[line]
			if !ok {
				expanded := codeExpanded(line, 0)
				var width float64
				if s.Text.shaper != nil {
					width = s.Text.visualLine(editorLineKey{text: line, size: o.FontSize, family: o.FontFamily, code: true}, face, nil).width
				} else if metrics != nil {
					width = float64(metrics.measureString(expanded).Ceil())
				} else {
					width = float64(font.MeasureString(face, expanded).Ceil())
				}
				entry = codeMeasuredLine{text: strings.Clone(line), width: width}
			}
			entry.count = 0
		}
		entry.count++
		s.measuredLines[entry.text] = entry
		s.measuredWidth = max(s.measuredWidth, entry.width)
	}
	change := s.cache.change
	if change != nil && sameFont && s.measuredSnapshot.Same(change.before) && s.measuredComposition == "" && composition == "" {
		old := s.measuredLines[change.before.Line(change.line)]
		old.count--
		if old.count == 0 {
			delete(s.measuredLines, old.text)
		} else {
			s.measuredLines[old.text] = old
		}
		add(snap.Slice(change.start, change.end))
		if old.count == 0 && old.width == s.measuredWidth {
			s.measuredWidth = 0
			for _, v := range s.measuredLines {
				s.measuredWidth = max(s.measuredWidth, v.width)
			}
		}
	} else {
		// The full ASCII kerning table only pays off across many lines.
		metrics = &codeMeasureFace{Face: face}
		s.measuredLines = make(map[string]codeMeasuredLine, min(len(previous), snap.LineCount()))
		s.measuredWidth = 0
		if composition == "" {
			source = s.Text.String()
		}
		for line := range strings.SplitSeq(source, "\n") {
			add(line)
		}
	}
	s.measuredFont, s.measuredSnapshot = fontKey, snap
	s.measuredShape = s.Text.shapeVersion
	s.measuredComposition, s.measuredAnchor, s.measuredCaret = composition, a, c
}

type codeVisualCache struct {
	source, family string
	shapeVersion   uint64
	size, width    float64
	folded         map[int]bool
	rows           []codeVisualLine
	committed      bool
	snapshot       TextSnapshot
}

func (s *CodeEditorState) visualRows(source string, width float64, o CodeEditorOptions, face font.Face) []codeVisualLine {
	if width >= 1e20 {
		width = 1e20
	}
	c := &s.visualCache
	sameLayout := c.rows != nil && c.shapeVersion == s.Text.shapeVersion && c.family == o.FontFamily && c.size == o.FontSize && c.width == width && maps.Equal(c.folded, s.Folded)
	committed := s.cache.valid && s.cache.snapshot.Same(s.Text.Snapshot()) &&
		len(source) == s.cache.snapshot.Len() && source == s.Text.String()
	if sameLayout && c.source == source {
		c.committed, c.snapshot = committed, s.cache.snapshot
		return c.rows
	}
	var rows []codeVisualLine
	change := s.cache.change
	if sameLayout && committed && c.committed && change != nil && c.snapshot.Same(change.before) && len(s.Folded) == 0 {
		rows = c.patchRows(source, width, face, change, s.Text)
	} else {
		rows = filterCodeFolds(s.Text.wrappedCode(source, width, face, o.FontFamily, o.FontSize), s)
	}
	*c = codeVisualCache{shapeVersion: s.Text.shapeVersion, source: source, family: o.FontFamily, size: o.FontSize, width: width, folded: maps.Clone(s.Folded), rows: rows, committed: committed, snapshot: s.cache.snapshot}
	return rows
}

// Rewrap just one logical line. Do not mutate row slices a previous caller
// might still be using. Byte-preserving edits often leave all geometry intact.
func (c *codeVisualCache) patchRows(source string, width float64, face font.Face, change *codeLineChange, b *TextBuffer) []codeVisualLine {
	delta := len(source) - len(c.source)
	if delta == 0 && width >= 1e20 {
		return c.rows
	}
	start := sort.Search(len(c.rows), func(i int) bool { return c.rows[i].Line >= change.line })
	end := sort.Search(len(c.rows), func(i int) bool { return c.rows[i].Line > change.line })
	middle := b.wrappedCode(source[change.start:change.end], width, face, c.family, c.size)
	same := delta == 0 && len(middle) == end-start
	for i := range middle {
		middle[i].Start += change.start
		middle[i].End += change.start
		middle[i].Line = change.line
		same = same && middle[i] == c.rows[start+i]
	}
	if same {
		return c.rows
	}
	rows := make([]codeVisualLine, 0, len(c.rows)+len(middle)-(end-start))
	rows = append(rows, c.rows[:start]...)
	rows = append(rows, middle...)
	for _, row := range c.rows[end:] {
		row.Start += delta
		row.End += delta
		rows = append(rows, row)
	}
	return rows
}
