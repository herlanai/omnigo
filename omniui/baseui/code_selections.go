package baseui

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/herlanai/omnigo/internal/text/rope"
)

// CodeEdit replaces a half-open rune range in the original document.
// All edits in one transaction refer to the same immutable snapshot.
type CodeEdit struct {
	Start, End int
	Text       string
}

var (
	ErrStaleEdit   = errors.New("baseui: editor document has changed")
	ErrInvalidEdit = errors.New("baseui: invalid or overlapping edits")
	ErrEditLimit   = errors.New("baseui: edit exceeds text limit")
	ErrMarkedText  = errors.New("baseui: editor has marked text")
)

// LastCodeEdit returns the exact most recent direct replacement if it
// began at previous. A missed edit, undo or batch requires a full update.
func (b *TextBuffer) LastCodeEdit(previous TextSnapshot) (CodeEdit, bool) {
	r := b.lastEdit
	if !r.direct || !r.before.Same(previous) {
		return CodeEdit{}, false
	}
	end := r.end + b.document.Len() - previous.Len()
	return CodeEdit{Start: previous.RuneOffset(r.start), End: previous.RuneOffset(r.end), Text: b.document.Slice(r.start, end)}, true
}

// Selections returns a copy with the primary selection first. Other
// selections follow in document order. The offsets count runes.
func (s *CodeEditorState) Selections() []CodeSelection {
	if s == nil || s.Text == nil {
		return nil
	}
	return s.Text.selections()
}
func (b *TextBuffer) selections() []CodeSelection {
	out := make([]CodeSelection, 1, 1+len(b.extra))
	out[0] = CodeSelection{b.anchor, b.caret}
	return append(out, b.extra...)
}

func (r CodeSelection) bounds() (int, int) { return min(r.Anchor, r.Caret), max(r.Anchor, r.Caret) }

type codeRange struct {
	start, end       int
	primary, reverse bool
}

func mergeSelections(list []CodeSelection) []codeRange {
	ranges := make([]codeRange, len(list))
	for i, r := range list {
		a, z := r.bounds()
		ranges[i] = codeRange{a, z, i == 0, r.Anchor > r.Caret}
	}
	slices.SortFunc(ranges, func(a, b codeRange) int {
		if d := cmp.Compare(a.start, b.start); d != 0 {
			return d
		}
		return cmp.Compare(a.end, b.end)
	})
	merged := ranges[:0]
	for _, next := range ranges {
		if len(merged) > 0 {
			prev := &merged[len(merged)-1]
			if next.start < prev.end || next.start == prev.end && (next.start == next.end || prev.start == prev.end) {
				if next.primary {
					prev.primary, prev.reverse = true, next.reverse
				}
				prev.end = max(prev.end, next.end)
				continue
			}
		}
		merged = append(merged, next)
	}
	return merged
}

func (b *TextBuffer) setRanges(ranges []codeRange) {
	b.affinity, b.extraAffinity = editorAffinity{}, nil
	// Older undo entries may share the previous slice.
	b.extra = make([]CodeSelection, 0, len(ranges)-1)
	for _, r := range ranges {
		a, z := r.start, r.end
		if r.reverse {
			a, z = z, a
		}
		if r.primary {
			b.anchor, b.caret = a, z
		} else {
			b.extra = append(b.extra, CodeSelection{a, z})
		}
	}
}

// SetSelections makes the first selection primary. Overlaps and duplicate
// carets coalesce. Boundaries that split a grapheme are rejected atomically.
func (s *CodeEditorState) SetSelections(list ...CodeSelection) bool {
	if s == nil || s.Text == nil || len(list) == 0 || s.Text.Composition() != "" {
		return false
	}
	b := s.Text
	for _, r := range list {
		if r.Anchor != b.snapGrapheme(r.Anchor) || r.Caret != b.snapGrapheme(r.Caret) {
			return false
		}
	}
	b.setRanges(mergeSelections(list))
	s.goalValid = false
	s.revealCaret = true
	return true
}

// AddCursor adds a primary caret at a rune offset.
func (s *CodeEditorState) AddCursor(at int) bool {
	return s.SetSelections(append([]CodeSelection{{at, at}}, s.Selections()...)...)
}

