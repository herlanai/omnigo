package baseui

import (
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

func codeExpanded(text string, column int) string {
	if !strings.ContainsRune(text, '\t') {
		return text
	}
	var out strings.Builder
	for _, r := range text {
		if r == '\t' {
			count := 4 - column%4
			out.WriteString(strings.Repeat(" ", count))
			column += count
		} else {
			out.WriteRune(r)
			column++
			if r == '\n' {
				column = 0
			}
		}
	}
	return out.String()
}

// codeAdvance retains fractional widths and kerning across syntax runs.
// Measuring each prefix independently makes minified source quadratic.
type codeAdvance struct {
	face     font.Face
	width    fixed.Int26_6
	previous rune
	column   int
}

func (a *codeAdvance) add(r rune) {
	if r == '\t' {
		for n := 4 - a.column%4; n > 0; n-- {
			a.add(' ')
		}
		return
	}
	if a.column != 0 {
		a.width += a.face.Kern(a.previous, r)
	}
	delta, _ := a.face.GlyphAdvance(r)
	a.width += delta
	a.column++
	a.previous = r
}

func codeTextWidth(metrics *Surface, text string) float64 {
	return metrics.textWidth(codeExpanded(text, 0))
}

type codeVisualLine struct {
	Start, End, Line int
	Continued        bool
	levels           string
}

// Visual rows retain byte offsets into the unchanged source. Wrapping never
// inserts line breaks into the document or its undo history.
func codeVisualLines(source string, width float64, face font.Face) []codeVisualLine {
	return layoutCodeRows(nil, source, width, face, "", 0)
}

func (b *TextBuffer) wrappedCode(source string, width float64, face font.Face, family string, size float64) []codeVisualLine {
	return layoutCodeRows(b, source, width, face, family, size)
}

func layoutCodeRows(b *TextBuffer, source string, width float64, face font.Face, family string, size float64) []codeVisualLine {
	result := make([]codeVisualLine, 0, strings.Count(source, "\n")+1)
	start, line := 0, 0
	for raw := range strings.SplitSeq(source, "\n") {
		end := start + len(raw)
		switch {
		case width >= 1e20:
			result = append(result, codeVisualLine{Start: start, End: end, Line: line})
		case b != nil && (b.shaper != nil || b.paragraphDirection == RightToLeft || editorBidi(raw)):
			l := b.visualLine(editorLineKey{text: raw, family: family, size: size, code: true}, face, nil)
			l.wrap(raw, width, func(a, z, _ int, levels string) {
				result = append(result, codeVisualLine{Start: start + a, End: start + z, Line: line, Continued: a > 0, levels: levels})
			})
		default:
			result = appendPlainCodeRows(result, source, start, end, line, width, face)
		}
		start = end + 1
		line++
	}
	return result
}

func appendPlainCodeRows(result []codeVisualLine, source string, start, end, line int, width float64, face font.Face) []codeVisualLine {
	segment, advance, continued := start, 0.0, false
	column := 0
	ends := clusterEnds(source[start:end])
	for at, cluster := start, 0; at < end; cluster++ {
		next := at + 1
		if ends != nil {
			next = start + ends[cluster]
		}
		step, columns := 0.0, 0
		if source[at] == '\t' {
			columns = 4 - column%4
			space, _ := face.GlyphAdvance(' ')
			step = float64(space) / 64 * float64(columns)
		} else {
			for _, r := range source[at:next] {
				a, _ := face.GlyphAdvance(r)
				step += float64(a) / 64
				columns++
			}
		}
		if at > segment && advance+step > width {
			result = append(result, codeVisualLine{Start: segment, End: at, Line: line, Continued: continued})
			segment = at
			advance = 0
			continued = true
			column = 0
			if source[at] == '\t' {
				columns = 4
				space, _ := face.GlyphAdvance(' ')
				step = float64(space) / 64 * 4
			}
		}
		advance += step
		column += columns
		at = next
	}
	result = append(result, codeVisualLine{Start: segment, End: end, Line: line, Continued: continued})
	return result
}

var codeFontCache sync.Map

func codeFamily(family string) *opentype.Font {
	family = strings.TrimSpace(family)
	if family == "" || strings.EqualFold(family, "monospace") {
		return nil
	}
	if cached, ok := codeFontCache.Load(family); ok {
		return cached.(*opentype.Font)
	}
	var found *opentype.Font
	home, _ := os.UserHomeDir()
	roots := []string{"/System/Library/Fonts", "/System/Library/Fonts/Supplemental", "/Library/Fonts", filepath.Join(home, "Library/Fonts"), "/usr/share/fonts/truetype", "/usr/share/fonts/truetype/dejavu"}
	for _, root := range roots {
		files, _ := os.ReadDir(root)
		for _, file := range files {
			if file.IsDir() {
				continue
			}
			name := strings.TrimSuffix(file.Name(), filepath.Ext(file.Name()))
			compact := func(s string) string {
				return strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(s, " ", ""), "-", ""))
			}
			fileFamily := family
			for _, suffix := range []string{" Bold Italic", " Bold", " Italic", " Regular", " Oblique"} {
				if strings.HasSuffix(fileFamily, suffix) {
					fileFamily = strings.TrimSuffix(fileFamily, suffix)
					break
				}
			}
			if !strings.HasPrefix(compact(name), compact(fileFamily)) {
				continue
			}
			data, err := os.ReadFile(filepath.Join(root, file.Name()))
			if err != nil {
				continue
			}
			candidates := []*opentype.Font{}
			if f, e := opentype.Parse(data); e == nil {
				candidates = append(candidates, f)
			} else if c, e := opentype.ParseCollection(data); e == nil {
				for i := 0; i < c.NumFonts(); i++ {
					if f, e := c.Font(i); e == nil {
						candidates = append(candidates, f)
					}
				}
			}
			for _, f := range candidates {
				name, _ := f.Name(nil, sfnt.NameIDFull)
				familyName, _ := f.Name(nil, sfnt.NameIDFamily)
				subfamily, _ := f.Name(nil, sfnt.NameIDSubfamily)
				regular := subfamily == "" || strings.EqualFold(subfamily, "Regular") || strings.EqualFold(subfamily, "Book") || strings.EqualFold(subfamily, "Normal")
				if (strings.EqualFold(familyName, family) && regular) || strings.EqualFold(name, family) || strings.EqualFold(name, family+" Regular") || strings.EqualFold(familyName+" "+subfamily, family) {
					found = f
					break
				}
			}
			if found != nil {
				break
			}
		}
		if found != nil {
			break
		}
	}
	// A typed nil records an unavailable family so a missing font is not rescanned
	// on every frame. The caller receives the bundled monospaced fallback.
	codeFontCache.Store(family, found)
	return found
}
func codeEditorFace(o CodeEditorOptions, size float64) font.Face {
	if o.FontFamily == "system-monospace" {
		if face := platformSystemFace("system-monospace", 400, size); face != nil {
			return face
		}
		o.FontFamily = "Menlo"
	}
	if f := codeFamily(o.FontFamily); f != nil {
		if face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone}); err == nil {
			return withSystemFallback(face, size)
		}
	}
	return weightedFace(400, true, size)
}
func codeTextTop(e *Element) float64 {
	if e.inputInset != nil {
		return *e.inputInset
	}
	if e.codeConfig != nil && e.codeConfig.Appearance != nil {
		return e.codeConfig.Appearance.PaddingTop
	}
	return 8
}
func codeLineHeight(e *Element, metrics *Surface) float64 {
	if e.codeConfig != nil && e.codeConfig.LineHeight > 0 {
		return math.Round(e.fontSize * e.codeConfig.LineHeight)
	}
	return metrics.lineHeight()
}
func codeRowsAt(e *Element, source string, width float64, metrics *Surface) []codeVisualLine {
	wrapWidth := 1e20
	if e.codeConfig != nil {
		if e.codeConfig.SoftWrap {
			wrapWidth = max(1, width-inputTextInset(e)-12)
		}
		if state := e.codeConfig.foldState; state != nil {
			return state.visualRows(source, wrapWidth, *e.codeConfig, metrics.face)
		}
		return e.buffer.wrappedCode(source, wrapWidth, metrics.face, e.codeConfig.FontFamily, e.codeConfig.FontSize)
	}
	return codeVisualLines(source, wrapWidth, metrics.face)
}
func codeRowForOffset(rows []codeVisualLine, offset int) int {
	i := sort.Search(len(rows), func(i int) bool {
		return offset < rows[i].End || offset == rows[i].End && (i+1 == len(rows) || rows[i+1].Start != offset)
	})
	return min(i, max(0, len(rows)-1))
}
func (s *Surface) drawConfiguredCode(p *Painter, item entry) {
	e, r := item.element, item.bounds
	b := e.buffer
	state := e.codeConfig.foldState
	direct := !e.codeConfig.SoftWrap && (state == nil || len(state.Folded) == 0) && b.Composition() == ""
	var source string
	if !direct {
		source = b.String()
	}
	a, c := b.Selection()
	anchor, caret := b.document.FromRune(a), b.document.FromRune(c)
	markedStart, markedEnd := -1, -1
	if s.focus == e.id && b.Composition() != "" {
		if state, ok := s.NativeText(); ok {
			source = state.Text
			anchor, caret, _ = rangeBytes(source, state.Selected)
			markedStart, markedEnd, _ = rangeBytes(source, state.Marked)
		}
	}
	metrics := s.textSurface(e)
	var rows []codeVisualLine
	if !direct {
		rows = codeRowsAt(e, source, r.W, metrics)
	}
	height := codeLineHeight(e, metrics)
	inset := inputTextInset(e)
	appearance := CodeEditorAppearance{Background: s.theme.Background, Text: s.theme.Text, LineNumber: s.theme.MutedText, ActiveLineNumber: s.theme.Text, Selection: s.theme.Selection, InactiveSelection: s.theme.Selection, Cursor: s.theme.Focus, MatchingBracket: s.theme.Focus, IndentGuide: s.theme.Border}
	if custom := e.codeConfig.Appearance; custom != nil {
		appearance = *custom
	}
	p.Fill(r, appearance.Background, 0)
	p.clip = intersect(p.clip, r)
	if e.codeConfig.Gutter != nil && state != nil {
		p.clip = intersect(p.clip, Rect{r.X + state.Scroll.X + lineGutterWidth, r.Y, r.W, r.H})
	}
	top := codeTextTop(e)
	selectionColor := appearance.Selection
	if s.focus != e.id {
		selectionColor = appearance.InactiveSelection
	}
	first := max(0, int((p.clip.Y-r.Y-top)/height)-1)
	last := int((p.clip.Y+p.clip.H-r.Y-top)/height) + 2
	offset := 0
	if direct {
		// The unwrapped viewport is a contiguous byte interval of the rope.
		// Rebase all selection and diagnostic positions to the same window.
		last = min(last, b.document.LineCount())
		if first >= last {
			return
		}
		offset = b.document.LineStart(first)
		source = b.document.Slice(offset, b.document.LineStart(last))
		anchor -= offset
		caret -= offset
	} else {
		last = min(last, len(rows))
	}
	rowAt := func(at int) int {
		if direct {
			return b.document.LineOf(at + offset)
		}
		return codeCaretRow(rows, at, b)
	}
	current := rowAt(caret)
	pairA, pairB := -1, -1
	selections := e.codeConfig.Selections
	if len(b.extra) > 0 {
		if len(selections) == 0 {
			selections = b.extra
		} else {
			selections = append(selections[:len(selections):len(selections)], b.extra...)
		}
	}
	if state != nil && markedStart < 0 {
		pairA, pairB = state.matchingBrackets()
		pairA -= offset
		pairB -= offset
	}
	for row := first; row < last; row++ {
		var visual codeVisualLine
		if direct {
			visual = codeVisualLine{Line: row, Start: b.document.LineStart(row) - offset, End: b.document.LineEnd(row) - offset}
		} else {
			visual = rows[row]
		}
		y := r.Y + top + float64(row)*height
		baseline := y + (height-float64((metrics.face.Metrics().Ascent+metrics.face.Metrics().Descent).Ceil()))/2 + float64(metrics.face.Metrics().Ascent.Ceil())
		if row == current && e.codeConfig.ActiveLine.A != 0 {
			p.Fill(Rect{r.X + inset, y, r.W - inset, height}, e.codeConfig.ActiveLine, 0)
		}
		physicalStart := visual.Start
		for physicalStart > 0 && source[physicalStart-1] != '\n' {
			physicalStart--
		}
		columns := 0
		for at := physicalStart; at < len(source); at++ {
			if source[at] == ' ' {
				columns++
			} else if source[at] == '\t' {
				columns += 4
			} else {
				break
			}
		}
		unit := metrics.textWidth(" ")
		for col := 4; col <= columns; col += 4 {
			gx := r.X + inset + float64(col)*unit
			p.Fill(Rect{gx, y, 1, height}, appearance.IndentGuide, 0)
		}
		if !visual.Continued {
			number := strconv.Itoa(visual.Line + 1)
			numberColor := appearance.LineNumber
			if row == current {
				numberColor = appearance.ActiveLineNumber
			}
			p.Text(r.X+inset-29-metrics.textWidth(number), baseline, number, numberColor)
			if state != nil {
				if _, ok := state.foldRanges[visual.Line]; ok {
					marker := "▾"
					if state.Folded[visual.Line] {
						marker = "▸"
					}
					if state.Folded[visual.Line] || s.hover == e.id {
						p.Text(r.X+inset-16, baseline, marker, appearance.LineNumber)
					}
				}
			}
		}
		if text := source[visual.Start:visual.End]; visual.levels != "" || editorSpecial(e, text) {
			line := metrics.editorFragment(e, text, visual.levels)
			s.drawVisualCode(p, item, line, source, visual, offset, physicalStart, anchor, caret, markedStart, markedEnd, pairA, pairB, r.X+inset, y, height, baseline, row == current, appearance, selectionColor, selections)
			continue
		}
		for _, at := range []int{pairA, pairB} {
			if at >= visual.Start && at < visual.End {
				_, n := utf8.DecodeRuneInString(source[at:])
				gx := r.X + inset + codeTextWidth(metrics, source[visual.Start:at])
				gw := codeTextWidth(metrics, source[at:at+n])
				p.Fill(Rect{gx, y, max(1, gw), height}, blend(appearance.MatchingBracket, appearance.Background, .9), 0)
				p.Stroke(Rect{gx, y, max(1, gw), height}, appearance.MatchingBracket, 0, 1)
			}
		}
		lo, hi := max(min(anchor, caret), visual.Start), min(max(anchor, caret), visual.End)
		if hi > lo {
			left := r.X + inset + codeTextWidth(metrics, source[visual.Start:lo])
			right := r.X + inset + codeTextWidth(metrics, source[visual.Start:hi])
			p.Fill(Rect{left, y, right - left, height}, selectionColor, 0)
		}
		if markedStart < 0 {
			for _, selection := range selections {
				a, z := b.document.FromRune(selection.Anchor)-offset, b.document.FromRune(selection.Caret)-offset
				lo, hi := max(min(a, z), visual.Start), min(max(a, z), visual.End)
				if hi > lo {
					left := r.X + inset + codeTextWidth(metrics, source[visual.Start:lo])
					right := r.X + inset + codeTextWidth(metrics, source[visual.Start:hi])
					p.Fill(Rect{left, y, right - left, height}, selectionColor, 0)
				}
			}
		}
		x := r.X + inset
		if markedStart < 0 && visual.Line < len(e.codeRows) {
			physical := physicalStart
			advance := codeAdvance{face: metrics.face}
			for _, run := range e.codeConfig.pages.row(e.codeRows, visual.Line) {
				if physical >= visual.End || x > p.clip.X+p.clip.W+e.fontSize {
					break
				}
				end := physical + len(run.text)
				lo, hi := max(physical, visual.Start), min(end, visual.End)
				if hi > lo {
					fg := appearance.Text
					if run.style > 0 {
						fg = s.theme.Chart[(run.style-1)%len(s.theme.Chart)]
						if custom := e.codeConfig.TokenColors[(run.style-1)%len(e.codeConfig.TokenColors)]; custom.A != 0 {
							fg = custom
						}
					}
					// Bound glyph rendering even for a single multi-megabyte string.
					for lo < hi && x <= p.clip.X+p.clip.W+e.fontSize {
						stop := min(lo+256, hi)
						for stop < hi && !utf8.RuneStart(source[stop]) {
							stop++
						}
						col := advance.column
						for _, r := range source[lo:stop] {
							advance.add(r)
						}
						next := r.X + inset + float64(advance.width.Ceil())
						if next >= p.clip.X-e.fontSize {
							p.Text(x, baseline, codeExpanded(source[lo:stop], col), fg)
						}
						x = next
						lo = stop
					}
				}
				physical = end
			}
		} else {
			p.Text(x, baseline, codeExpanded(source[visual.Start:visual.End], 0), appearance.Text)
		}
		if markedStart < 0 {
			for _, diagnostic := range e.codeConfig.Diagnostics {
				start, end := b.document.FromRune(diagnostic.Start)-offset, b.document.FromRune(diagnostic.End)-offset
				lo, hi := max(start, visual.Start), min(end, visual.End)
				if hi < lo || start > visual.End || end < visual.Start {
					continue
				}
				left := r.X + inset + codeTextWidth(metrics, source[visual.Start:lo])
				right := r.X + inset + codeTextWidth(metrics, source[visual.Start:hi])
				if right <= left {
					right = left + metrics.textWidth(" ")
				}
				col := s.theme.Danger
				if diagnostic.Severity == 2 {
					col = s.theme.Chart[3]
				} else if diagnostic.Severity > 2 {
					col = s.theme.Focus
				}
				yy := y + height - 2
				for xx := left; xx < right; xx += 4 {
					mid := min(right, xx+2)
					last := min(right, xx+4)
					p.Line(xx, yy, mid, yy-2, 1, col)
					p.Line(mid, yy-2, last, yy, 1, col)
				}
			}
		}
		if state != nil && state.Folded[visual.Line] {
			p.Text(x+8, baseline, "…", appearance.LineNumber)
		}
		if s.focus == e.id && row == current {
			cx := r.X + inset + codeTextWidth(metrics, source[visual.Start:max(visual.Start, min(caret, visual.End))])
			width := 1.0
			if e.codeConfig.CursorBlock {
				width = metrics.textWidth(" ")
				p.Stroke(Rect{cx, y, width, height}, appearance.MatchingBracket, 0, 1)
			} else {
				p.Fill(Rect{cx, y, width, height}, appearance.Cursor, 0)
			}
		}
		if s.focus == e.id && markedStart < 0 {
			for _, selection := range selections {
				caret := b.document.FromRune(selection.Caret) - offset
				if rowAt(caret) == row {
					cx := r.X + inset + codeTextWidth(metrics, source[visual.Start:max(visual.Start, min(caret, visual.End))])
					p.Fill(Rect{cx, y, 1, height}, appearance.Cursor, 0)
				}
			}
		}
		lo, hi = max(markedStart, visual.Start), min(markedEnd, visual.End)
		if markedStart >= 0 && hi > lo {
			left := r.X + inset + codeTextWidth(metrics, source[visual.Start:lo])
			right := r.X + inset + codeTextWidth(metrics, source[visual.Start:hi])
			p.Line(left, baseline+2, right, baseline+2, 1, s.theme.Focus)
		}
	}
}
