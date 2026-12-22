package baseui

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

type TextFormat struct{ Bold, Italic, Code, Strike bool }

type richStyleMark struct {
	TextFormat
	link      string
	monospace bool
}

// Runs are immutable once published. Undo of formatting changes shares the
// previous text and rope and stores one style per run, not one per rune.
type richRun struct {
	length int
	style  richStyleMark
}

func appendRichRun(runs []richRun, n int, style richStyleMark) []richRun {
	if n <= 0 {
		return runs
	}
	if last := len(runs) - 1; last >= 0 && runs[last].style == style {
		runs[last].length += n
		return runs
	}
	return append(runs, richRun{n, style})
}

func richRange(dst []richRun, src []richRun, start, end int) []richRun {
	offset := 0
	for _, r := range src {
		if offset >= end {
			break
		}
		n := min(end, offset+r.length) - max(start, offset)
		dst = appendRichRun(dst, n, r.style)
		offset += r.length
	}
	return dst
}

type richEditSnapshot struct {
	text          string
	document      TextSnapshot
	formats       []richRun
	anchor, caret int
}

// RichEditorState is an editable styled document, with rune-based selection and
// a shared undo history for content and formatting. All access is UI-confined.
// Use the state's Undo and Redo so edits restore styles as well as text.
type RichEditorState struct {
	Text *TextBuffer
	// OnLink handles a Ctrl/Command click on a link in the document. No URL is opened automatically.
	OnLink              func(string)
	formats             []richRun
	previous            string
	document            TextSnapshot
	undo, redo          []richEditSnapshot
	onChange            func([]TextSpan)
	Scroll              ScrollState
	layout              richEditorLayout
	viewportCaret       int
	viewportSeen        bool
	viewportWidth       float64
	viewportDocument    TextSnapshot
	viewportComposition string
	typing              richStyleMark
	typingAt            int
	typingVersion       uint64
	typingActive        bool
}

func NewRichEditor(text string) *RichEditorState {
	s := &RichEditorState{Text: NewTextBuffer(text)}
	s.previous, s.document = s.Text.String(), s.Text.Snapshot()
	s.formats = appendRichRun(nil, s.document.Summary().Runes, richStyleMark{})
	s.Text.OnChange = s.changed
	return s
}
func (s *RichEditorState) snapshot() richEditSnapshot {
	a, c := s.Text.Selection()
	return richEditSnapshot{s.previous, s.document, s.formats, a, c}
}
func (s *RichEditorState) push(snapshot richEditSnapshot) {
	s.undo = append(s.undo, snapshot)
	if len(s.undo) > 100 {
		copy(s.undo, s.undo[1:])
		clear(s.undo[100:])
		s.undo = s.undo[:100]
	}
	s.redo = nil
}
func (s *RichEditorState) notify() {
	s.layout.width = -1
	if s.onChange != nil {
		s.onChange(s.Spans())
	}
}

func (s *RichEditorState) splice(start, end int, insert []richRun) []richRun {
	out := richRange(nil, s.formats, 0, start)
	for _, r := range insert {
		out = appendRichRun(out, r.length, r.style)
	}
	return richRange(out, s.formats, end, s.document.Summary().Runes)
}

// Prefer the actual replaced range, since matching repeated letters by
// common prefix alone can move a mark to a different occurrence.
func (s *RichEditorState) changed(next string) {
	old := s.snapshot()
	start, end := 0, s.document.Summary().Runes
	size := s.Text.Snapshot().Summary().Runes
	if n := len(s.Text.undo); n > 0 && s.Text.undo[n-1].document.Same(s.document) {
		prev := s.Text.undo[n-1]
		start, end = min(prev.anchor, prev.caret), max(prev.anchor, prev.caret)
		old.anchor, old.caret = prev.anchor, prev.caret
	} else {
		// Direct TextBuffer undo/redo has no explicit edit span.
		a, b := []rune(s.previous), []rune(next)
		for start < min(len(a), len(b)) && a[start] == b[start] {
			start++
		}
		for z := len(b); end > start && z > start && a[end-1] == b[z-1]; z-- {
			end--
		}
		old.anchor, old.caret = start, end
	}
	inherited := s.insertionMark(start, end)
	if start == end && s.typingActive && s.typingAt == start && s.typingVersion == s.Text.selectionVersion {
		s.typingAt = s.Text.caret
	} else {
		s.typingActive = false
	}
	inserted := size - s.document.Summary().Runes + end - start
	s.push(old)
	s.formats = s.splice(start, end, []richRun{{inserted, inherited}})
	s.previous, s.document = next, s.Text.Snapshot()
	s.notify()
}

