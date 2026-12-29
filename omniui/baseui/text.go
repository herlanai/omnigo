package baseui

import (
	"strings"
	"unicode/utf8"

	"github.com/herlanai/omnigo/internal/text/rope"
)

type textReplacement struct {
	before     TextSnapshot
	start, end int // replaced byte range in before
	direct     bool
}

type textSnapshot struct {
	document      rope.Text
	anchor, caret int
	extra         []CodeSelection
	affinity      editorAffinity
	extraAffinity map[CodeSelection]editorAffinity
}

// TextBuffer owns text and selection in rune offsets, not byte offsets. IME
// composition remains separate until CommitComposition. Undo is bounded to 100
// edits. Keyboard navigation follows grapheme clusters. Native adapters must use
// UTF-16-aware Surface methods rather than treating rune offsets as OS offsets.
type TextBuffer struct {
	paragraphDirection LayoutDirection
	clusters           lineBoundaries
	selectionVersion   uint64
	lines              *editorLineCache
	shaper             EditorShaper
	shapeVersion       uint64
	affinity           editorAffinity
	extraAffinity      map[CodeSelection]editorAffinity
	flat               string
	// Last replacement is independent of the selection preserved by ReplaceRange.
	lastEdit        textReplacement
	document        rope.Text
	anchor, caret   int
	extra           []CodeSelection
	composition     string
	markedSelection TextRange
	undo, redo      []textSnapshot
	Limit           int // Maximum runes; zero is unlimited.
	OnChange        func(string)
}

func NewTextBuffer(text string) *TextBuffer {
	b := &TextBuffer{}
	b.document, b.flat = rope.FromString(text)
	b.anchor = b.document.Summary().Runes
	b.caret = b.anchor
	return b
}

// String materializes the current version on demand. Snapshot, selection
// and single-line editor work do not need a second copy of a large document.
func (b *TextBuffer) String() string {
	if len(b.flat) != b.document.Len() {
		b.flat = b.document.String()
	}
	return b.flat
}
func (b *TextBuffer) Selection() (int, int) { return b.anchor, b.caret }
func (b *TextBuffer) Composition() string   { return b.composition }
func (b *TextBuffer) Select(anchor, caret int) {
	if b.anchor != anchor || b.caret != caret {
		b.selectionVersion++
	}
	b.affinity = editorAffinity{}
	b.extra = nil
	b.extraAffinity = nil
	n := b.document.Summary().Runes
	b.anchor = max(0, min(n, anchor))
	b.caret = max(0, min(n, caret))
}
func (b *TextBuffer) Selected() string {
	a, z := b.document.FromRune(min(b.anchor, b.caret)), b.document.FromRune(max(b.anchor, b.caret))
	if len(b.flat) == b.document.Len() {
		return b.flat[a:z]
	}
	return b.document.Slice(a, z)
}

