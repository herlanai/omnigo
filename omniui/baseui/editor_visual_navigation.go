package baseui

import (
	"math"
	"strings"

	"golang.org/x/image/font"
)

// The native host uses UTF-16, the rope indexes bytes and the public
// selection model uses runes. Convert at row boundaries, before hit tests.
type editorView struct {
	metrics *Surface
	e       *Element
	doc     TextSnapshot
	rich    []richEditorRow
	code    []codeVisualLine
	count   int
	width   float64
}

func (m *Surface) editorView(e *Element, doc TextSnapshot, width float64) editorView {
	v := editorView{metrics: m, e: e, doc: doc, count: doc.LineCount(), width: width}
	if e.richEditor != nil {
		v.rich = e.richEditor.rows(max(1, width-24))
		v.count = len(v.rich)
	} else if o := e.codeConfig; o != nil && (o.SoftWrap || o.foldState != nil && len(o.foldState.Folded) > 0) {
		source := e.buffer.String()
		if !doc.Same(e.buffer.document) {
			source = doc.String()
		}
		v.code = codeRowsAt(e, source, width, m)
		v.count = len(v.code)
	}
	return v
}

func (v editorView) segment(i int) (start int, text string) {
	a, z := v.doc.LineStart(i), v.doc.LineEnd(i)
	if v.code != nil {
		a, z = v.code[i].Start, v.code[i].End
	}
	if z > a && z < v.doc.Len() && v.doc.ByteAt(z-1) == '\r' && v.doc.ByteAt(z) == '\n' {
		z--
	}
	return v.doc.RuneOffset(a), v.doc.Slice(a, z)
}
func (v editorView) row(i int, force bool) (editorRow, bool) {
	if v.rich != nil {
		return v.e.richEditor.visibleRow(v.rich[i]), true
	}
	start, text := v.segment(i)
	var levels string
	if v.code != nil {
		levels = v.code[i].levels
	}
	if !force && levels == "" && !editorSpecial(v.e, text) {
		return editorRow{}, false
	}
	return editorRow{start, v.metrics.editorFragment(v.e, text, levels)}, true
}
func (v editorView) rowAt(at int) int {
	if v.rich != nil {
		return v.e.richEditor.rowAt(v.rich, at)
	}
	pos := v.doc.FromRune(at)
	if v.code != nil {
		return codeCaretRow(v.code, pos, v.e.buffer)
	}
	return v.doc.LineOf(pos)
}
func (v editorView) coordinates(r Rect) (top, h float64) {
	if v.rich != nil {
		return r.Y + 8, richEditHeight
	}
	h = codeLineHeight(v.e, v.metrics)
	if v.e.kind == InputKind {
		return r.Y + (r.H-h)/2, h
	}
	return r.Y + codeTextTop(v.e), h
}
func (v editorView) left(r Rect, row editorRow, caret int) float64 {
	inset := inputTextInset(v.e)
	x := r.X + inset
	if v.e.kind == InputKind {
		x -= max(0, row.line.stop(caret-row.start, v.e.buffer.affinity.trailing).x-(r.W-2*inset))
	}
	return x
}

func (v editorView) hit(r Rect, x, y float64, caret int) (editorStop, bool) {
	top, h := v.coordinates(r)
	i := max(0, min(v.count-1, int((y-top)/h)))
	row, ok := v.row(i, false)
	if !ok {
		return editorStop{}, false
	}
	stop := row.line.hit(x - v.left(r, row, caret))
	stop.at += row.start
	return stop, true
}
func (v editorView) caretRect(r Rect, at, caret int) (Rect, bool) {
	i := v.rowAt(at)
	row, ok := v.row(i, false)
	if !ok {
		return Rect{}, false
	}
	top, h := v.coordinates(r)
	stop := row.line.stop(max(0, min(row.line.n, at-row.start)), v.e.buffer.affinity.trailing && at == caret)
	return Rect{v.left(r, row, caret) + stop.x, top + float64(i)*h, 1, h}, true
}

func (s *Surface) editorPointer(item entry, x, y float64, extend bool) bool {
	e := item.element
	if e.password || e.selectableText || e.otpLength > 0 || e.inputMethod {
		return false
	}
	b := e.buffer
	metrics := s.textSurface(e)
	v := metrics.editorView(e, b.document, item.bounds.W)
	stop, ok := v.hit(item.bounds, x, y, b.caret)
	if !ok {
		return false
	}
	anchor := stop.at
	if extend {
		anchor = b.anchor
	}
	b.Select(anchor, stop.at)
	b.affinity.trailing = stop.trailing
	return true
}

