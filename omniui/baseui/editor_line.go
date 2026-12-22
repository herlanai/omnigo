package baseui

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	ubidi "github.com/go-text/typesetting/bidi"
	"golang.org/x/image/font"
	"golang.org/x/text/unicode/bidi"
)

// EditorShaper supplies OpenType positioning for a single directional,
// single-style run. Calls are UI-confined. Return an error to use the
// control's font instead. See omniui/plugins/typeset for an implementation.
type EditorShaper interface {
	ShapeEditorRun(text string, size float64, rtl bool, format TextFormat) (EditorShape, error)
}

// EditorShape has one advance per logical rune in logical pixels. The mask
// starts at the left edge of the visual run. It must remain immutable.
// Baseline is the logical distance from its top, Scale is pixels per DIP.
type EditorShape struct {
	Advances        []float64
	Mask            *image.Alpha
	Baseline, Scale float64
}

// SetEditorShaper selects an optional run shaper for Input, Textarea,
// CodeEditor and RichTextEditor. Pass nil to restore native control fonts.
// Install it once on the UI goroutine before building the view.
func (b *TextBuffer) SetEditorShaper(shaper EditorShaper) {
	b.shaper = shaper
	b.lines = nil
	b.shapeVersion++
	b.affinity = editorAffinity{}
}

type editorAffinity struct {
	trailing bool
	goal     bool
	x        float64
}

type editorCell struct {
	inkStart   int
	start, end int
	text       string
	x, w       float64
	rtl        bool
	level      ubidi.Level
	style      richStyleMark
	mask       *editorMask
}
type editorMask struct {
	shape  EditorShape
	pixels *image.RGBA
	ink    color.NRGBA
	x      float64
}
type editorLine struct {
	display string
	cells   []editorCell // left to right, endpoints are logical rune offsets
	width   float64
	n       int
	styles  []richRun
	rtl     bool
}

type editorLineKey struct {
	text, family string
	size         float64
	code, rich   bool
	levels       string // paragraph base followed by one level per logical rune of a wrapped row
}
type editorLineCache struct {
	lines        map[editorLineKey][]*editorLine
	count, bytes int
}

func editorBidi(text string) bool {
	for _, r := range text {
		if r < 0x590 {
			continue
		}
		prop, _ := bidi.LookupRune(r)
		switch prop.Class() {
		case bidi.R, bidi.AL, bidi.AN, bidi.RLE, bidi.RLO, bidi.RLI, bidi.FSI, bidi.LRI, bidi.LRO, bidi.LRE:
			return true
		}
	}
	return false
}

func editorSpecial(e *Element, text string) bool {
	return e.richEditor != nil || (!e.password && !e.selectableText && !e.inputMethod && e.otpLength == 0 && (e.buffer.shaper != nil || e.buffer.paragraphDirection != InheritDirection || editorBidi(text)))
}

// SetParagraphDirection chooses the base embedding direction for editing.
// InheritDirection (the default) resolves it from the first strong character
// outside isolates. This setting never changes logical text or offsets.
func (b *TextBuffer) SetParagraphDirection(direction LayoutDirection) {
	if direction > RightToLeft {
		panic("baseui: invalid paragraph direction")
	}
	if direction == b.paragraphDirection {
		return
	}
	b.paragraphDirection = direction
	b.lines = nil
	b.shapeVersion++
	b.affinity = editorAffinity{}
	b.extraAffinity = nil
}