// AddCursorOnLine copies the primary caret's logical column onto an
// adjacent line. The column is clamped to the closest grapheme boundary.
func (s *CodeEditorState) AddCursorOnLine(delta int) bool {
	if s == nil || s.Text == nil || delta == 0 {
		return false
	}
	doc := s.Text.Snapshot()
	_, c := s.Text.Selection()
	line := doc.LineOf(doc.FromRune(c))
	target := line + delta
	if target < 0 || target >= doc.LineCount() {
		return false
	}
	column := c - doc.RuneOffset(doc.LineStart(line))
	end := doc.LineEnd(target)
	if end > doc.LineStart(target) && doc.ByteAt(end-1) == '\r' && doc.ByteAt(end) == '\n' {
		end--
	}
	return s.AddCursor(s.Text.snapGrapheme(min(doc.RuneOffset(end), doc.RuneOffset(doc.LineStart(target))+column)))
}

// SelectNextOccurrence extends the selection set to the next literal
// occurrence. An empty primary caret first selects its word.
func (s *CodeEditorState) SelectNextOccurrence() bool {
	if s == nil || s.Text == nil || s.Text.Composition() != "" {
		return false
	}
	b := s.Text
	if b.anchor == b.caret {
		if b.document.Len() == 0 {
			return false
		}
		a, z := codeSelectionUnit(b, b.caret, 2)
		return s.SetSelections(append([]CodeSelection{{a, z}}, b.extra...)...)
	}
	needle := b.Selected()
	source := b.String()
	at := b.document.FromRune(max(b.anchor, b.caret))
	current := s.Selections()
	ranges := mergeSelections(current)
	for _, span := range [][2]int{{at, len(source)}, {0, at}} {
		for start := span[0]; start < span[1]; {
			index := strings.Index(source[start:span[1]], needle)
			if index < 0 {
				break
			}
			begin := start + index
			start = begin + len(needle)
			a, z := b.document.RuneOffset(begin), b.document.RuneOffset(start)
			i, _ := slices.BinarySearchFunc(ranges, a, func(r codeRange, at int) int { return cmp.Compare(r.end, at+1) })
			if i < len(ranges) && ranges[i].start < z {
				continue
			}
			if b.snapGrapheme(a) != a || b.snapGrapheme(z) != z {
				continue
			}
			return s.SetSelections(append([]CodeSelection{{a, z}}, current...)...)
		}
	}
	return false
}

// ReplaceSelections applies one string to all carets or one string per
// selection in document order. A single undo restores every selection.
func (s *CodeEditorState) ReplaceSelections(text ...string) error {
	if s == nil || s.Text == nil {
		return ErrInvalidEdit
	}
	return s.Text.replaceSelections(text)
}

func (b *TextBuffer) replaceSelections(text []string) error {
	ranges := mergeSelections(b.selections())
	if len(text) != 1 && len(text) != len(ranges) {
		return ErrInvalidEdit
	}
	edits := make([]CodeEdit, len(ranges))
	for i, r := range ranges {
		edits[i] = CodeEdit{r.start, r.end, text[min(i, len(text)-1)]}
	}
	return b.applyCodeEdits(edits, ranges)
}

// ApplyEdits is intended for completions, formatting and other language
// service edits. Stale snapshots, overlaps, marked text and over-limit
// results fail without touching content, history or selections.
func (s *CodeEditorState) ApplyEdits(expected TextSnapshot, edits []CodeEdit) error {
	if s == nil || s.Text == nil || !s.Text.Snapshot().Same(expected) {
		return ErrStaleEdit
	}
	return s.Text.applyCodeEdits(sortedCodeEdits(edits), nil)
}

func sortedCodeEdits(edits []CodeEdit) []CodeEdit {
	if slices.IsSortedFunc(edits, func(a, b CodeEdit) int { return cmp.Compare(a.Start, b.Start) }) {
		return edits
	}
	list := slices.Clone(edits)
	slices.SortStableFunc(list, func(a, b CodeEdit) int { return cmp.Compare(a.Start, b.Start) })
	return list
}

// DocumentEdits describes one writable editor in an application-approved batch.
type DocumentEdits struct {
	Editor   *CodeEditorState
	Expected TextSnapshot
	Edits    []CodeEdit
}

