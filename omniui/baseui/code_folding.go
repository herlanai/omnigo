package baseui

import (
	"sort"
	"strings"
)

// Line-relative byte columns and partner indices keep edits local. Inserting
// a character does not shift the remaining document's bracket positions.
type codeBracket struct{ line, column, partner int }

func (s *CodeEditorState) bracketAt(offset int) (int, bool) {
	doc := s.structureSnapshot
	line := doc.LineOf(offset)
	column := offset - doc.LineStart(line)
	i := sort.Search(len(s.bracketPairs), func(i int) bool {
		p := s.bracketPairs[i]
		return p.line > line || p.line == line && p.column >= column
	})
	if i < len(s.bracketPairs) {
		p := s.bracketPairs[i]
		if p.line == line && p.column == column && p.partner >= 0 {
			other := s.bracketPairs[p.partner]
			return doc.LineStart(other.line) + other.column, true
		}
	}
	return 0, false
}

type codeBlock struct{ Start, End int }

// Only unquoted, uncommented brackets affect matching. Capture the lexical
// positions, including unmatched closers (which need not be in bracketPairs).
func lineBrackets(runs []codeRun, start int, out []int) []int {
	for _, run := range runs {
		if run.style != 2 && run.style != 3 {
			for i := 0; i < len(run.text); i++ {
				switch run.text[i] {
				case '(', ')', '[', ']', '{', '}':
					out = append(out, start+i)
				}
			}
		}
		start += len(run.text)
	}
	return out
}

// An edit with the same sequence of bracket types on each re-lexed line
// leaves all partners and fold ranges intact. Rebase byte offsets only when
// needed. Changes of lexical state are included up to suffix convergence.
func (s *CodeEditorState) reuseStructure(old codeEditorCache) bool {
	next := &s.cache
	if s.foldRanges == nil || !old.valid || !s.structureSnapshot.Same(old.snapshot) ||
		s.structureLanguage != next.language || old.language != next.language ||
		old.lineCount != next.lineCount ||
		next.language == "python" || next.language == "yaml" || next.lexed > 256 {
		return false
	}
	if next.lexed == 0 {
		return old.fullSource() == next.source
	}
	start := old.snapshot.LineStart(next.first)
	endLine := next.first + next.lexed
	oldEnd := old.snapshot.LineStart(endLine)
	newEnd := next.snapshot.LineStart(endLine)
	if max(oldEnd, newEnd)-start > 64<<10 {
		return false
	}
	a, b := start, start
	var from, to []int
	var moves map[int]int
	for i := next.first; i < endLine; i++ {
		from = lineBrackets(old.row(i), a, from[:0])
		to = lineBrackets(next.row(i), b, to[:0])
		if len(from) != len(to) {
			return false
		}
		for j, x := range from {
			y := to[j]
			if old.snapshot.ByteAt(x) != next.snapshot.ByteAt(y) {
				return false
			}
			if x-a != y-b {
				if moves == nil {
					moves = make(map[int]int)
				}
				moves[x] = y - b
			}
		}
		if i+1 < endLine {
			a = old.snapshot.LineStart(i + 1)
			b = next.snapshot.LineStart(i + 1)
		}
	}
	if len(moves) > 0 {
		index := sort.Search(len(s.bracketPairs), func(i int) bool { return s.bracketPairs[i].line >= next.first })
		for ; index < len(s.bracketPairs); index++ {
			p := &s.bracketPairs[index]
			if p.line >= endLine {
				break
			}
			if col, ok := moves[old.snapshot.LineStart(p.line)+p.column]; ok {
				p.column = col
			}
		}
	}
	return true
}