func (s *Surface) visualKey(item entry, ev KeyEvent) bool {
	e := item.element
	if e.codeConfig != nil || e.password || e.selectableText || e.otpLength > 0 || e.inputMethod || ev.Up || ev.Alt || ev.Ctrl || e.buffer.composition != "" {
		return false
	}
	key := strings.ToLower(ev.Key)
	if !editorMotion(key) {
		return false
	}
	metrics := s.textSurface(e)
	v := metrics.editorView(e, e.buffer.document, item.bounds.W)
	return v.navigate(key, ev.Shift, ev.Command || ev.Super, 1)
}
func editorMotion(key string) bool {
	switch key {
	case "left", "right", "up", "down", "home", "end", "pageup", "pagedown":
		return true
	}
	return false
}

func (s *CodeEditorState) visualKey(edit *Element, o CodeEditorOptions, key string, shift, primary bool, width, lineHeight, viewportHeight float64) bool {
	if edit == nil || !editorMotion(key) {
		return false
	}
	doc := s.Text.document
	// Horizontal movement on ordinary code stays on the direct rope path.
	if key == "left" || key == "right" || key == "home" || key == "end" {
		if !editorSpecial(edit, doc.Line(doc.LineOf(doc.FromRune(s.Text.caret)))) {
			return false
		}
	}
	face := codeEditorFace(o, o.FontSize)
	defer face.Close()
	metrics := &Surface{face: face}
	v := metrics.editorView(edit, doc, width)
	if v.navigate(key, shift, primary, max(1, int(viewportHeight/lineHeight)-1)) {
		s.revealCaret = true
		s.goalValid = false
		s.navigationCaret = s.Text.caret
		return true
	}
	return false
}

func (v editorView) navigate(key string, shift, primary bool, page int) bool {
	b := v.e.buffer
	a, c := b.Selection()
	i := v.rowAt(c)
	next := i
	switch key {
	case "up":
		next--
	case "down":
		next++
	case "pageup":
		next -= page
	case "pagedown":
		next += page
	}
	vertical := next != i
	if vertical && primary {
		return false
	}
	next = max(0, min(v.count-1, next))
	row, ok := v.row(i, false)
	var target editorRow
	if vertical {
		var special bool
		target, special = v.row(next, ok)
		if !special && !ok {
			return false
		}
		if !ok {
			row, _ = v.row(i, true)
		}
	} else if !ok {
		return false
	}
	from := row.line.stop(c-row.start, b.affinity.trailing)
	stop := from
	goal := from.x
	switch {
	case vertical:
		if b.affinity.goal {
			goal = b.affinity.x
		}
		row = target
		stop = row.line.hit(goal)
	case key == "home" || key == "end" || primary:
		stop = row.line.extreme(key == "right" || key == "end")
	default:
		right := key == "right"
		if a != c && !shift {
			if a >= row.start && a <= row.end() {
				other := row.line.stop(a-row.start, false)
				if right == (other.x > from.x) {
					stop = other
				}
			} else {
				pos := min(a, c)
				if right != row.line.rtl {
					pos = max(a, c)
				}
				b.Select(pos, pos)
				return true
			}
		} else if dest, ok := row.line.move(from.x, right); ok {
			stop = dest
		} else {
			j := i + 1
			if right == row.line.rtl {
				j = i - 1
			}
			if j >= 0 && j < v.count {
				row, _ = v.row(j, true)
				stop = row.line.extreme((j < i) != row.line.rtl)
			}
		}
	}
	pos := row.start + stop.at
	if !shift {
		a = pos
	}
	b.Select(a, pos)
	b.affinity = editorAffinity{trailing: stop.trailing, goal: vertical, x: goal}
	return true
}

func codeCaretAdvance(e *Element, face font.Face, text string, at int) float64 {
	at = max(0, min(at, len(text)))
	if editorSpecial(e, text) {
		m := Surface{face: face}
		line := m.editorLine(e, text)
		return line.stop(len([]rune(text[:at])), e.buffer.affinity.trailing).x
	}
	return math.Max(0, float64(font.MeasureString(face, codeExpanded(text[:at], 0)))/64)
}

// At a soft wrap, one logical position belongs to both visual rows.
// Retain the edge clicked or reached by keyboard motion.
func codeCaretRow(rows []codeVisualLine, at int, b *TextBuffer) int {
	i := codeRowForOffset(rows, at)
	if i > 0 && b.affinity.trailing && b.composition == "" && b.document.FromRune(b.caret) == at && rows[i].Start == at && rows[i-1].End == at {
		return i - 1
	}
	return i
}