func resolveEditorDirection(text string, cells []editorCell, direction LayoutDirection) bool {
	if direction != RightToLeft && !editorBidi(text) {
		return false
	}
	var p ubidi.Paragraph
	base := ubidi.Neutral
	if direction == LeftToRight {
		base = ubidi.LeftToRight
	}
	if direction == RightToLeft {
		base = ubidi.RightToLeft
	}
	runs := p.SegmentString(text, base)
	i := 0
	for j := 0; j < runs.NumRuns(); j++ {
		run := runs.Run(j)
		for i < len(cells) && cells[i].start < run.End {
			cells[i].level = run.Level
			cells[i].rtl = run.Level%2 != 0
			i++
		}
	}
	if direction != InheritDirection {
		return direction == RightToLeft
	}
	depth := 0
	for _, r := range text {
		prop, _ := bidi.LookupRune(r)
		switch prop.Class() {
		case bidi.LRI, bidi.RLI, bidi.FSI:
			depth++
		case bidi.PDI:
			depth = max(0, depth-1)
		case bidi.R, bidi.AL:
			if depth == 0 {
				return true
			}
		case bidi.L:
			if depth == 0 {
				return false
			}
		}
	}
	return false
}

// UAX #9 rule L2, applied to complete graphemes. A numeric run in an RTL
// span is reversed twice and stays readable without digit heuristics.
func reorderEditorCells(cells []editorCell) {
	var top ubidi.Level
	for i := range cells {
		top = max(top, cells[i].level)
	}
	for level := top; level > 0; level-- {
		for i := 0; i < len(cells); {
			if cells[i].level < level {
				i++
				continue
			}
			end := i + 1
			for end < len(cells) && cells[end].level >= level {
				end++
			}
			slices.Reverse(cells[i:end])
			i = end
		}
	}
}

func editorStyle(mark richStyleMark) int {
	return richStyle(TextSpan{Bold: mark.Bold, Italic: mark.Italic, Code: mark.Code, Monospace: mark.monospace})
}

type editorFaces [6]font.Face