func (s *RichEditorState) insertionMark(start, end int) richStyleMark {
	// Replacing a selection continues the first selected character's style.
	if start < end {
		return s.inherit(start + 1)
	}
	return s.inherit(start)
}
func (s *RichEditorState) inherit(start int) richStyleMark {
	if s.typingActive && s.typingAt == start && s.typingVersion == s.Text.selectionVersion && s.Text.anchor == s.Text.caret {
		return s.typing
	}
	var inherited richStyleMark
	remaining := start
	for _, r := range s.formats {
		if remaining <= 0 {
			break
		}
		inherited = r.style
		remaining -= r.length
	}
	return inherited
}

// SelectionFormat returns the marks of the first selected rune, or the
// current insertion marks for a collapsed selection.
func (s *RichEditorState) SelectionFormat() TextFormat {
	a, c := s.Text.Selection()
	pos := min(a, c)
	if a != c {
		pos++
	}
	return s.inherit(pos).TextFormat
}

// SetTypingFormat sets the marks for subsequent typing at a collapsed
// selection. Moving away, undo, and styled paste end this override.
func (s *RichEditorState) SetTypingFormat(format TextFormat) bool {
	b := s.Text
	if b.Composition() != "" || b.anchor != b.caret {
		return false
	}
	s.typing = s.inherit(b.caret)
	s.typing.TextFormat = format
	s.typingAt = b.caret
	s.typingVersion = b.selectionVersion
	s.typingActive = true
	return true
}

func (s *RichEditorState) restore(snapshot richEditSnapshot) {
	// Preserve buffer identity and limits across undo, including for a
	// mounted editor that receives another event before the next View.
	s.typingActive = false
	*s.Text = TextBuffer{paragraphDirection: s.Text.paragraphDirection, shaper: s.Text.shaper, shapeVersion: s.Text.shapeVersion, lines: s.Text.lines, flat: snapshot.text, document: snapshot.document, Limit: s.Text.Limit, OnChange: s.changed}
	s.Text.Select(snapshot.anchor, snapshot.caret)
	s.previous, s.document, s.formats = snapshot.text, snapshot.document, snapshot.formats
	s.notify()
}

func (s *RichEditorState) Undo() bool {
	if len(s.undo) == 0 || s.Text.Composition() != "" {
		return false
	}
	s.redo = append(s.redo, s.snapshot())
	i := len(s.undo) - 1
	old := s.undo[i]
	s.undo[i] = richEditSnapshot{}
	s.undo = s.undo[:i]
	s.restore(old)
	return true
}
func (s *RichEditorState) Redo() bool {
	if len(s.redo) == 0 || s.Text.Composition() != "" {
		return false
	}
	s.undo = append(s.undo, s.snapshot())
	i := len(s.redo) - 1
	next := s.redo[i]
	s.redo[i] = richEditSnapshot{}
	s.redo = s.redo[:i]
	s.restore(next)
	return true
}

func (s *RichEditorState) styleSelection(f func([]richRun)) {
	if s.Text.Composition() != "" {
		return
	}
	a, c := s.Text.Selection()
	lo, hi := min(a, c), max(a, c)
	if lo == hi {
		return
	}
	selection := richRange(nil, s.formats, lo, hi)
	f(selection)
	formats := s.splice(lo, hi, selection)
	if slices.Equal(formats, s.formats) {
		return
	}
	s.push(s.snapshot())
	s.formats = formats
	s.notify()
}

// ToggleFormat applies a mark to the selection; it clears the mark if every
// selected rune already has it. Empty selection deliberately makes no change.
func (s *RichEditorState) ToggleFormat(mark string) { s.toggle(mark, false) }
func (s *RichEditorState) toggle(mark string, typing bool) {
	field := func(f *richStyleMark) *bool {
		switch mark {
		case "bold":
			return &f.Bold
		case "italic":
			return &f.Italic
		case "code":
			return &f.Code
		case "strike":
			return &f.Strike
		}
		panic("baseui: unknown text format")
	}
	if typing && s.Text.anchor == s.Text.caret {
		f := richStyleMark{TextFormat: s.SelectionFormat()}
		v := field(&f)
		*v = !*v
		s.SetTypingFormat(f.TextFormat)
		return
	}
	s.styleSelection(func(runs []richRun) {
		all := true
		for i := range runs {
			all = all && *field(&runs[i].style)
		}
		for i := range runs {
			*field(&runs[i].style) = !all
		}
	})
}