// Folding belongs to the editor view. Hidden lines remain in the text buffer,
// snapshots, search results and undo history.
func (s *CodeEditorState) structure() {
	cache := s.prepare(s.cache.language)
	if s.structureSnapshot.Same(cache.snapshot) && s.structureLanguage == cache.language && s.foldRanges != nil {
		return
	}
	source := s.Text.String()
	s.structureSnapshot = cache.snapshot
	s.structureLanguage = cache.language
	s.bracketPairs = s.bracketPairs[:0]
	if cap(s.bracketPairs) == 0 || cap(s.bracketPairs) > len(source)+4096 {
		n := 0
		for _, ch := range "()[]{}" {
			n += strings.Count(source, string(ch))
		}
		s.bracketPairs = make([]codeBracket, 0, n)
	}
	s.foldRanges = map[int]int{}
	type bracket struct {
		index, line int
		r           rune
	}
	stack := []bracket{}
	for line := range cache.rows {
		offset := 0
		runs := cache.row(line)
		for _, run := range runs {
			if run.style == 2 || run.style == 3 || !strings.ContainsAny(run.text, "()[]{}") {
				offset += len(run.text)
				continue
			}
			for at, r := range run.text {
				if strings.ContainsRune("([{", r) {
					stack = append(stack, bracket{len(s.bracketPairs), line, r})
					s.bracketPairs = append(s.bracketPairs, codeBracket{line, offset + at, -1})
				}
				if strings.ContainsRune(")]}", r) && len(stack) > 0 {
					top := stack[len(stack)-1]
					if strings.IndexRune("([{", top.r) == strings.IndexRune(")]}", r) {
						stack = stack[:len(stack)-1]
						open := &s.bracketPairs[top.index]
						open.partner = len(s.bracketPairs)
						s.bracketPairs = append(s.bracketPairs, codeBracket{line, offset + at, top.index})
						if line > top.line {
							s.foldRanges[top.line] = max(s.foldRanges[top.line], line)
						}
					}
				}
			}
			offset += len(run.text)
		}
	}
	indent := func(line string) int {
		n := 0
		for _, r := range line {
			if r == ' ' {
				n++
			} else if r == '\t' {
				n += 4
			} else {
				break
			}
		}
		return n
	}
	if s.cache.language == "python" || s.cache.language == "yaml" {
		lines := s.cache.lines
		for i, line := range lines {
			if strings.TrimSpace(line) == "" {
				continue
			}
			base := indent(line)
			last := i
			for j := i + 1; j < len(lines); j++ {
				if strings.TrimSpace(lines[j]) == "" {
					continue
				}
				if indent(lines[j]) <= base {
					break
				}
				last = j
			}
			if last > i {
				s.foldRanges[i] = last
			}
		}
	}
	for line := range s.Folded {
		if _, ok := s.foldRanges[line]; !ok {
			delete(s.Folded, line)
		}
	}
}

// ToggleFold toggles the fold beginning on line, or its innermost enclosing block.
func (s *CodeEditorState) ToggleFold(line int) bool {
	if s.Text == nil {
		return false
	}
	s.structure()
	header := -1
	for start, end := range s.foldRanges {
		if start <= line && line <= end && start > header {
			header = start
		}
	}
	if header < 0 {
		return false
	}
	if s.Folded == nil {
		s.Folded = map[int]bool{}
	}
	s.Folded[header] = !s.Folded[header]
	if s.Folded[header] {
		source := s.Text.Snapshot()
		a, c := s.Text.Selection()
		caret := source.FromRune(c)
		caretLine := source.LineOf(caret)
		if caretLine > header && caretLine <= s.foldRanges[header] {
			pos := source.RuneOffset(source.LineEnd(header))
			s.Text.Select(pos, pos)
		} else {
			s.Text.Select(a, c)
		}
	}
	return true
}
func (s *CodeEditorState) revealFoldedOffset(offset int) {
	if len(s.Folded) == 0 {
		return
	}
	s.structure()
	line := s.Text.Snapshot().LineOf(offset)
	for start, end := range s.foldRanges {
		if start < line && line <= end {
			delete(s.Folded, start)
		}
	}
}
func filterCodeFolds(rows []codeVisualLine, s *CodeEditorState) []codeVisualLine {
	if s == nil || len(s.Folded) == 0 {
		return rows
	}
	s.structure()
	out := make([]codeVisualLine, 0, len(rows))
	for _, row := range rows {
		hidden := false
		for start, folded := range s.Folded {
			if folded && row.Line > start && row.Line <= s.foldRanges[start] {
				hidden = true
				break
			}
		}
		if !hidden {
			out = append(out, row)
		}
	}
	return out
}
func (s *CodeEditorState) matchingBrackets() (int, int) {
	s.structure()
	_, c := s.Text.Selection()
	at := s.Text.Snapshot().FromRune(c)
	if end, ok := s.bracketAt(at); ok {
		return at, end
	}
	if at > 0 {
		// Only ASCII brackets are indexed.
		if end, ok := s.bracketAt(at - 1); ok {
			return at - 1, end
		}
	}
	return -1, -1
}