// ApplyDocumentEdits validates every buffer before changing any of them.
// Call on the UI goroutine. OnChange observers see all committed buffers.
// Undo history stays local to each editor. No files are opened or saved.
func ApplyDocumentEdits(batch []DocumentEdits) error {
	type prepared struct {
		b       *TextBuffer
		edits   []CodeEdit
		deltas  []int
		changed bool
	}
	plans := make([]prepared, 0, len(batch))
	seen := make(map[*TextBuffer]bool, len(batch))
	for _, doc := range batch {
		if doc.Editor == nil || doc.Editor.Text == nil || !doc.Editor.Text.Snapshot().Same(doc.Expected) {
			return ErrStaleEdit
		}
		b := doc.Editor.Text
		if seen[b] {
			return ErrInvalidEdit
		}
		seen[b] = true
		list := sortedCodeEdits(doc.Edits)
		deltas, err := b.validateCodeEdits(list)
		if err != nil {
			return err
		}
		plans = append(plans, prepared{b: b, edits: list, deltas: deltas})
	}
	for i := range plans {
		p := &plans[i]
		p.changed = p.b.commitCodeEdits(p.edits, p.deltas, nil)
	}
	for _, p := range plans {
		if p.changed && p.b.OnChange != nil {
			p.b.OnChange(p.b.String())
		}
	}
	return nil
}

func (b *TextBuffer) applyCodeEdits(edits []CodeEdit, collapse []codeRange) error {
	deltas, err := b.validateCodeEdits(edits)
	if err != nil {
		return err
	}
	if b.commitCodeEdits(edits, deltas, collapse) && b.OnChange != nil {
		b.OnChange(b.String())
	}
	return nil
}

func (b *TextBuffer) validateCodeEdits(edits []CodeEdit) ([]int, error) {
	if b.Composition() != "" {
		return nil, ErrMarkedText
	}
	if len(edits) == 0 {
		return nil, nil
	}
	length := b.document.Summary().Runes
	size := length
	deltas := make([]int, len(edits)+1)
	for i, e := range edits {
		if e.Start < 0 || e.End < e.Start || e.End > length || !utf8.ValidString(e.Text) ||
			i > 0 && (edits[i-1].End > e.Start || edits[i-1].Start == e.Start) {
			return nil, ErrInvalidEdit
		}
		size += utf8.RuneCountInString(e.Text) - (e.End - e.Start)
		deltas[i+1] = size - length
	}
	if b.Limit > 0 && size > b.Limit {
		return nil, ErrEditLimit
	}
	return deltas, nil
}

func (b *TextBuffer) commitCodeEdits(edits []CodeEdit, deltas []int, collapse []codeRange) bool {
	if len(edits) == 0 {
		return false
	}
	original := b.document
	next := original
	var flat string
	if len(edits) >= 16 && len(edits) > original.Len()/rope.ChunkBytes {
		// Dense batches touch most chunks. Rebuild in document order once
		// instead of copying the same chunks and their ancestors per caret.
		next, flat = b.denseEdits(edits)
	} else {
		// Sparse batches keep untouched branches and work backwards to
		// keep every position relative to the original snapshot.
		for i := len(edits) - 1; i >= 0; i-- {
			e := edits[i]
			next = next.Replace(original.FromRune(e.Start), original.FromRune(e.End), e.Text)
		}
	}
	if !next.Same(original) {
		b.pushUndo()
		b.document, b.flat = next, flat
		b.lastEdit = textReplacement{}
		if len(edits) == 1 {
			b.lastEdit = textReplacement{before: original, start: original.FromRune(edits[0].Start), end: original.FromRune(edits[0].End), direct: true}
		}
	}
	if collapse != nil {
		for i, e := range edits {
			caret := b.snapGrapheme(e.End + deltas[i+1])
			collapse[i].start, collapse[i].end = caret, caret
		}
		b.setRanges(collapse)
		b.setRanges(mergeSelections(b.selections()))
	} else {
		mapOffset := func(at int) int {
			i, _ := slices.BinarySearchFunc(edits, at, func(e CodeEdit, target int) int { return cmp.Compare(e.End, target) })
			if i < len(edits) && edits[i].Start <= at {
				return b.snapGrapheme(edits[i].End + deltas[i+1])
			}
			return b.snapGrapheme(at + deltas[i])
		}
		list := b.selections()
		for i, r := range list {
			list[i] = CodeSelection{mapOffset(r.Anchor), mapOffset(r.Caret)}
		}
		b.setRanges(mergeSelections(list))
	}
	return !next.Same(original)
}

