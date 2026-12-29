package terminal

import (
	"errors"
	"fmt"
	"image/color"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/width"
)

// Cell stores a terminal grapheme at its leading column. Continuation marks
// the trailing half of a wide glyph. Zero-alpha colors use theme defaults.
type Cell struct {
	Rune                     rune
	Combining                string
	Width                    int
	Continuation             bool
	Foreground, Background   color.NRGBA
	Bold, Inverse            bool
	Italic, Underline        bool
	SoftWrapped, WrapPadding bool
	Concealed                bool // SGR 8. Raw text is still accessible to the application.
	link                     *string
}
type Screen struct {
	activeLink    *string
	viewText      string
	sharedCells   bool
	title         string
	osc           []byte
	oscDiscard    bool
	stringMode    byte
	responses     []byte
	cursorShape   CursorShape
	cursorBlink   bool
	alternateWrap bool
	historyView   [][]Cell

	alternateX, alternateY              int
	columns, rows, x, y, savedX, savedY int
	cells, alternate                    []Cell
	history                             [][]Cell
	HistoryLimit                        int
	style                               Cell
	cursor, wrap, alternateActive       bool
	applicationCursor, bracketedPaste   bool
	scrollTop, scrollBottom             int
	mode                                byte
	sequence                            []byte
	pending                             []byte
}

func NewScreen(columns, rows int) (*Screen, error) {
	if columns < 1 || rows < 1 || columns > 1000 || rows > 1000 || columns*rows > 262144 {
		return nil, errors.New("terminal: screen budget exceeded")
	}
	s := &Screen{columns: columns, rows: rows, HistoryLimit: 1000, cursor: true, cursorBlink: true}
	s.clear()
	return s, nil
}
func (s *Screen) clear() {
	s.cells = make([]Cell, s.columns*s.rows)
	for i := range s.cells {
		s.cells[i].Rune = ' '
	}
	s.x = 0
	s.y = 0
	s.wrap = false
	s.scrollTop, s.scrollBottom = 0, s.rows-1
}
func (s *Screen) Size() (int, int)         { return s.columns, s.rows }
func (s *Screen) Cursor() (int, int, bool) { return s.x, s.y, s.cursor }
func (s *Screen) Cells() []Cell            { return append([]Cell(nil), s.cells...) }
func (s *Screen) History() [][]Cell {
	out := make([][]Cell, len(s.history))
	for i, row := range s.history {
		out[i] = make([]Cell, s.columns)
		n := copy(out[i], row)
		for j := n; j < s.columns; j++ {
			out[i][j].Rune = ' '
		}
	}
	return out
}

// Text returns the raw screen, including concealed text.
func (s *Screen) Text() string { return s.text(false) }

// VisibleText masks concealed graphemes with spaces of equal cell width.
func (s *Screen) VisibleText() string { return s.text(true) }

