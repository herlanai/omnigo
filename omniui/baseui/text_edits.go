package baseui

// ReplaceRange edits a rune range atomically while retaining the original
// selection in undo history. Unlike selecting-all then replacing, undo does not
// unexpectedly select the entire document.
func (b *TextBuffer) ReplaceRange(start, end int, text string) {
	before := b.snapshot()
	original := b.Snapshot()
	b.Select(start, end)
	b.Replace(text)
	if !b.Snapshot().Same(original) && len(b.undo) > 0 {
		b.undo[len(b.undo)-1] = before
	}
}