func (b *TextBuffer) denseEdits(edits []CodeEdit) (TextSnapshot, string) {
	source := b.String()
	ascii := b.document.Summary().Runes == len(source)
	pos, units := 0, 0
	advance := func(to int) int {
		if ascii {
			return to
		}
		for units < to {
			_, n := utf8.DecodeRuneInString(source[pos:])
			pos += n
			units++
		}
		return pos
	}
	var out strings.Builder
	last := 0
	for _, e := range edits {
		a, z := advance(e.Start), advance(e.End)
		if source[a:z] == e.Text {
			continue
		}
		if out.Len() == 0 && last == 0 {
			out.Grow(len(source))
		}
		out.WriteString(source[last:a])
		out.WriteString(e.Text)
		last = z
	}
	if last == 0 && out.Len() == 0 {
		return b.document, source
	}
	out.WriteString(source[last:])
	return rope.FromString(out.String())
}

func (b *TextBuffer) clipboardText() string {
	if len(b.extra) == 0 {
		return b.Selected()
	}
	var out strings.Builder
	anyText := false
	for i, r := range mergeSelections(b.selections()) {
		if i > 0 {
			out.WriteByte('\n')
		}
		anyText = anyText || r.start < r.end
		out.WriteString(b.document.Slice(b.document.FromRune(r.start), b.document.FromRune(r.end)))
	}
	if !anyText {
		return ""
	}
	return out.String()
}

func (s *CodeEditorState) multiKey(ev KeyEvent, o CodeEditorOptions, edit *Element, width, lineHeight, viewportHeight float64) bool {
	b := s.Text
	key := strings.ToLower(ev.Key)
	primary := ev.Command || ev.Super
	if ev.Alt && (primary || ev.Shift) && (key == "up" || key == "down") {
		step := 1
		if key == "up" {
			step = -1
		}
		s.AddCursorOnLine(step)
		return true
	}
	if primary && key == "d" && !ev.Alt {
		s.SelectNextOccurrence()
		return true
	}
	if len(b.extra) == 0 {
		return false
	}
	if key == "escape" {
		b.extra, b.extraAffinity = nil, nil
		return true
	}
	if primary && (key == "a" || key == "z") {
		return false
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
			key = "kill"
		}
	}
	switch key {
	case "home", "end", "up", "down", "left", "right", "pageup", "pagedown":
		list := s.Selections()
		// Navigation uses the same folded, wrapped and grapheme-aware path as
		// the primary cursor. Each position gets an independent horizontal goal.
		primary, extras := b.affinity, b.extraAffinity
		var next map[CodeSelection]editorAffinity
		for i, r := range list {
			b.Select(r.Anchor, r.Caret)
			b.affinity = extras[r]
			if i == 0 {
				b.affinity = primary
			}
			s.goalValid = false
			s.codeKey(ev, o, edit, width, lineHeight, viewportHeight)
			list[i] = CodeSelection{b.anchor, b.caret}
			if b.affinity != (editorAffinity{}) {
				if next == nil {
					next = make(map[CodeSelection]editorAffinity)
				}
				next[list[i]] = b.affinity
			}
		}
		s.SetSelections(list...)
		b.affinity, b.extraAffinity = next[CodeSelection{b.anchor, b.caret}], next
		return true
	case "/":
		if !(primary || ev.Ctrl) || ev.Alt || ev.Shift || lineCommentPrefix(o.Language) == "" {
			return false
		}
	case "tab", "enter":
		if primary || ev.Ctrl || ev.Alt {
			return false
		}
	case "delete", "backspace", "kill":
	default:
		return false
	}
	if o.ReadOnly {
		return true
	}
	before := b.Snapshot()
	var err error
	ranges := mergeSelections(b.selections())
	if key == "/" || key == "tab" && (ev.Shift || slices.ContainsFunc(ranges, func(r codeRange) bool { return r.start != r.end })) {
		err = s.editSelectionLines(ranges, key, o.Language, ev.Shift)
	} else if key == "tab" || key == "enter" {
		parts := make([]string, len(ranges))
		for i, r := range ranges {
			at := before.FromRune(r.start)
			prefix := before.Slice(before.LineStart(before.LineOf(at)), at)
			if key == "enter" {
				parts[i] = "\n" + prefix[:len(prefix)-len(strings.TrimLeft(prefix, " \t"))]
			} else if o.Language == "go" {
				parts[i] = "\t"
			} else {
				parts[i] = strings.Repeat(" ", 4-utf8.RuneCountInString(codeExpanded(prefix, 0))%4)
			}
		}
		err = b.replaceSelections(parts)
	} else {
		list := b.selections()
		var runes []rune
		if ev.Alt {
			runes = []rune(b.String())
		}
		for i, r := range list {
			if r.Anchor != r.Caret {
				continue
			}
			at := r.Caret
			p := before.FromRune(at)
			line := before.LineOf(p)
			end := before.LineEnd(line)
			if end > 0 && before.ByteAt(end-1) == '\r' && before.ByteAt(end) == '\n' {
				end--
			}
			switch {
			case key == "kill":
				at = before.RuneOffset(end)
				if at == r.Caret {
					at = b.nextGrapheme(at)
				}
			case primary && key == "backspace":
				at = before.RuneOffset(before.LineStart(line))
			case primary:
				at = before.RuneOffset(end)
			case ev.Alt:
				delta := 1
				if key == "backspace" {
					delta = -1
				}
				at = codeWordBoundary(runes, at, delta)
				if b.snapGrapheme(at) != at {
					if delta < 0 {
						at = b.prevGrapheme(at)
					} else {
						at = b.nextGrapheme(at)
					}
				}
			case key == "backspace":
				at = b.prevGrapheme(at)
			default:
				at = b.nextGrapheme(at)
			}
			list[i].Caret = at
		}
		merged := mergeSelections(list)
		edits := make([]CodeEdit, len(merged))
		for i, r := range merged {
			edits[i] = CodeEdit{r.start, r.end, ""}
		}
		err = b.applyCodeEdits(edits, merged)
	}
	if err == nil && !before.Same(b.Snapshot()) {
		s.goalValid = false
		s.revealCaret = true
		if o.OnChange != nil {
			o.OnChange(b.String())
		}
	}
	return true
}

