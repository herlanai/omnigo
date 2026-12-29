package baseui

import (
	"image"
	"image/color"
	"image/draw"
	"sort"
	"unicode/utf8"
)

func (m *editorMask) draw(p *Painter, x, baseline float64, ink color.NRGBA) {
	shape := m.shape
	src := shape.Mask
	bounds := src.Bounds()
	if m.pixels == nil || m.ink != ink {
		m.ink = ink
		m.pixels = image.NewRGBA(bounds)
		draw.DrawMask(m.pixels, bounds, image.NewUniform(ink), image.Point{}, src, bounds.Min, draw.Src)
	}
	p.Image(Rect{x + m.x, baseline - shape.Baseline, float64(bounds.Dx()) / shape.Scale, float64(bounds.Dy()) / shape.Scale}, m.pixels, 0)
}

func (l *editorLine) background(p *Painter, x, y, h float64) {
	for _, c := range l.cells {
		if c.style.Code {
			p.Fill(Rect{x + c.x, y + 1, c.w, h - 2}, p.theme.Muted, 0)
		}
	}
}

func (l *editorLine) highlight(p *Painter, x, y, h float64, a, c int, ink color.NRGBA) {
	l.spans(a, c, func(start, w float64) { p.Fill(Rect{x + start, y, w, h}, ink, 0) })
}

// Project the visible search hits once onto logical runes, then walk the
// visual cells in paint order. Dense queries must not rescan a long line
// once per match. Disjoint bidi runs retain their visual positions.
func (l *editorLine) highlightFind(p *Painter, f *codeFindIndex, origin, first, last int, x, y, h float64, ink color.NRGBA) {
	n := f.count()
	i := sort.Search(n, func(i int) bool { _, z := f.bytes(i); return z > first })
	if i >= n || l.n == 0 {
		return
	}
	if a, _ := f.bytes(i); a >= last {
		return
	}
	if i+1 == n {
		m := f.selection(i)
		l.highlight(p, x, y, h, m.Anchor-origin, m.Caret-origin, ink)
		return
	}
	if next, _ := f.bytes(i + 1); next >= last {
		m := f.selection(i)
		l.highlight(p, x, y, h, m.Anchor-origin, m.Caret-origin, ink)
		return
	}
	hits := make([]bool, l.n)
	for ; i < n; i++ {
		a, z := f.bytes(i)
		if a >= last {
			break
		}
		from, to := max(0, f.doc.RuneOffset(a)-origin), min(l.n, f.doc.RuneOffset(z)-origin)
		for j := from; j < to; j++ {
			hits[j] = true
		}
	}
	start, width := 0., 0.
	for _, cell := range l.cells {
		if cell.start >= 0 && cell.start < len(hits) && hits[cell.start] {
			if width == 0 {
				start = cell.x
			}
			width += cell.w
		} else if width > 0 {
			p.Fill(Rect{x + start, y, width, h}, ink, 0)
			width = 0
		}
	}
	if width > 0 {
		p.Fill(Rect{x + start, y, width, h}, ink, 0)
	}
}

func (l *editorLine) underline(p *Painter, x, y float64, a, c int, ink color.NRGBA) {
	l.spans(a, c, func(start, w float64) { p.Line(x+start, y, x+start+w, y, 1, ink) })
}

func (l *editorLine) paint(p *Painter, x, baseline float64, ink color.NRGBA, tokens []color.NRGBA, rich bool) {

	for i := 0; i < len(l.cells); {
		c := l.cells[i]
		fg := ink
		if c.start < len(tokens) {
			fg = tokens[c.start]
		}
		end := i + 1
		for end < len(l.cells) {
			n := l.cells[end]
			if n.mask != c.mask || n.style != c.style || n.start < len(tokens) && tokens[n.start] != fg {
				break
			}
			end++
		}
		if c.style.link != "" {
			fg = p.theme.Accent
		}
		last := l.cells[end-1]
		left, right := x+c.x, x+last.x+last.w
		if right >= p.clip.X && left < p.clip.X+p.clip.W {
			if c.mask != nil {
				clipped := p
				if i > 0 && l.cells[i-1].mask == c.mask || end < len(l.cells) && l.cells[end].mask == c.mask {
					clipped = p.Clipped(Rect{left, p.clip.Y, right - left, p.clip.H})
				}
				c.mask.draw(clipped, x, baseline, fg)
			} else {
				q := *p
				if rich && p.surface != nil {
					style := editorStyle(c.style)
					weight := [6]int{400, 700, 401, 701, 400, 700}[style]
					q.face = p.surface.rasterFace(textFaceKey{size: richEditSize, weight: weight, mono: style >= 4}, p.Scale())
				}
				q.Text(left, baseline, l.display[c.inkStart:last.inkStart+len(last.text)], fg)
			}
			if c.style.link != "" {
				p.Line(left, baseline+2, right, baseline+2, 1, fg)
			}
			if c.style.Strike {
				p.Line(left, baseline-richEditSize*.3, right, baseline-richEditSize*.3, 1, fg)
			}
		}
		i = end
	}
}

func (l *editorLine) paintInput(p *Painter, x, y, height, baseline float64, b *TextBuffer, fg color.NRGBA, a, c, markedStart, markedEnd int, focus, rich bool) {
	if rich {
		l.background(p, x, y, height)
	}
	l.highlight(p, x, y, height, a, c, p.theme.Selection)
	l.paint(p, x, baseline, fg, nil, rich)
	if focus && c >= 0 && c <= l.n {
		cx := x + l.stop(c, b.affinity.trailing).x
		p.Fill(Rect{cx, y, 1, height}, p.theme.Focus, 0)
	}
	if markedEnd > markedStart {
		l.underline(p, x, baseline+2, markedStart, markedEnd, p.theme.Focus)
	}
}

