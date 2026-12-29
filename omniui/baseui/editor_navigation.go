package baseui

import (
	"fmt"
	"strconv"
	"strings"
)

// GoToLineState keeps validation input separate from the document history.
type GoToLineState struct {
	Query *TextBuffer
	Error string
}

// GoToLine selects a one-based line in a document without changing its text.
// The caller can scroll or return focus through onNavigate after selection.
func GoToLine(id string, state *GoToLineState, document *TextBuffer, onNavigate func(int)) *Element {
	if state == nil || document == nil {
		panic("baseui: nil go-to-line state")
	}
	if state.Query == nil {
		state.Query = NewTextBuffer("1")
	}
	total := strings.Count(document.String(), "\n") + 1
	goTo := func() {
		if state.Query.composition != "" {
			return
		}
		line, err := strconv.Atoi(strings.TrimSpace(state.Query.String()))
		if err != nil || line < 1 || line > total {
			state.Error = fmt.Sprintf("Enter a line from 1 to %d", total)
			return
		}
		runes := []rune(document.String())
		offset, current := 0, 1
		for offset < len(runes) && current < line {
			if runes[offset] == '\n' {
				current++
			}
			offset++
		}
		document.Select(offset, offset)
		state.Error = ""
		if onNavigate != nil {
			onNavigate(line)
		}
	}
	input := Input(id+"/line", "Line number", state.Query).Placeholder(fmt.Sprintf("1–%d", total)).Grow(1)
	input.OnKey(func(e KeyEvent) bool {
		if e.Key == "Enter" && !e.Repeat {
			goTo()
			return true
		}
		return false
	})
	return Column(id, Row(id+"/row", input, Button(id+"/go", "Go to line", goTo).Variant(Outline)), Text(id+"/error", state.Error).Role("status").Hidden(state.Error == ""))
}

// CompletionItem is supplied by a language service or the application.
// InsertText is literal text; snippets and automatic trigger detection are separate capabilities.
type CompletionItem struct {
	ID, Label, Detail, InsertText string
	Disabled                      bool
	// Range overrides the default replacement passed to Begin. Positions are
	// rune offsets in the captured snapshot. A collapsed range inserts text.
	// BeginProvider delegates the whole edit to the provider, including Range.
	Range *CodeSelection
}
type CompletionState struct {
	Search     CommandState
	source     TextSnapshot
	document   *TextBuffer
	apply      func(CompletionItem) bool
	start, end int
	attached   bool
}

// Begin captures a rune range and document snapshot. Stale results cannot overwrite later edits.
func (s *CompletionState) Begin(document *TextBuffer, start, end int) bool {
	*s = CompletionState{}
	if document == nil || document.Composition() != "" || start < 0 || end < start || end > document.Snapshot().Summary().Runes {
		return false
	}
	s.document = document
	s.source = document.Snapshot()
	s.start, s.end = start, end
	s.attached = true
	return true
}

// BeginProvider attaches external completions to one immutable revision.
// apply validates the selected item and commits the provider's transaction
// on the UI goroutine. A false return leaves the document unchanged.
func (s *CompletionState) BeginProvider(document *TextBuffer, source TextSnapshot, apply func(CompletionItem) bool) bool {
	*s = CompletionState{}
	if document == nil || apply == nil || !document.Snapshot().Same(source) || document.Composition() != "" {
		return false
	}
	s.document, s.source, s.attached, s.apply = document, source, true, apply
	return true
}
func (s *CompletionState) current(document *TextBuffer) bool {
	return s.attached && document != nil && s.document == document && document.Snapshot().Same(s.source) && document.Composition() == ""
}
func (s *CompletionState) Apply(document *TextBuffer, item CompletionItem) bool {
	if !s.current(document) || item.Disabled {
		return false
	}
	if s.apply != nil {
		if !s.apply(item) {
			return false
		}
	} else {
		start, end := s.start, s.end
		if item.Range != nil {
			start, end = item.Range.bounds()
		}
		// Keep the caller's selection intact until the entire edit is valid.
		// A completion may never truncate text or split a grapheme or CRLF.
		if start < 0 || end > s.source.Summary().Runes ||
			document.snapGrapheme(start) != start || document.snapGrapheme(end) != end {
			return false
		}
		edit := CodeEdit{Start: start, End: end, Text: item.InsertText}
		if err := document.applyCodeEdits([]CodeEdit{edit}, []codeRange{{primary: true}}); err != nil {
			return false
		}
	}
	s.attached, s.apply, s.document = false, nil, nil
	s.source = TextSnapshot{}
	return true
}

// CompletionMenu provides filtering and keyboard selection through the shared Go command list.
func CompletionMenu(id string, state *CompletionState, document *TextBuffer, items []CompletionItem, onApply func(CompletionItem)) *Element {
	if state == nil {
		panic("baseui: nil completion state")
	}
	entries := make([]CommandItem, len(items))
	for i, item := range items {
		entries[i] = CommandItem{ID: item.ID, Label: item.Label, Shortcut: item.Detail, Disabled: item.Disabled, Action: func() {
			if state.Apply(document, item) && onApply != nil {
				onApply(item)
			}
		}}
	}
	stale := !state.current(document)
	return Command(id, &state.Search, entries).Disabled(stale)
}

// Select highlights an item while completion keyboard input remains in the editor.
func (s *CompletionState) Select(id string) { s.Search.active = id }
