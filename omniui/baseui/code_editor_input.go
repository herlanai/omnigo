package baseui

import (
	"golang.org/x/image/font"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

func codeWord(r rune) int {
	if unicode.IsSpace(r) {
		return 0
	}
	if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
		return 1
	}
	return 2
}
func codeWordBoundary(r []rune, at, direction int) int {
	if direction < 0 {
		for at > 0 && codeWord(r[at-1]) == 0 {
			at--
		}
		if at > 0 {
			class := codeWord(r[at-1])
			for at > 0 && codeWord(r[at-1]) == class {
				at--
			}
		}
	} else {
		if at < len(r) {
			class := codeWord(r[at])
			for at < len(r) && codeWord(r[at]) == class {
				at++
			}
		}
		for at < len(r) && codeWord(r[at]) == 0 {
			at++
		}
	}
	return at
}
func codeLineRange(r []rune, at int) (int, int) {
	a, z := at, at
	for a > 0 && r[a-1] != '\n' {
		a--
	}
	for z < len(r) && r[z] != '\n' {
		z++
	}
	return a, z
}
func (s *CodeEditorState) selectCaret(anchor, caret int, extend bool) {
	if !extend {
		anchor = caret
	}
	s.Text.Select(anchor, caret)
	s.navigationCaret = caret
	s.revealCaret = true
}
func (s *CodeEditorState) codeKey(ev KeyEvent, o CodeEditorOptions, edit *Element, width, lineHeight, viewportHeight float64) bool {
	if ev.Up {
		return false
	}
	if (len(s.Text.extra) > 0 || ev.Alt || ev.Command || ev.Super) && s.multiKey(ev, o, edit, width, lineHeight, viewportHeight) {
		return true
	}
	key := strings.ToLower(ev.Key)
	doc := s.Text.Snapshot()
	n := doc.Summary().Runes
	a, c := s.Text.Selection()
	// Most keys only need the caret and the document length. Use the rope
	// index for line commands, without decoding the entire file as runes.
	lineRange := func() (int, int) {
		line := doc.LineOf(doc.FromRune(c))
		start, end := doc.LineStart(line), doc.LineEnd(line)
		if end > start && end < doc.Len() && doc.ByteAt(end-1) == '\r' {
			end--
		}
		return doc.RuneOffset(start), doc.RuneOffset(end)
	}
	word := func(direction int) int {
		at := codeWordBoundary([]rune(s.Text.String()), c, direction)
		snap := s.Text.snapGrapheme(at)
		if direction < 0 && snap > at {
			return s.Text.prevGrapheme(at)
		}
		if direction > 0 && snap < at {
			return s.Text.nextGrapheme(at)
		}
		return snap
	}
	primary := ev.Command || ev.Super
	if c != s.navigationCaret {
		s.goalValid = false
	}
	change := func() {
		s.goalValid = false
		s.revealCaret = true
		if o.OnChange != nil {
			o.OnChange(s.Text.String())
		}
	}
	insert := func(value string) {
		if o.ReadOnly {
			return
		}
		s.Text.Replace(value)
		change()
	}
	if (primary || ev.Ctrl) && !ev.Alt && !ev.Shift && key == "/" {
		prefix := lineCommentPrefix(o.Language)
		if prefix == "" {
			return false
		}
		if !o.ReadOnly && s.toggleLineComments([]rune(s.Text.String()), a, c, prefix) {
			change()
		}
		return true
	}
	if primary {
		switch key {
		case "home":
			s.goalValid = false
			s.selectCaret(a, 0, ev.Shift)
			return true
		case "end":
			s.goalValid = false
			s.selectCaret(a, n, ev.Shift)
			return true
		case "a":
			s.Text.Select(0, n)
			s.revealCaret = true
			return true
		case "z":
			if !o.ReadOnly {
				if ev.Shift {
					s.Text.Redo()
				} else {
					s.Text.Undo()
				}
				change()
			}
			return true
		}
	}
	if ev.Ctrl && !primary && !ev.Alt {
		switch key {
		case "a":
			key = "home"
		case "e":
			key = "end"
		case "b":
			key = "left"
		case "f":
			key = "right"
		case "p":
			key = "up"
		case "n":
			key = "down"
		case "h":
			key = "backspace"
		case "d":
			key = "delete"
		case "k":
			if !o.ReadOnly {
				_, target := lineRange()
				if target == c && target < n {
					target = s.Text.nextGrapheme(c)
				}
				s.Text.Select(c, target)
				insert("")
			}
			return true
		}
	}
	if !ev.Alt && s.visualKey(edit, o, key, ev.Shift, primary, width, lineHeight, viewportHeight) {
		return true
	}
	switch key {
	case "left", "right", "home", "end":
		s.goalValid = false
		target := c
		switch key {
		case "home":
			target, _ = lineRange()
		case "end":
			_, target = lineRange()
		case "left":
			if primary {
				target, _ = lineRange()
			} else if ev.Alt {
				target = word(-1)
			} else if a != c && !ev.Shift {
				target = min(a, c)
			} else {
				target = s.Text.prevGrapheme(c)
			}
		case "right":
			if primary {
				_, target = lineRange()
			} else if ev.Alt {
				target = word(1)
			} else if a != c && !ev.Shift {
				target = max(a, c)
			} else {
				target = s.Text.nextGrapheme(c)
			}
		}
		s.selectCaret(a, target, ev.Shift)
		return true
	case "up", "down", "pageup", "pagedown":
		if primary && (key == "up" || key == "down") {
			target := 0
			if key == "down" {
				target = n
			}
			s.goalValid = false
			s.selectCaret(a, target, ev.Shift)
			return true
		}
		face := codeEditorFace(o, o.FontSize)
		defer face.Close()
		source := s.Text.String()
		wrapWidth := math.Inf(1)
		if o.SoftWrap {
			wrapWidth = max(1, width-inputTextInset(edit)-12)
		}
		rows := s.visualRows(source, wrapWidth, o, face)
		caret := s.Text.Snapshot().FromRune(c)
		row := codeRowForOffset(rows, caret)
		if !s.goalValid {
			s.goalX = float64(font.MeasureString(face, codeExpanded(source[rows[row].Start:caret], 0))) / 64
			s.goalValid = true
		}
		delta := 1
		if key == "pageup" || key == "pagedown" {
			delta = max(1, int(viewportHeight/lineHeight)-1)
		}
		if key == "up" || key == "pageup" {
			delta = -delta
		}
		next := max(0, min(len(rows)-1, row+delta))
		at := rows[next].Start
		advance := 0.0
		for at < rows[next].End {
			_, n := utf8.DecodeRuneInString(source[at:])
			right := float64(font.MeasureString(face, codeExpanded(source[rows[next].Start:at+n], 0))) / 64
			if (advance+right)/2 > s.goalX {
				break
			}
			advance = right
			at += n
		}
		s.selectCaret(a, s.Text.snapGrapheme(doc.RuneOffset(at)), ev.Shift)
		return true
	case "backspace", "delete":
		if o.ReadOnly {
			return true
		}
		if a == c {
			target := c
			if key == "backspace" {
				target = s.Text.prevGrapheme(c)
				if primary {
					target, _ = lineRange()
				} else if ev.Alt {
					target = word(-1)
				}
			} else {
				target = s.Text.nextGrapheme(c)
				if primary {
					_, target = lineRange()
				} else if ev.Alt {
					target = word(1)
				}
			}
			s.Text.Select(c, target)
		}
		insert("")
		return true
	case "tab":
		if primary || ev.Ctrl || ev.Alt {
			return false
		}
		if o.ReadOnly {
			return true
		}
		if a != c || ev.Shift {
			s.indentLines(o, ev.Shift)
			change()
			return true
		}
		if o.Language == "go" {
			insert("\t")
		} else {
			start, _ := lineRange()
			column := utf8.RuneCountInString(codeExpanded(doc.Slice(doc.FromRune(start), doc.FromRune(c)), 0))
			insert(strings.Repeat(" ", 4-column%4))
		}
		return true
	case "enter":
		if primary || ev.Alt || ev.Ctrl {
			return false
		}
		start, _ := lineRange()
		prefix := doc.Slice(doc.FromRune(start), doc.FromRune(c))
		indent := prefix[:len(prefix)-len(strings.TrimLeft(prefix, " \t"))]
		insert("\n" + indent)
		return true
	}
	return false
}
func (s *CodeEditorState) indentLines(o CodeEditorOptions, outdent bool) {
	source := []rune(s.Text.String())
	a, c := s.Text.Selection()
	first, _ := codeLineRange(source, min(a, c))
	last := max(a, c)
	if last > first && last <= len(source) && source[last-1] == '\n' {
		last--
	}
	unit := "    "
	if o.Language == "go" {
		unit = "\t"
	}
	var edits []codeLineEdit
	for at := first; at <= last; {
		remove := 0
		text := unit
		if outdent {
			text = ""
			if at < len(source) && source[at] == '\t' {
				remove = 1
			} else {
				for at+remove < len(source) && remove < 4 && source[at+remove] == ' ' {
					remove++
				}
			}
		}
		if remove > 0 || text != "" {
			edits = append(edits, codeLineEdit{at, remove, text})
		}
		_, end := codeLineRange(source, at)
		if end >= len(source) {
			break
		}
		at = end + 1
	}
	s.applyLineEdits(source, edits, a, c)
}

