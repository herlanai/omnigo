package demos

import (
	"context"
	"time"
	"unicode"
	"unicode/utf8"
)

// Both offsets are UTF-8 byte boundaries in an immutable snapshot of the editor.
type markdownPlayback struct {
	source            string
	received, visible int
	cancel            context.CancelFunc
}

// Simulate small incoming chunks. Reveal only complete units, including when
// a word or paragraph crosses the boundary between two chunks.
func (p *markdownPlayback) advance(unit string) {
	for range 3 {
		if p.received == len(p.source) {
			break
		}
		r, size := utf8.DecodeRuneInString(p.source[p.received:])
		p.received += size
		end := false
		switch unit {
		case "character":
			end = true
		case "word":
			end = unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.Is(unicode.Han, r)
		case "sentence":
			end = r == '\n' || r == '.' || r == '!' || r == '?' || r == '。' || r == '！' || r == '？'
		case "line":
			end = r == '\n'
		case "paragraph":
			end = r == '\n' && p.received >= 2 && p.source[p.received-2] == '\n'
		case "immediate":
			end = true
		}
		if end {
			p.visible = p.received
		}
		if unit == "character" {
			break
		}
	}
	if p.received == len(p.source) {
		p.visible = p.received
	}
}

func (m *markdownDemo) stopPlayback() {
	if m.play != nil {
		m.play.cancel()
		m.play = nil
	}
}

func (m *markdownDemo) replay(task func(func() func())) {
	m.stopPlayback()
	if task == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &markdownPlayback{source: m.editor.Text.String(), cancel: cancel}
	m.play = p
	var schedule func()
	schedule = func() {
		task(func() func() {
			timer := time.NewTimer(24 * time.Millisecond)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return nil
			case <-timer.C:
			}
			return func() {
				if m.play != p {
					return
				}
				p.advance(m.unit)
				if p.received == len(p.source) {
					m.stopPlayback()
					return
				}
				schedule()
			}
		})
	}
	schedule()
}