func (s *Screen) text(visible bool) string {
	var b strings.Builder
	b.Grow(len(s.cells) + s.rows - 1)
	for y := 0; y < s.rows; y++ {
		for x := 0; x < s.columns; x++ {
			cell := s.cells[y*s.columns+x]
			if visible && cell.Concealed {
				b.WriteByte(' ')
			} else if !cell.Continuation {
				cell.writeTo(&b)
			}
		}
		if y+1 < s.rows {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func (c Cell) writeTo(b *strings.Builder) {
	if c.Rune == 0 {
		b.WriteByte(' ')
	} else {
		b.WriteRune(c.Rune)
	}
	b.WriteString(c.Combining)
}

func (s *Screen) Resize(columns, rows int) error {
	if columns == s.columns && rows == s.rows {
		return nil
	}
	fresh, e := NewScreen(columns, rows)
	if e != nil {
		return e
	}
	resize := func(old []Cell) []Cell {
		next := append([]Cell(nil), fresh.cells...)
		for y := 0; y < min(rows, s.rows); y++ {
			copy(next[y*columns:y*columns+min(columns, s.columns)], old[y*s.columns:y*s.columns+min(columns, s.columns)])
		}
		return next
	}
	if s.alternateActive {
		s.cells = resize(s.cells)
		normalizeCells(s.cells, columns)
		s.alternate, s.alternateX, s.alternateY, s.alternateWrap = s.reflowMain(s.alternate, s.alternateX, s.alternateY, s.alternateWrap, columns, rows)
		s.x, s.y = min(s.x, columns-1), min(s.y, rows-1)
		s.wrap = false
	} else {
		s.cells, s.x, s.y, s.wrap = s.reflowMain(s.cells, s.x, s.y, s.wrap, columns, rows)
	}
	s.columns, s.rows = columns, rows
	s.sharedCells, s.viewText = false, ""
	s.scrollTop, s.scrollBottom = 0, rows-1
	return nil
}

func (s *Screen) blank() Cell { v := s.style; v.Rune = ' '; return v }
func (s *Screen) newline() {
	s.wrap = false
	if s.y == s.scrollBottom {
		s.scrollRegion(s.scrollTop, s.scrollBottom, 1, true)
		return
	}
	s.y = min(s.rows-1, s.y+1)
}

// scrollRegion shifts complete rows without disturbing rows outside the margins.
func (s *Screen) scrollRegion(top, bottom, n int, up bool) {
	n = min(n, bottom-top+1)
	if n < 1 {
		return
	}
	if up && top == 0 && bottom == s.rows-1 && !s.alternateActive && s.HistoryLimit > 0 {
		limit := min(s.HistoryLimit, 10000, max(1, 262144/s.columns))
		s.historyView = nil
		for y := 0; y < n; y++ {
			// Only untouched, unstyled trailing cells are implicit. Keep
			// typed spaces, styles and soft-wrap boundaries verbatim.
			row := s.cells[y*s.columns : (y+1)*s.columns]
			for len(row) > 0 && row[len(row)-1] == (Cell{Rune: ' '}) {
				row = row[:len(row)-1]
			}
			s.history = append(s.history, append([]Cell(nil), row...))
		}
		if len(s.history) > limit {
			// Slide over expired rows without moving the whole scrollback
			// on each newline. Old Views own independent row references.
			drop := len(s.history) - limit
			clear(s.history[:drop])
			s.history = s.history[drop:]
		}
	}
	start, end := top*s.columns, (bottom+1)*s.columns
	if up {
		copy(s.cells[start:end], s.cells[start+n*s.columns:end])
		start = end - n*s.columns
	} else {
		copy(s.cells[start+n*s.columns:end], s.cells[start:end-n*s.columns])
		end = start + n*s.columns
	}
	for i := start; i < end; i++ {
		s.cells[i] = s.blank()
	}
}

func (c Cell) Text() string {
	if c.Continuation {
		return ""
	}
	r := c.Rune
	if r == 0 {
		r = ' '
	}
	return string(r) + c.Combining
}
func runeColumns(r rune) int {
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || r == 0x200d || r >= 0x1f3fb && r <= 0x1f3ff {
		return 0
	}
	k := width.LookupRune(r).Kind()
	if k == width.EastAsianWide || k == width.EastAsianFullwidth || r >= 0x1f1e6 && r <= 0x1f1ff || r >= 0x1f300 && r <= 0x1faff {
		return 2
	}
	return 1
}
func normalizeCells(cells []Cell, columns int) {
	for i := range cells {
		c := cells[i]
		if c.Continuation && (i%columns == 0 || cells[i-1].Width != 2) {
			cells[i] = Cell{Rune: ' '}
		}
		if c.Width == 2 && (i%columns == columns-1 || !cells[i+1].Continuation) {
			cells[i] = Cell{Rune: ' '}
		}
	}
}
func (s *Screen) erase(i int) {
	if i < 0 || i >= len(s.cells) {
		return
	}
	c := s.cells[i]
	if c.Continuation && i%s.columns > 0 {
		s.cells[i-1] = s.blank()
	}
	if c.Width == 2 && i%s.columns+1 < s.columns {
		s.cells[i+1] = s.blank()
	}
	s.cells[i] = s.blank()
}
func (s *Screen) put(r rune) {
	size := runeColumns(r)
	// A cluster may arrive across multiple PTY reads. Combining marks, emoji
	// modifiers and ZWJ continuations belong to the preceding leading cell.
	previous := s.y*s.columns + s.x - 1
	if s.wrap {
		previous++
	}
	if previous >= s.y*s.columns && s.cells[previous].Continuation {
		previous--
	}
	if previous >= s.y*s.columns {
		c := &s.cells[previous]
		regional := r >= 0x1f1e6 && r <= 0x1f1ff && c.Rune >= 0x1f1e6 && c.Rune <= 0x1f1ff && c.Combining == ""
		join := strings.HasSuffix(c.Combining, "\u200d")
		if size == 0 || join || regional {
			if len(c.Combining) < 1024 {
				c.Combining += string(r)
				if c.Width == 1 && (r == 0xfe0f || r == 0x20e3 || join && size == 2) {
					s.widenCluster(previous)
				}
			}
			return
		}
	}
	if size == 0 {
		r = '\ufffd'
		size = 1
	}
	if size > s.columns {
		r = '\ufffd'
		size = 1
	}
	if s.wrap || s.x+size > s.columns {
		s.cells[(s.y+1)*s.columns-1].SoftWrapped = true
		if !s.wrap && s.x+size > s.columns {
			s.cells[(s.y+1)*s.columns-1].WrapPadding = true
		}
		s.x = 0
		s.newline()
	}
	i := s.y*s.columns + s.x
	s.erase(i)
	if size == 2 {
		s.erase(i + 1)
	}
	v := s.style
	v.link = s.activeLink
	v.Rune = r
	v.Width = size
	s.cells[i] = v
	if size == 2 {
		tail := s.style
		tail.link = s.activeLink
		tail.Continuation = true
		s.cells[i+1] = tail
	}
	if s.x+size >= s.columns {
		s.x = s.columns - 1
		s.wrap = true
	} else {
		s.x += size
	}
}

// Feed accepts arbitrary byte chunks, including split UTF-8 and escape sequences.
// Call only on the screen's UI goroutine, dispatching PTY reads from workers.
func (s *Screen) Feed(data []byte) error {
	if len(data) > 4<<20 {
		return errors.New("terminal: input chunk too large")
	}
	if s.sharedCells && len(data) != 0 {
		s.cells = s.Cells()
		s.sharedCells, s.viewText = false, ""
	}
	if len(s.pending) > 0 {
		data = append(append([]byte(nil), s.pending...), data...)
		s.pending = nil
	}
	for i := 0; i < len(data); {
		b := data[i]
		if s.mode == 'o' || s.mode == 'd' {
			i++
			switch {
			case b == 7 && s.mode == 'o':
				s.finishString()
			case b == 27:
				s.stringMode, s.mode = s.mode, 't'
			case s.mode == 'o' && !s.oscDiscard:
				if len(s.osc) < 1024 {
					s.osc = append(s.osc, b)
				} else {
					s.oscDiscard = true
				}
			}
			continue
		}
		if s.mode == 't' {
			i++
			s.mode = s.stringMode
			if b == '\\' {
				s.finishString()
			} else {
				s.oscDiscard = true
			}
			continue
		}
		if s.mode == 'e' {
			i++
			s.mode = 0
			switch b {
			case '[':
				s.mode = 'c'
				s.sequence = s.sequence[:0]
			case ']':
				s.mode = 'o'
				s.osc, s.oscDiscard = s.osc[:0], false
			case 'P', '^', '_':
				s.mode = 'd'
			case 'Z':
				s.reply("\x1b[?1;0c")
			case '7':
				s.savedX, s.savedY = s.x, s.y
			case '8':
				s.x, s.y = min(s.columns-1, s.savedX), min(s.rows-1, s.savedY)
				s.wrap = false
			case 'c':
				s.style = Cell{}
				s.activeLink = nil
				s.alternate = nil
				s.alternateActive = false
				s.clear()
				s.history = nil
				s.historyView = nil
				s.cursor = true
				s.cursorShape, s.cursorBlink = CursorBlock, true
				s.applicationCursor, s.bracketedPaste = false, false
			case 'M':
				if s.y == s.scrollTop {
					s.scrollRegion(s.scrollTop, s.scrollBottom, 1, false)
				} else {
					s.y = max(0, s.y-1)
				}
				s.wrap = false
			case 'D':
				s.newline()
			case 'E':
				s.x = 0
				s.newline()
			}
			continue
		}
		if s.mode == 'c' {
			i++
			if b >= 0x40 && b <= 0x7e {
				s.control(b)
				s.mode = 0
				s.sequence = s.sequence[:0]
			} else if len(s.sequence) < 256 {
				s.sequence = append(s.sequence, b)
			} else {
				s.mode = 'x'
			}
			continue
		}
		if s.mode == 'x' {
			i++
			if b >= 0x40 && b <= 0x7e {
				s.mode = 0
			}
			continue
		}
		if b < 32 || b == 127 {
			i++
			switch b {
			case 27:
				s.mode = 'e'
			case '\r':
				s.x = 0
				s.wrap = false
			case '\n', '\v', '\f':
				s.newline()
			case '\b':
				s.x = max(0, s.x-1)
				s.wrap = false
			case '\t':
				s.x = min(s.columns-1, (s.x/8+1)*8)
				s.wrap = false
			}
			continue
		}
		if !utf8.FullRune(data[i:]) {
			s.pending = append([]byte(nil), data[i:]...)
			break
		}
		r, n := utf8.DecodeRune(data[i:])
		s.put(r)
		i += n
	}
	return nil
}
func (s *Screen) control(final byte) {
	// Parse ';'-separated parameters in place. Segments that are empty,
	// non-numeric, negative, or overflow int become 0, matching the previous
	// strings.Split + strconv.Atoi behavior without per-sequence allocations.
	seq := s.sequence
	if final == 'q' && len(seq) > 0 && seq[len(seq)-1] == ' ' {
		n := 0
		for _, b := range seq[:len(seq)-1] {
			if b < '0' || b > '9' {
				return
			}
			n = n*10 + int(b-'0')
		}
		if n >= 0 && n <= 6 {
			s.cursorShape = CursorBlock
			if n >= 3 && n <= 4 {
				s.cursorShape = CursorUnderline
			}
			if n >= 5 {
				s.cursorShape = CursorBar
			}
			s.cursorBlink = n == 0 || n%2 == 1
		}
		return
	}
	if final == 'c' {
		if len(seq) > 0 && seq[0] == '>' {
			s.reply("\x1b[>0;1;0c")
		} else {
			s.reply("\x1b[?1;0c")
		}
		return
	}
	private := len(seq) > 0 && seq[0] == '?'
	if private {
		seq = seq[1:]
	}
	params := make([]int, 0, 4)
	for start := 0; ; {
		i := start
		for i < len(seq) && seq[i] != ';' {
			i++
		}
		valid := i > start
		v := 0
		for j := start; valid && j < i; j++ {
			c := seq[j]
			if c < '0' || c > '9' {
				valid = false
				break
			}
			d := int(c - '0')
			if v > (math.MaxInt-d)/10 {
				valid = false // range overflow, like Atoi's error
				break
			}
			v = v*10 + d
		}
		if valid {
			v = min(v, 1000000)
		} else {
			v = 0
		}
		params = append(params, v)
		if i >= len(seq) {
			break
		}
		start = i + 1
	}
	param := func(i, def int) int {
		if i >= len(params) || params[i] == 0 {
			return def
		}
		return params[i]
	}
	n := param(0, 1)
	switch final {
	case 'n':
		if n == 5 && !private {
			s.reply("\x1b[0n")
		}
		if n == 6 {
			prefix := "\x1b["
			if private {
				prefix += "?"
			}
			s.reply(fmt.Sprintf("%s%d;%dR", prefix, s.y+1, s.x+1))
		}

	case 'r':
		if !private {
			top, bottom := param(0, 1)-1, param(1, s.rows)-1
			if top >= 0 && top < bottom && bottom < s.rows {
				s.scrollTop, s.scrollBottom = top, bottom
				s.x, s.y = 0, 0
				s.wrap = false
			}
		}
	case 'L', 'M':
		if s.y >= s.scrollTop && s.y <= s.scrollBottom {
			s.scrollRegion(s.y, s.scrollBottom, n, final == 'M')
			s.wrap = false
		}
	case 'S', 'T':
		s.scrollRegion(s.scrollTop, s.scrollBottom, n, final == 'S')
		s.wrap = false
	case '@', 'P', 'X':
		n = min(n, s.columns-s.x)
		start, end := s.y*s.columns+s.x, (s.y+1)*s.columns
		switch final {
		case '@':
			copy(s.cells[start+n:end], s.cells[start:end-n])
			end = start + n
		case 'P':
			copy(s.cells[start:end-n], s.cells[start+n:end])
			start = end - n
		case 'X':
			end = start + n
		}
		for i := start; i < end; i++ {
			s.cells[i] = s.blank()
		}
		normalizeCells(s.cells, s.columns)
		s.wrap = false
	case 'd':
		s.y = min(s.rows-1, n-1)
		s.wrap = false

	case 'A':
		s.y = max(0, s.y-n)
		s.wrap = false
	case 'B':
		s.y = min(s.rows-1, s.y+n)
		s.wrap = false
	case 'C':
		s.x = min(s.columns-1, s.x+n)
		s.wrap = false
	case 'D':
		s.x = max(0, s.x-n)
		s.wrap = false
	case 'E':
		s.y = min(s.rows-1, s.y+n)
		s.x = 0
		s.wrap = false
	case 'F':
		s.y = max(0, s.y-n)
		s.x = 0
		s.wrap = false
	case 'G':
		s.x = min(s.columns-1, n-1)
		s.wrap = false
	case 'H', 'f':
		s.y = min(s.rows-1, param(0, 1)-1)
		s.x = min(s.columns-1, param(1, 1)-1)
		s.wrap = false
	case 's':
		s.savedX, s.savedY = s.x, s.y
	case 'u':
		s.x = min(s.columns-1, s.savedX)
		s.y = min(s.rows-1, s.savedY)
		s.wrap = false
	case 'J':
		start, end := s.y*s.columns+s.x, len(s.cells)
		if params[0] == 1 {
			start, end = 0, start+1
		}
		if params[0] == 2 || params[0] == 3 {
			start = 0
		}
		if params[0] == 3 {
			s.history = nil
			s.historyView = nil
		}
		for i := start; i < end; i++ {
			s.erase(i)
		}
	case 'K':
		start, end := s.y*s.columns+s.x, (s.y+1)*s.columns
		if params[0] == 1 {
			start, end = s.y*s.columns, start+1
		}
		if params[0] == 2 {
			start = s.y * s.columns
		}
		for i := start; i < end; i++ {
			s.erase(i)
		}
	case 'm':
		s.sgr(params)
	case 'h', 'l':
		if private {
			for _, p := range params {
				if p == 1 {
					s.applicationCursor = final == 'h'
				}
				if p == 2004 {
					s.bracketedPaste = final == 'h'
				}
				if p == 25 {
					s.cursor = final == 'h'
				}
				if p == 1049 {
					if final == 'h' && !s.alternateActive {
						s.alternate = append([]Cell(nil), s.cells...)
						s.alternateX, s.alternateY = s.x, s.y
						s.alternateWrap = s.wrap
						s.clear()
						s.alternateActive = true
					} else if final == 'l' && s.alternateActive {
						s.cells = s.alternate
						s.alternate = nil
						s.alternateActive = false
						s.x = min(s.columns-1, s.alternateX)
						s.y = min(s.rows-1, s.alternateY)
						s.wrap = s.alternateWrap
					}
				}
			}
		}
	}
}

var ansiColors = []color.NRGBA{{0, 0, 0, 255}, {205, 49, 49, 255}, {13, 188, 121, 255}, {229, 229, 16, 255}, {36, 114, 200, 255}, {188, 63, 188, 255}, {17, 168, 205, 255}, {229, 229, 229, 255}, {102, 102, 102, 255}, {241, 76, 76, 255}, {35, 209, 139, 255}, {245, 245, 67, 255}, {59, 142, 234, 255}, {214, 112, 214, 255}, {41, 184, 219, 255}, {255, 255, 255, 255}}

func indexedColor(n int) color.NRGBA {
	n = max(0, min(255, n))
	if n < 16 {
		return ansiColors[n]
	}
	if n >= 232 {
		v := uint8(8 + 10*(n-232))
		return color.NRGBA{v, v, v, 255}
	}
	n -= 16
	levels := []uint8{0, 95, 135, 175, 215, 255}
	return color.NRGBA{levels[n/36], levels[(n/6)%6], levels[n%6], 255}
}
func (s *Screen) sgr(values []int) {
	for i := 0; i < len(values); i++ {
		n := values[i]
		switch {
		case n == 0:
			s.style = Cell{}
		case n == 1:
			s.style.Bold = true
		case n == 3:
			s.style.Italic = true
		case n == 23:
			s.style.Italic = false
		case n == 4:
			s.style.Underline = true
		case n == 24:
			s.style.Underline = false
		case n == 22:
			s.style.Bold = false
		case n == 7:
			s.style.Inverse = true
		case n == 27:
			s.style.Inverse = false
		case n == 8:
			s.style.Concealed = true
		case n == 28:
			s.style.Concealed = false
		case n == 39:
			s.style.Foreground = color.NRGBA{}
		case n == 49:
			s.style.Background = color.NRGBA{}
		case n >= 30 && n <= 37:
			s.style.Foreground = indexedColor(n - 30)
		case n >= 40 && n <= 47:
			s.style.Background = indexedColor(n - 40)
		case n >= 90 && n <= 97:
			s.style.Foreground = indexedColor(n - 90 + 8)
		case n >= 100 && n <= 107:
			s.style.Background = indexedColor(n - 100 + 8)
		case n == 38 || n == 48:
			var c color.NRGBA
			if i+2 < len(values) && values[i+1] == 5 {
				c = indexedColor(values[i+2])
				i += 2
			} else if i+4 < len(values) && values[i+1] == 2 {
				c = color.NRGBA{uint8(min(255, values[i+2])), uint8(min(255, values[i+3])), uint8(min(255, values[i+4])), 255}
				i += 4
			} else {
				continue
			}
			if n == 38 {
				s.style.Foreground = c
			} else {
				s.style.Background = c
			}
		}
	}
}

// DrainResponses returns and clears bounded terminal status replies for the PTY.
func (s *Screen) DrainResponses() []byte { out := s.responses; s.responses = nil; return out }
func (s *Screen) reply(value string) {
	if len(s.responses)+len(value) <= 16384 {
		s.responses = append(s.responses, value...)
	}
}

// PasteBytes encodes clipboard input according to the program's negotiated mode.
func (s *Screen) PasteBytes(value string) []byte {
	if s.bracketedPaste {
		return []byte("\x1b[200~" + value + "\x1b[201~")
	}
	return []byte(value)
}
func (s *Screen) ClearHistory() { s.history = nil; s.historyView = nil }

// CursorShape describes the program-selected DECSCUSR cursor shape.
type CursorShape uint8

const (
	CursorBlock CursorShape = iota
	CursorUnderline
	CursorBar
)

func (s *Screen) CursorStyle() (CursorShape, bool) { return s.cursorShape, s.cursorBlink }

// Emoji presentation/keycap suffixes can turn a one-column base into a
// two-column cluster after it has already been emitted in another PTY chunk.
func (s *Screen) widenCluster(index int) {
	if s.columns < 2 {
		return
	}
	cell := s.cells[index]
	column := index % s.columns
	if column == s.columns-1 {
		s.cells[index] = s.blank()
		s.cells[index].WrapPadding = true
		s.cells[index].SoftWrapped = true
		s.x = 0
		s.newline()
		index = s.y * s.columns
		column = 0
	}
	s.erase(index + 1)
	cell.Width = 2
	s.cells[index] = cell
	tail := cell
	tail.Rune = 0
	tail.Combining = ""
	tail.Width = 0
	tail.Continuation = true
	s.cells[index+1] = tail
	if column+2 >= s.columns {
		s.x = s.columns - 1
		s.wrap = true
	} else {
		s.x = column + 2
		s.wrap = false
	}
}
