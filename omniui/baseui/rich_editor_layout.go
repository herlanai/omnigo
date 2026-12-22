package baseui

import (
	"math"
	"sort"
	"strings"
	"unicode/utf8"
)

const richEditHeight = 22.
const richEditSize = 14.

type editorRow struct {
	start int // rune offset of the first logical cluster
	line  *editorLine
}

func (r editorRow) end() int { return r.start + r.line.n }

// Keep the row index independent of glyph lifetime. A long document
// should only retain the bounded visual cache, never one mask per line.
type richEditorRow struct {
	start, styleStart, styleIndex int
	text, levels                  string
}

func (s *RichEditorState) visibleRow(r richEditorRow) editorRow {
	a := r.start - r.styleStart
	marks := richRange(nil, s.layout.styles[r.styleIndex:], a, a+utf8.RuneCountInString(r.text))
	return editorRow{r.start, s.Text.visualLine(editorLineKey{text: r.text, size: richEditSize, rich: true, levels: r.levels}, nil, marks)}
}

type richEditorLayout struct {
	styles             []richRun
	version            uint64
	width              float64
	marked             string
	markStart, markEnd int
	rows               []richEditorRow
}

func (s *RichEditorState) rowAt(rows []richEditorRow, at int) int {
	row := max(0, sort.Search(len(rows), func(i int) bool { return rows[i].start > at })-1)
	if row > 0 && rows[row].start == at && s.Text.caret == at && s.Text.affinity.trailing && s.Text.composition == "" {
		prev := rows[row-1]
		if prev.start+utf8.RuneCountInString(prev.text) == at {
			return row - 1
		}
	}
	return row
}

func (s *RichEditorState) rows(width float64) []richEditorRow {
	b := s.Text
	a, z := 0, 0
	if b.composition != "" {
		a, z = min(b.anchor, b.caret), max(b.anchor, b.caret)
	}
	prev := &s.layout
	if prev.rows != nil && prev.version == b.shapeVersion && prev.width == width && prev.marked == b.composition && prev.markStart == a && prev.markEnd == z {
		return prev.rows
	}
	text := s.previous
	styles := s.formats
	if b.composition != "" {
		text, _ = codeVirtualDocument(b)
		styles = s.splice(a, z, []richRun{{utf8.RuneCountInString(b.composition), s.insertionMark(a, z)}})
	}
	rows := prev.rows[:0]
	clear(prev.rows)
	// Walk the style runs once. Glyphs and bidi ordering are cached by
	// line content and marks, including across revisions of the document.
	offset, styleStart, styleIndex := 0, 0, 0
	var marks []richRun
	var faces editorFaces
	defer faces.close()
	advanceStyle := func(at int) {
		for styleIndex < len(styles) && styleStart+styles[styleIndex].length <= at {
			styleStart += styles[styleIndex].length
			styleIndex++
		}
	}
	for raw := range strings.SplitSeq(text, "\n") {
		n := utf8.RuneCountInString(raw)
		raw = strings.TrimSuffix(raw, "\r")
		advanceStyle(offset)
		begin := offset - styleStart
		marks = richRange(marks[:0], styles[styleIndex:], begin, begin+utf8.RuneCountInString(raw))
		line := b.layoutEditorLine(editorLineKey{text: raw, size: richEditSize, rich: true}, nil, marks, &faces)
		line.wrap(raw, width, func(a, z, start int, levels string) {
			advanceStyle(offset + start)
			rows = append(rows, richEditorRow{offset + start, styleStart, styleIndex, raw[a:z], levels})
		})
		offset += n + 1
	}
	*prev = richEditorLayout{styles, b.shapeVersion, width, b.composition, a, z, rows}
	return rows
}

func (s *RichEditorState) measure(width, height float64) (float64, float64) {
	rows := s.rows(max(1, width-24))
	b := s.Text
	at := b.caret
	if b.composition != "" {
		text, pos := codeVirtualDocument(b)
		at = utf8.RuneCountInString(text[:pos])
	}
	if !s.viewportSeen || at != s.viewportCaret || s.viewportWidth != width || !s.viewportDocument.Same(s.document) || s.viewportComposition != b.composition {
		s.viewportSeen = true
		s.viewportWidth = width
		s.viewportDocument = s.document
		s.viewportCaret = at
		s.viewportComposition = b.composition
		top := 8 + float64(s.rowAt(rows, at))*richEditHeight
		s.Scroll.Y = max(0, min(top-4, max(s.Scroll.Y, top+richEditHeight+4-height)))
	}
	return width, max(height, float64(len(rows))*richEditHeight+16)
}

func (s *RichEditorState) linkAt(item entry, x, y float64) (string, bool) {
	if s.OnLink == nil || s.Text.composition != "" {
		return "", false
	}
	rows := s.rows(max(1, item.bounds.W-24))
	row := int(math.Floor((y - item.bounds.Y - 8) / richEditHeight))
	if row < 0 || row >= len(rows) {
		return "", false
	}
	x -= item.bounds.X + 12
	for _, c := range s.visibleRow(rows[row]).line.cells {
		if c.style.link != "" && x >= c.x && x < c.x+c.w {
			return c.style.link, true
		}
	}
	return "", false
}