func (s *CodeEditorState) editSelectionLines(ranges []codeRange, key, language string, outdent bool) error {
	doc := s.Text.Snapshot()
	unit := "    "
	if language == "go" {
		unit = "\t"
	}
	comment := lineCommentPrefix(language)
	allCommented := true
	var edits []CodeEdit
	last := -1
	for _, r := range ranges {
		a, z := doc.FromRune(r.start), doc.FromRune(r.end)
		if z > a && doc.ByteAt(z-1) == '\n' {
			z--
		}
		end := doc.LineOf(z)
		for i := max(last+1, doc.LineOf(a)); i <= end; i++ {
			last = i
			pos := doc.RuneOffset(doc.LineStart(i))
			text := doc.Line(i)
			switch {
			case key == "/":
				trimmed := strings.TrimLeft(text, " \t")
				if trimmed == "" || trimmed == "\r" {
					continue
				}
				pos += len(text) - len(trimmed)
				n := 0
				if strings.HasPrefix(trimmed, comment) {
					n = len(comment)
					if strings.HasPrefix(trimmed[n:], " ") {
						n++
					}
				} else {
					allCommented = false
				}
				edits = append(edits, CodeEdit{pos, pos + n, ""})
			case outdent:
				n := min(4, len(text)-len(strings.TrimLeft(text, " ")))
				if strings.HasPrefix(text, "\t") {
					n = 1
				}
				if n > 0 {
					edits = append(edits, CodeEdit{pos, pos + n, ""})
				}
			default:
				edits = append(edits, CodeEdit{pos, pos, unit})
			}
		}
	}
	if key == "/" && !allCommented {
		for i := range edits {
			edits[i].End = edits[i].Start
			edits[i].Text = comment + " "
		}
	}
	return s.Text.applyCodeEdits(edits, nil)
}