// Snapshot is an immutable, concurrently readable version of the committed text.
// Composition is deliberately separate until committed.
func (b *TextBuffer) Snapshot() TextSnapshot { return b.document }
func (b *TextBuffer) snapshot() textSnapshot {
	return textSnapshot{b.document, b.anchor, b.caret, b.extra, b.affinity, b.extraAffinity}
}
func (b *TextBuffer) restore(s textSnapshot) {
	b.affinity, b.extraAffinity = s.affinity, s.extraAffinity
	b.document = s.document
	b.flat = ""
	b.lastEdit = textReplacement{}
	b.anchor = s.anchor
	b.caret = s.caret
	b.extra = s.extra
	b.composition = ""
	if b.OnChange != nil {
		b.OnChange(b.String())
	}
}
func (b *TextBuffer) Replace(text string) { b.replace(text, b.Limit) }
func (b *TextBuffer) replace(text string, limit int) {
	if len(b.extra) > 0 {
		_ = b.replaceSelections([]string{strings.ToValidUTF8(text, "�")})
		return
	}
	start, end := min(b.anchor, b.caret), max(b.anchor, b.caret)
	insert := strings.ToValidUTF8(text, "�")
	count := utf8.RuneCountInString(insert)
	if limit > 0 {
		available := max(0, limit-(b.document.Summary().Runes-(end-start)))
		if count > available {
			count = available
			for i := range insert {
				if available == 0 {
					insert = insert[:i]
					break
				}
				available--
			}
		}
	}
	lo, hi := b.document.FromRune(start), b.document.FromRune(end)
	next := b.document.Replace(lo, hi, insert)
	if next.Same(b.document) {
		b.Select(start+count, start+count)
		return
	}
	b.pushUndo()
	b.lastEdit = textReplacement{before: b.document, start: lo, end: hi, direct: true}
	b.affinity = editorAffinity{}
	b.document = next
	b.flat = ""
	b.anchor = start + count
	b.caret = b.anchor
	b.composition = ""
	if b.OnChange != nil {
		b.OnChange(b.String())
	}
}
func (b *TextBuffer) pushUndo() {
	b.undo = append(b.undo, b.snapshot())
	if len(b.undo) > 100 {
		copy(b.undo, b.undo[len(b.undo)-100:])
		clear(b.undo[100:])
		b.undo = b.undo[:100]
	}
	b.redo = nil
}
func (b *TextBuffer) Set(text string) { b.Select(0, b.document.Summary().Runes); b.Replace(text) }
func (b *TextBuffer) SetComposition(text string) {
	b.composition = strings.ToValidUTF8(text, "�")
	b.markedSelection = TextRange{utf16Length(b.composition), 0}
}
func (b *TextBuffer) CancelComposition() { b.composition = "" }
func (b *TextBuffer) CommitComposition() { text := b.composition; b.composition = ""; b.Replace(text) }
func (b *TextBuffer) Undo() bool {
	if len(b.undo) == 0 {
		return false
	}
	b.redo = append(b.redo, b.snapshot())
	last := b.undo[len(b.undo)-1]
	b.undo[len(b.undo)-1] = textSnapshot{}
	b.undo = b.undo[:len(b.undo)-1]
	b.restore(last)
	return true
}
func (b *TextBuffer) Redo() bool {
	if len(b.redo) == 0 {
		return false
	}
	b.undo = append(b.undo, b.snapshot())
	last := b.redo[len(b.redo)-1]
	b.redo[len(b.redo)-1] = textSnapshot{}
	b.redo = b.redo[:len(b.redo)-1]
	b.restore(last)
	return true
}
func (b *TextBuffer) key(key KeyEvent, multiline, readOnly bool) bool {
	// Candidate navigation/Enter belongs to the IME until the host commits the
	// composition. Never submit a form or edit committed text in that interval.
	if b.composition != "" {
		if key.Key == "Escape" {
			b.CancelComposition()
		}
		return true
	}
	n := b.document.Summary().Runes
	if key.Command {
		switch key.Key {
		case "A":
			b.Select(0, n)
			return true
		case "Z":
			if !readOnly {
				if key.Shift {
					b.Redo()
				} else {
					b.Undo()
				}
			}
			return true
		}
	}
	switch key.Key {
	case "Left", "Right", "Home", "End":
		position := b.caret
		switch key.Key {
		case "Left":
			if !key.Shift && b.anchor != b.caret {
				position = min(b.anchor, b.caret)
			} else {
				position = b.prevGrapheme(position)
			}
		case "Right":
			if !key.Shift && b.anchor != b.caret {
				position = max(b.anchor, b.caret)
			} else {
				position = b.nextGrapheme(position)
			}
		case "Home":
			position = 0
		case "End":
			position = n
		}
		anchor := position
		if key.Shift {
			anchor = b.anchor
		}
		b.Select(anchor, position)
		return true
	case "Backspace", "Delete":
		if readOnly {
			return true
		}
		// A native or programmatic rune selection may be inside a cluster.
		// Expand only keyboard deletion, keeping explicit range edits exact.
		lo, hi := min(b.anchor, b.caret), max(b.anchor, b.caret)
		if lo < n {
			lo = b.prevGrapheme(lo + 1)
		}
		if hi > 0 {
			hi = b.nextGrapheme(hi - 1)
		}
		if lo != hi {
			if b.anchor > b.caret {
				b.Select(hi, lo)
			} else {
				b.Select(lo, hi)
			}
		}
		if b.anchor == b.caret {
			if key.Key == "Backspace" {
				b.Select(b.prevGrapheme(b.caret), b.caret)
			} else {
				b.Select(b.caret, b.nextGrapheme(b.caret))
			}
		}
		b.Replace("")
		return true
	case "Enter":
		if multiline && !readOnly {
			b.Replace("\n")
			return true
		}
	case "Escape":
		if b.composition != "" {
			b.CancelComposition()
			return true
		}
	}
	return false
}

// TextSnapshot is an immutable document version. Editing returns a new version.
type TextSnapshot = rope.Text

// TextSummary describes the byte, rune, UTF-16 and newline counts of a snapshot.
type TextSummary = rope.Summary