func (s *Surface) drawRichEditor(p *Painter, item entry, fg color.NRGBA, a, c, markedStart, markedEnd int) {
	e, r := item.element, item.bounds
	rows := e.richEditor.rows(max(1, r.W-24))
	first := max(0, int((p.clip.Y-r.Y-8)/richEditHeight)-1)
	last := min(len(rows), int((p.clip.Y+p.clip.H-r.Y-8)/richEditHeight)+2)
	current := e.richEditor.rowAt(rows, c)
	for i := first; i < last; i++ {
		row := e.richEditor.visibleRow(rows[i])
		y := r.Y + 8 + float64(i)*richEditHeight
		row.line.paintInput(p, r.X+12, y, richEditHeight, y+16, e.buffer, fg, a-row.start, c-row.start, markedStart-row.start, markedEnd-row.start, s.focus == e.id && current == i, true)
	}
}

// Paint syntax, diagnostics and brackets from logical ranges onto the same
// visual runs used by native text and pointer hit testing.
func (s *Surface) drawVisualCode(p *Painter, item entry, l *editorLine, source string, v codeVisualLine, offset, physical, a, c, ma, mz, pairA, pairB int, x, y, h, baseline float64, current bool, appearance CodeEditorAppearance, sel color.NRGBA, selections []CodeSelection) {
	e := item.element
	b := e.buffer
	local := func(at int) int {
		if at < v.Start {
			return -1
		}
		if at > v.End {
			return l.n + 1
		}
		return utf8.RuneCountInString(source[v.Start:at])
	}
	var tokens []color.NRGBA
	origin := 0
	if ma < 0 {
		origin = b.document.RuneOffset(offset + v.Start)
		if f := e.codeConfig.find; f != nil && f.doc.Same(b.document) {
			// Only intersecting matches need to be projected onto this
			// visual line, including in wrapped and bidirectional text.
			tint := s.theme.Chart[3]
			tint.A = 68
			l.highlightFind(p, f, origin, offset+v.Start, offset+v.End, x, y, h, tint)
		}
		if v.Line < len(e.codeRows) {
			for _, run := range e.codeConfig.pages.row(e.codeRows, v.Line) {
				if physical >= v.End {
					break
				}
				end := physical + len(run.text)
				if run.style > 0 && end > v.Start {
					if tokens == nil {
						tokens = make([]color.NRGBA, l.n)
						for i := range tokens {
							tokens[i] = appearance.Text
						}
					}
					fg := s.theme.Chart[(run.style-1)%len(s.theme.Chart)]
					if custom := e.codeConfig.TokenColors[(run.style-1)%len(e.codeConfig.TokenColors)]; custom.A != 0 {
						fg = custom
					}
					for i, z := max(0, local(physical)), min(l.n, local(end)); i < z; i++ {
						tokens[i] = fg
					}
				}
				physical = end
			}
		}
		for _, at := range []int{pairA, pairB} {
			if at >= v.Start && at < v.End {
				i := local(at)
				l.spans(i, i+1, func(cx, w float64) {
					box := Rect{x + cx, y, max(1, w), h}
					p.Fill(box, blend(appearance.MatchingBracket, appearance.Background, .9), 0)
					p.Stroke(box, appearance.MatchingBracket, 0, 1)
				})
			}
		}
		for _, extra := range selections {
			l.highlight(p, x, y, h, extra.Anchor-origin, extra.Caret-origin, sel)
		}
	}
	l.highlight(p, x, y, h, local(a), local(c), sel)
	l.paint(p, x, baseline, appearance.Text, tokens, false)
	if ma >= 0 {
		l.underline(p, x, baseline+2, local(ma), local(mz), s.theme.Focus)
	} else {
		for _, d := range e.codeConfig.Diagnostics {
			col := s.theme.Danger
			if d.Severity == 2 {
				col = s.theme.Chart[3]
			} else if d.Severity > 2 {
				col = s.theme.Focus
			}
			start, end := d.Start-origin, d.End-origin
			wave := func(left, width float64) {
				right := x + left + width
				yy := y + h - 2
				for xx := x + left; xx < right; xx += 4 {
					mid := min(right, xx+2)
					p.Line(xx, yy, mid, yy-2, 1, col)
					p.Line(mid, yy-2, min(right, xx+4), yy, 1, col)
				}
			}
			if start == end && start >= 0 && start <= l.n {
				wave(l.stop(start, false).x, 6)
			} else {
				l.spans(start, end, wave)
			}
		}
	}
	if state := e.codeConfig.foldState; state != nil && state.Folded[v.Line] {
		p.Text(x+l.width+8, baseline, "…", appearance.LineNumber)
	}
	if s.focus == e.id {
		if current {
			cx := x + l.stop(max(0, min(l.n, local(c))), b.affinity.trailing).x
			if e.codeConfig.CursorBlock {
				p.Stroke(Rect{cx, y, max(1, e.fontSize*.6), h}, appearance.MatchingBracket, 0, 1)
			} else {
				p.Fill(Rect{cx, y, 1, h}, appearance.Cursor, 0)
			}
		}
		if ma < 0 {
			for _, extra := range selections {
				at := extra.Caret - origin
				if at >= 0 && at <= l.n {
					p.Fill(Rect{x + l.stop(at, b.extraAffinity[extra].trailing).x, y, 1, h}, appearance.Cursor, 0)
				}
			}
		}
	}
}