func (s *Surface) toggleCodeFold(item entry, x, y float64) bool {
	e := item.element
	if e.codeConfig == nil || e.codeConfig.foldState == nil || x < item.bounds.X+inputTextInset(e)-20 || x > item.bounds.X+inputTextInset(e) {
		return false
	}
	state := e.codeConfig.foldState
	metrics := s.textSurface(e)
	rows := codeRowsAt(e, state.Text.String(), item.bounds.W, metrics)
	row := int((y - item.bounds.Y - codeTextTop(e)) / codeLineHeight(e, metrics))
	if row < 0 || row >= len(rows) {
		return false
	}
	line := rows[row].Line
	state.structure()
	if _, ok := state.foldRanges[line]; !ok {
		return false
	}
	state.ToggleFold(line)
	s.pressed = ""
	s.touch()
	s.relayout()
	return true
}

// SetFold sets the innermost fold containing a logical line without toggling it.
func (s *CodeEditorState) SetFold(line int, folded bool) bool {
	if s.Text == nil {
		return false
	}
	s.structure()
	header := -1
	for start, end := range s.foldRanges {
		if start <= line && line <= end && start > header {
			header = start
		}
	}
	if header < 0 {
		return false
	}
	if s.Folded[header] != folded {
		return s.ToggleFold(header)
	}
	return true
}

// SetAllFolds changes every fold, retaining all source text and edit history.
func (s *CodeEditorState) SetAllFolds(folded bool) {
	if s.Text == nil {
		return
	}
	s.structure()
	if !folded {
		clear(s.Folded)
		return
	}
	if s.Folded == nil {
		s.Folded = map[int]bool{}
	}
	for line := range s.foldRanges {
		s.Folded[line] = true
	}
	_, caret := s.Text.Selection()
	snapshot := s.Text.Snapshot()
	line := snapshot.LineOf(snapshot.FromRune(caret))
	header := line
	for start, end := range s.foldRanges {
		if start < line && line <= end && start < header {
			header = start
		}
	}
	if header != line {
		at := snapshot.RuneOffset(snapshot.LineEnd(header))
		s.Text.Select(at, at)
	}
}

// EnclosingSelection returns the smallest larger bracket-delimited selection.
// Offsets are rune based, matching TextBuffer. Quoted/comment brackets are
// excluded by the editor's language-aware structure cache.
func (s *CodeEditorState) EnclosingSelection(start, end int) (int, int, bool) {
	if s.Text == nil {
		return 0, 0, false
	}
	s.structure()
	snap := s.Text.Snapshot()
	a, z := snap.FromRune(min(start, end)), snap.FromRune(max(start, end))
	first, last := snap.LineOf(a), snap.LineOf(z)
	bestA, bestZ := 0, snap.Len()+1
	for i, pair := range s.bracketPairs {
		if pair.line > first {
			break
		}
		if pair.partner <= i {
			continue
		}
		other := s.bracketPairs[pair.partner]
		if other.line < last {
			continue
		}
		left, right := snap.LineStart(pair.line)+pair.column, snap.LineStart(other.line)+other.column
		for _, candidate := range [][2]int{{left + 1, right}, {left, right + 1}} {
			x, y := candidate[0], candidate[1]
			if x <= a && z <= y && (x < a || z < y) && y-x < bestZ-bestA {
				bestA, bestZ = x, y
			}
		}
	}
	if bestZ > snap.Len() {
		return 0, 0, false
	}
	return snap.RuneOffset(bestA), snap.RuneOffset(bestZ), true
}