func (s *CodeEditorState) applyLineEdits(source []rune, edits []codeLineEdit, a, c int) bool {
	if len(edits) == 0 {
		return false
	}
	if s.Text.Limit > 0 {
		size := len(source)
		for _, e := range edits {
			size += utf8.RuneCountInString(e.text) - e.remove
		}
		if size > s.Text.Limit {
			return false
		}
	}
	var next strings.Builder
	first := edits[0].at
	offset := first
	for _, e := range edits {
		next.WriteString(string(source[offset:e.at]))
		next.WriteString(e.text)
		offset = e.at + e.remove
	}
	mapOffset := func(pos int) int {
		delta := 0
		for _, e := range edits {
			if pos < e.at {
				break
			}
			if pos < e.at+e.remove {
				return e.at + delta
			}
			delta += utf8.RuneCountInString(e.text) - e.remove
		}
		return pos + delta
	}
	s.Text.ReplaceRange(first, offset, next.String())
	s.Text.Select(mapOffset(a), mapOffset(c))
	return true
}

// updateCaretViewport is invoked during editor measurement, after the real
// viewport width is known. Pure scrolling does not request a caret reveal.
func (s *CodeEditorState) updateCaretViewport(o CodeEditorOptions, edit *Element, rows []codeVisualLine, width, height, lineHeight float64) {
	a, c := s.Text.Selection()
	snapshot := s.Text.Snapshot()
	composition := s.Text.Composition()
	at := snapshot.FromRune(c)
	var source string
	if composition != "" {
		source, at = codeVirtualDocument(s.Text)
	}
	if !s.viewportSeen || a != s.viewportAnchor || c != s.viewportCaret || !s.viewportSnapshot.Same(snapshot) || composition != s.viewportComposition || at != s.viewportVirtualCaret {
		s.revealCaret = true
	}
	s.viewportSeen = true
	s.viewportAnchor, s.viewportCaret = a, c
	s.viewportSnapshot = snapshot
	s.viewportComposition = composition
	s.viewportVirtualCaret = at
	if !s.revealCaret || rows != nil && len(rows) == 0 {
		return
	}
	s.revealCaret = false
	row := snapshot.LineOf(at)
	if rows != nil {
		row = codeCaretRow(rows, at, s.Text)
	}
	top := codeTextTop(edit) + float64(row)*lineHeight
	bottom := top + lineHeight
	if top < s.Scroll.Y {
		s.Scroll.Y = top
	} else if bottom > s.Scroll.Y+height {
		s.Scroll.Y = bottom - height
	}
	if !o.SoftWrap {
		face := codeEditorFace(o, o.FontSize)
		var text string
		start := snapshot.LineStart(snapshot.LineOf(at))
		if composition != "" {
			start = rows[row].Start
			text = source[start:rows[row].End]
		} else {
			text = snapshot.Line(snapshot.LineOf(at))
		}
		x := inputTextInset(edit) + codeCaretAdvance(edit, face, text, at-start)
		face.Close()
		if x < s.Scroll.X+inputTextInset(edit) {
			s.Scroll.X = max(0, x-inputTextInset(edit))
		} else if x+8 > s.Scroll.X+width {
			s.Scroll.X = x + 8 - width
		}
	}
	s.Scroll.Y = max(0, s.Scroll.Y)
}

// codeVirtualDocument includes the uncommitted native input-method text while
// keeping the editable document and undo history unchanged.
func codeVirtualDocument(b *TextBuffer) (string, int) {
	a, c := b.Selection()
	snap := b.Snapshot()
	if b.Composition() == "" {
		return b.String(), snap.FromRune(c)
	}
	start, end := snap.FromRune(min(a, c)), snap.FromRune(max(a, c))
	_, caret, valid := rangeBytes(b.composition, b.markedSelection)
	if !valid {
		caret = len(b.composition)
	}
	return b.String()[:start] + b.composition + b.String()[end:], start + caret
}
