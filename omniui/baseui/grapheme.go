package baseui

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/go-text/typesetting/segmenter"
)

// Only the line around the caret needs segmenting. A line includes its newline
// so CRLF stays a single editing unit. Public offsets continue to count runes.
type lineBoundaries struct {
	version    TextSnapshot
	start, end int
	offsets    []int
}

func (b *TextBuffer) lineAtRune(pos int) *lineBoundaries {
	c := &b.clusters
	if c.version.Same(b.document) && pos >= c.start && pos < c.end {
		return c
	}
	doc := b.document
	line := doc.LineOf(doc.FromRune(pos))
	first, last := doc.LineStart(line), doc.LineStart(line+1)
	c.version = doc
	c.start, c.end = doc.RuneOffset(first), doc.RuneOffset(last)
	c.offsets = c.offsets[:0]
	if cap(c.offsets) > 8192 && cap(c.offsets) > 4*(last-first) {
		c.offsets = nil
	}
	if last-first != c.end-c.start || (last-first >= 2 && doc.ByteAt(last-2) == '\r' && doc.ByteAt(last-1) == '\n') {
		var seg segmenter.Segmenter
		lineText := doc.Slice(first, last)
		if err := seg.InitWithString(lineText); err != nil {
			seg.Init([]rune(lineText))
		}
		it := seg.GraphemeIterator()
		for it.Next() {
			c.offsets = append(c.offsets, c.start+it.Grapheme().Offset)
		}
		c.offsets = append(c.offsets, c.end)
	}
	return c
}
func (b *TextBuffer) prevGrapheme(at int) int {
	if at <= 0 {
		return 0
	}
	c := b.lineAtRune(at - 1)
	if len(c.offsets) == 0 {
		return at - 1
	}
	return c.offsets[sort.SearchInts(c.offsets, at)-1]
}
func (b *TextBuffer) nextGrapheme(at int) int {
	if at >= b.document.Summary().Runes {
		return b.document.Summary().Runes
	}
	c := b.lineAtRune(at)
	if len(c.offsets) == 0 {
		return at + 1
	}
	return c.offsets[sort.SearchInts(c.offsets, at+1)]
}
func (b *TextBuffer) snapGrapheme(at int) int {
	if at <= 0 {
		return 0
	}
	if at >= b.document.Summary().Runes {
		return b.document.Summary().Runes
	}
	if b.document.Summary().Runes == b.document.Len() {
		// In ASCII only CRLF spans more than one rune. Resolve ties to
		// the right, as for the general grapheme segments below.
		if b.document.ByteAt(at-1) == '\r' && b.document.ByteAt(at) == '\n' {
			return at + 1
		}
		return at
	}
	c := b.lineAtRune(at)
	if len(c.offsets) == 0 {
		return at
	}
	i := sort.SearchInts(c.offsets, at)
	if i > 0 && at-c.offsets[i-1] < c.offsets[i]-at {
		return c.offsets[i-1]
	}
	return c.offsets[i]
}

// clusterEnds gives UTF-8 byte offsets after each grapheme. ASCII lines can
// use byte indices directly. The caller splits hard line breaks first.
func clusterEnds(text string) []int {
	if len(text) == utf8.RuneCountInString(text) && !strings.Contains(text, "\r\n") {
		return nil
	}
	var seg segmenter.Segmenter
	if seg.InitWithString(text) != nil {
		var offsets []int
		for at := range text {
			if at > 0 {
				offsets = append(offsets, at)
			}
		}
		return append(offsets, len(text))
	}
	offsets := make([]int, 0, len(text)/2)
	it := seg.GraphemeIterator()
	for it.Next() {
		g := it.Grapheme()
		offsets = append(offsets, g.OffsetInBytes+g.LengthInBytes)
	}
	return offsets
}