func (s *RichEditorState) spans(start, end int) []TextSpan {
	spans := []TextSpan{}
	offset := 0
	for _, r := range s.formats {
		if offset >= end {
			break
		}
		lo, hi := max(offset, start), min(offset+r.length, end)
		if hi > lo {
			f := r.style
			value := s.previous[s.document.FromRune(lo):s.document.FromRune(hi)]
			spans = append(spans, TextSpan{Text: value, Link: f.link, Bold: f.Bold, Italic: f.Italic, Code: f.Code, Strike: f.Strike, Monospace: f.monospace})
		}
		offset += r.length
	}
	return spans
}
func (s *RichEditorState) Spans() []TextSpan { return s.spans(0, s.document.Summary().Runes) }

// SelectionSpans returns the committed fragment in document order.
func (s *RichEditorState) SelectionSpans() []TextSpan {
	a, c := s.Text.Selection()
	return s.spans(min(a, c), max(a, c))
}

// SetLink assigns an HTTP, HTTPS or mailto destination to the selection.
// An empty string removes links without changing any other mark.
func (s *RichEditorState) SetLink(link string) error {
	if !validRichLink(link) {
		return errors.New("baseui: invalid hyperlink")
	}
	if s.Text.Composition() != "" {
		return errors.New("baseui: document has marked text")
	}
	s.styleSelection(func(runs []richRun) {
		for i := range runs {
			runs[i].style.link = link
		}
	})
	return nil
}

// ReplaceSelection inserts styled text as one undoable change. Invalid
// fragments and edits exceeding Text.Limit leave the entire selection intact.
func (s *RichEditorState) ReplaceSelection(spans []TextSpan) error {
	if s.Text.Composition() != "" {
		return errors.New("baseui: document has marked text")
	}
	a, c := s.Text.Selection()
	start, end := min(a, c), max(a, c)
	n := s.document.Summary().Runes - (end - start)
	var text strings.Builder
	var runs []richRun
	for _, span := range spans {
		if !utf8.ValidString(span.Text) || !validRichLink(span.Link) {
			return errors.New("baseui: invalid rich text fragment")
		}
		length := utf8.RuneCountInString(span.Text)
		n += length
		text.WriteString(span.Text)
		runs = appendRichRun(runs, length, richStyleMark{TextFormat{span.Bold, span.Italic, span.Code, span.Strike}, span.Link, span.Monospace})
	}
	if s.Text.Limit > 0 && n > s.Text.Limit {
		return errors.New("baseui: rich text exceeds buffer limit")
	}
	formats := s.splice(start, end, runs)
	if slices.Equal(formats, s.formats) && text.String() == s.Text.Selected() {
		return nil
	}
	s.push(s.snapshot())
	s.typingActive = false
	s.Text.OnChange = nil
	s.Text.Replace(text.String())
	s.Text.OnChange = s.changed
	s.previous, s.document, s.formats = s.Text.String(), s.Text.Snapshot(), formats
	s.notify()
	return nil
}

// RichTextEditor renders editable spans, selection and IME preedit inline.
// Formatting buttons preserve the text selection.
func RichTextEditor(id string, state *RichEditorState, onChange func([]TextSpan)) *Element {
	if state == nil || state.Text == nil {
		panic("baseui: nil rich editor")
	}
	state.onChange = onChange
	buttons := []*Element{}
	for _, mark := range []string{"bold", "italic", "code", "strike"} {
		buttons = append(buttons, Button(id+"/"+mark, strings.ToUpper(mark[:1])+mark[1:], func() { state.toggle(mark, true) }).Variant(Outline).Size(ControlSmall))
	}
	buttons = append(buttons, Button(id+"/undo", "Undo", func() { state.Undo() }).Variant(Ghost).Disabled(len(state.undo) == 0), Button(id+"/redo", "Redo", func() { state.Redo() }).Variant(Ghost).Disabled(len(state.redo) == 0))
	edit := Textarea(id+"/input", "Document", state.Text).FontSize(richEditSize)
	edit.height = 0
	edit.richEditor = state
	edit.measureContent = func(width float64) (float64, float64) { return state.measure(width, 140) }
	edit.onKey = func(ev KeyEvent) bool {
		if state.Text.Composition() != "" || !ev.Command {
			return false
		}
		switch ev.Key {
		case "B":
			state.toggle("bold", true)
		case "I":
			state.toggle("italic", true)
		case "Z":
			if ev.Shift {
				state.Redo()
			} else {
				state.Undo()
			}
		default:
			return false
		}
		return true
	}
	return Column(id, Row(id+"/toolbar", buttons...).Gap(4), ScrollArea(id+"/scroll", &state.Scroll, edit).Height(140).OverlayScrollbars(true).AutoHideScrollbars(true)).Gap(8)
}