func (faces *editorFaces) close() {
	for _, f := range faces {
		if f != nil {
			f.Close()
		}
	}
}
func (b *TextBuffer) visualLine(key editorLineKey, face font.Face, styles []richRun) *editorLine {
	var faces editorFaces
	defer faces.close()
	return b.layoutEditorLine(key, face, styles, &faces)
}
func (b *TextBuffer) layoutEditorLine(key editorLineKey, face font.Face, styles []richRun, faces *editorFaces) *editorLine {
	cache := b.lines
	if cache != nil {
		for _, l := range cache.lines[key] {
			if slices.Equal(l.styles, styles) {
				return l
			}
		}
	}
	// A short visible line can be a slice of a multi-megabyte virtual
	// source. Do not pin that source across revisions through the cache.
	key.text = strings.Clone(key.text)
	clusters := clusterLine{key.text, clusterEnds(key.text)}
	line := &editorLine{styles: slices.Clone(styles), cells: make([]editorCell, clusters.count())}
	var style richStyleMark
	styleIndex, styleEnd := 0, 0
	for i := range line.cells {
		for styleIndex < len(styles) && line.n >= styleEnd {
			style = styles[styleIndex].style
			styleEnd += styles[styleIndex].length
			styleIndex++
		}
		t := key.text[clusters.at(i):clusters.at(i+1)]
		start := line.n
		line.n += utf8.RuneCountInString(t)
		line.cells[i] = editorCell{start: start, end: line.n, text: t, style: style}
	}
	if key.levels == "" {
		line.rtl = resolveEditorDirection(key.text, line.cells, b.paragraphDirection)
	} else {
		line.rtl = key.levels[0] != 0
		for i := range line.cells {
			c := &line.cells[i]
			c.level = ubidi.Level(key.levels[1+c.start])
			c.rtl = c.level%2 != 0
		}
	}
	size := len(key.text) + len(key.levels) + len(line.cells)*112
	column := 0
	for i := 0; i < len(line.cells); {
		end := i + 1
		c := &line.cells[i]
		for end < len(line.cells) && line.cells[end].style == c.style && line.cells[end].level == c.level && line.cells[end].text != "\t" && c.text != "\t" {
			end++
		}
		if b.shaper != nil && c.text != "\t" && c.text != "\r" {
			format := c.style.TextFormat
			format.Code = format.Code || c.style.monospace
			run := key.text[clusters.at(i):clusters.at(end)]
			shape, err := b.shaper.ShapeEditorRun(run, key.size, c.rtl, format)
			if err == nil && shape.valid(line.cells[end-1].end-c.start) {
				mask := &editorMask{shape: shape}
				size += 5*len(shape.Mask.Pix) + 8*len(shape.Advances)
				for j := i; j < end; j++ {
					cell := &line.cells[j]
					cell.mask = mask
					for _, a := range shape.Advances[cell.start-c.start : cell.end-c.start] {
						cell.w += a
					}
					column += cell.end - cell.start
				}
				i = end
				continue
			}
		}
		f := face
		if key.rich {
			style := editorStyle(c.style)
			if faces[style] == nil {
				faces[style] = richFace(style, key.size)
			}
			f = faces[style]
		}
		for j := i; j < end; j++ {
			cell := &line.cells[j]
			switch cell.text {
			case "\t":
				cell.text = strings.Repeat(" ", 4-column%4)
				column += len(cell.text)
			case "\r", "\u061c", "\u200e", "\u200f", "\u202a", "\u202b", "\u202c", "\u202d", "\u202e", "\u2066", "\u2067", "\u2068", "\u2069":
				cell.text = ""
			default:
				if cell.rtl && cell.end-cell.start == 1 {
					r, _ := utf8.DecodeRuneInString(cell.text)
					if prop, _ := bidi.LookupRune(r); prop.IsBracket() {
						cell.text = bidi.ReverseString(cell.text)
					}
				}
				column += cell.end - cell.start
			}
			cell.w = max(0, float64(font.MeasureString(f, cell.text))/64)
		}
		i = end
	}
	reorderEditorCells(line.cells)
	var display strings.Builder
	display.Grow(len(key.text))
	for i := range line.cells {
		c := &line.cells[i]
		c.x = line.width
		c.inkStart = display.Len()
		display.WriteString(c.text)
		if c.mask != nil && (i == 0 || line.cells[i-1].mask != c.mask) {
			c.mask.x = c.x
		}
		line.width += c.w
	}
	line.display = display.String()
	size += display.Len()
	const budget = 4 << 20
	if size <= budget/2 {
		if cache == nil || cache.count >= 256 || cache.bytes+size > budget {
			cache = &editorLineCache{lines: make(map[editorLineKey][]*editorLine)}
			b.lines = cache
		}
		cache.lines[key] = append(cache.lines[key], line)
		cache.count++
		cache.bytes += size
	}
	return line
}

func (s EditorShape) valid(n int) bool {
	if s.Mask == nil || len(s.Advances) != n || s.Mask.Bounds().Empty() || !(s.Scale >= .5 && s.Scale <= 8) || !finite(s.Baseline) {
		return false
	}
	for _, a := range s.Advances {
		if !finite(a) || a < 0 || a > 16384 {
			return false
		}
	}
	return true
}

func (m *Surface) editorLine(e *Element, text string) *editorLine {
	return m.editorFragment(e, text, "")
}

func (m *Surface) editorFragment(e *Element, text, levels string) *editorLine {
	size, family := e.fontSize, e.fontFamily
	if size == 0 {
		size = m.theme.FontSize
	}
	if family == "" {
		family = m.theme.FontFamily
	}
	if e.codeConfig != nil {
		family = e.codeConfig.FontFamily
	}
	return e.buffer.visualLine(editorLineKey{text: text, family: family, size: size, code: e.codeConfig != nil, levels: levels}, m.face, nil)
}

type editorStop struct {
	at       int
	x        float64
	trailing bool
}

func (c editorCell) edge(right bool) editorStop {
	x := c.x
	if right {
		x += c.w
	}
	if right == c.rtl {
		return editorStop{at: c.start, x: x}
	}
	return editorStop{at: c.end, x: x, trailing: true}
}

