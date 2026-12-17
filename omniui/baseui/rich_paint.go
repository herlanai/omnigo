package baseui

import "github.com/herlanai/omnigo/omniui/baseui/internal/paintcmd"

// A run owns a range in the previous frame's existing command and atlas
// scratch slices. No additional copy of the rendered document is kept.
// Layout and visual changes advance accessRevision. The clock alone can
// advance without invalidating these immutable text paragraphs.
type richPaintRun struct {
	revision            uint64
	scale               float64
	start, end          int
	first, limit, atlas int
	identity            *paintcmd.StaticRun
}

func staticRichText(e *Element) bool {
	return e.cullPaint && e.kind == CustomKind && e.surfacePainter == nil && e.iconSource == nil && !e.animated && e.onFrame == nil
}

// Only cache the first contiguous rich text block before any other atlas
// user. Its glyph offsets then have no dependencies on earlier callbacks.
// A changed command count or a readback barrier disables replay.
func (s *Surface) beginRichRun(b *paintBatch, previous richPaintRun, i int, scale float64) int {
	if !s.ownedFace || s.focusVisible || !staticRichText(s.entries[i].element) {
		return i
	}
	first := len(b.frame.Commands)
	if previous.revision == s.accessRevision && previous.scale == scale && previous.start == i &&
		previous.first == first && previous.limit > first && previous.limit <= cap(b.frame.Commands) &&
		previous.atlas <= cap(b.frame.Atlas) && previous.end <= len(s.entries) {
		b.frame.Commands = b.frame.Commands[:previous.limit]
		b.frame.Atlas = b.frame.Atlas[:previous.atlas]
		b.rich = previous
		return previous.end
	}
	end := i + 1
	for end < len(s.entries) && staticRichText(s.entries[end].element) {
		end++
	}
	b.rich = richPaintRun{revision: s.accessRevision, scale: scale, start: i, end: end, first: first}
	return i
}

func (b *paintBatch) finishRichRun() {
	b.rich.limit = len(b.frame.Commands)
	b.rich.atlas = len(b.frame.Atlas)
	if b.rich.identity == nil && b.rich.limit > b.rich.first {
		b.rich.identity = &paintcmd.StaticRun{First: b.rich.first, Limit: b.rich.limit}
	}
	b.frame.Static = b.rich.identity
}