func (l *editorLine) stop(at int, trailing bool) editorStop {
	var other editorStop
	for _, c := range l.cells {
		if at == c.start {
			other = c.edge(c.rtl)
			if !trailing {
				return other
			}
		} else if at == c.end {
			other = c.edge(!c.rtl)
			if trailing {
				return other
			}
		} else if at > c.start && at < c.end {
			return c.edge((at-c.start >= c.end-at) != c.rtl)
		}
	}
	return other
}

func (l *editorLine) hit(x float64) editorStop {
	for _, c := range l.cells {
		if x < c.x+c.w {
			return c.edge(x >= c.x+c.w/2)
		}
	}
	if len(l.cells) > 0 {
		return l.cells[len(l.cells)-1].edge(true)
	}
	return editorStop{}
}

func (l *editorLine) move(x float64, right bool) (editorStop, bool) {
	if right {
		for _, c := range l.cells {
			if c.x+c.w > x {
				return c.edge(true), true
			}
		}
	} else {
		for i := len(l.cells) - 1; i >= 0; i-- {
			if c := l.cells[i]; c.x < x {
				return c.edge(false), true
			}
		}
	}
	return editorStop{}, false
}

// A contiguous logical selection may cover multiple disjoint visual spans.
func (l *editorLine) spans(a, z int, draw func(x, w float64)) {
	if a > z {
		a, z = z, a
	}
	if a == z || z <= 0 || a >= l.n {
		return
	}
	x, w := 0., 0.
	for _, c := range l.cells {
		if c.start < z && c.end > a {
			if w == 0 {
				x = c.x
			}
			w += c.w
		} else if w > 0 {
			draw(x, w)
			w = 0
		}
	}
	if w > 0 {
		draw(x, w)
	}
}
func (l *editorLine) extreme(right bool) editorStop {
	if right {
		return l.hit(math.Inf(1))
	}
	return l.hit(math.Inf(-1))
}

// wrap makes break decisions in logical order. Re-shape each
// fragment before painting so joining and ligatures stop at the break.
func (l *editorLine) wrap(text string, width float64, visit func(byteStart, byteEnd, start int, levels string)) {
	if l.width <= width || len(l.cells) < 2 {
		visit(0, len(text), 0, "")
		return
	}
	advances := make([]float64, l.n)
	var levels []byte
	if l.rtl || editorBidi(text) {
		levels = make([]byte, l.n)
	}
	for _, cell := range l.cells {
		advances[cell.start] = cell.w
		if levels != nil {
			for j := cell.start; j < cell.end; j++ {
				levels[j] = byte(cell.level)
			}
		}
	}
	col, start, at, byteStart := 0., 0, 0, 0
	emit := func(end int) {
		var key string
		if levels != nil {
			key = wrappedLevels(text[byteStart:end], levels[start:at], l.rtl)
		}
		visit(byteStart, end, start, key)
	}
	for i := range text {
		step := advances[at]
		if at > start && step > 0 && col+step > width {
			emit(i)
			start, byteStart, col = at, i, 0
		}
		col += step
		at++
	}
	emit(len(text))
}

// UAX #9 L1. A soft boundary resets trailing whitespace and isolate
// formatting to the paragraph base. Interior neutrals, numbers and explicit
// overrides must keep the levels resolved before line breaking.
func wrappedLevels(text string, levels []byte, rtl bool) string {
	var base byte
	if rtl {
		base = 1
	}
trailing:
	for i := len(levels) - 1; i >= 0; i-- {
		r, n := utf8.DecodeLastRuneInString(text)
		text = text[:len(text)-n]
		prop, _ := bidi.LookupRune(r)
		switch prop.Class() {
		case bidi.WS, bidi.LRI, bidi.RLI, bidi.FSI, bidi.PDI, bidi.BN,
			bidi.LRE, bidi.RLE, bidi.LRO, bidi.RLO, bidi.PDF:
			levels[i] = base
		default:
			break trailing
		}
	}
	var key strings.Builder
	key.Grow(1 + len(levels))
	key.WriteByte(base)
	key.Write(levels)
	return key.String()
}
