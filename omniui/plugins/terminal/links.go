package terminal

import (
	"math"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// LinkSpan describes [Start, End) in terminal columns on a zero-based row,
// including scrollback when ViewOptions.ScrollState is set.
type LinkSpan struct {
	Row, Start, End int
}

// Link is an application action. Target may come from untrusted PTY output.
// The terminal never opens a URL, starts a process or writes to the PTY for it.
type Link struct {
	Target string
	Spans  []LinkSpan
}

// LinkQuery provides a read-only view of a pointer hit, normalized to the
// leading cell of a wide grapheme. Do not retain it beyond the callback.
type LinkQuery struct {
	Column, Row   int
	Columns, Rows int
	grid          grid
}

// Cell returns a displayed cell, excluding concealed text and wrap padding.
func (q LinkQuery) Cell(column, row int) (Cell, bool) {
	if column < 0 || column >= q.grid.columns || row < 0 || row >= q.grid.rows {
		return Cell{}, false
	}
	cell := q.grid.at(row, column)
	if cell.Concealed || cell.WrapPadding {
		return Cell{}, false
	}
	return cell, true
}

// LinkState is owned by one viewport on the UI goroutine. Retain it across
// remounts. OnOpen enables hover and Command/Ctrl-click. Resolve may return
// ordered, nonoverlapping spans for application-specific targets (e.g. paths).
// Returning false falls back to OSC 8 and literal HTTP(S) and mailto links
// unless CustomOnly is set. Always validate Target before acting on it.
type LinkState struct {
	OnOpen       func(Link)
	Resolve      func(LinkQuery) (Link, bool)
	CustomOnly   bool
	pressed      Link
	downX, downY float64
}

const maxLinkBytes = 4096

func validTarget(s string) bool {
	return s != "" && len(s) <= maxLinkBytes && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
}

func webTarget(s string) bool {
	if !validTarget(s) || strings.ContainsRune(s, '\\') || strings.IndexFunc(s, unicode.IsSpace) >= 0 {
		return false
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "http", "https":
		return u.Hostname() != "" && u.User == nil
	case "mailto":
		return u.Opaque != ""
	}
	return false
}

func (l *LinkState) at(g grid, bounds ui.Rect, advance, height, x, y float64) Link {
	if !bounds.Contains(x, y) {
		return Link{}
	}
	col, row := int((x-bounds.X)/advance), int((y-bounds.Y)/height)
	q := LinkQuery{Column: col, Row: row, Columns: g.columns, Rows: g.rows, grid: g}
	cell, ok := q.Cell(col, row)
	if !ok {
		return Link{}
	}
	if cell.Continuation {
		q.Column--
		cell, ok = q.Cell(q.Column, row)
		if !ok || cell.Width != 2 {
			return Link{}
		}
	}
	if l.Resolve != nil {
		if link, ok := l.Resolve(q); ok {
			if !q.valid(link) {
				return Link{}
			}
			link.Spans = slices.Clone(link.Spans)
			return link
		}
	}
	if l.CustomOnly {
		return Link{}
	}
	return q.detect(cell.link)
}

func (q LinkQuery) valid(link Link) bool {
	if !validTarget(link.Target) || len(link.Spans) == 0 || len(link.Spans) > maxLinkBytes {
		return false
	}
	hit := false
	count := 0
	last := 0
	for _, s := range link.Spans {
		if s.Row < 0 || s.Row >= q.Rows || s.Start < 0 || s.End > q.Columns || s.Start >= s.End || s.Row*q.Columns+s.Start < last {
			return false
		}
		last = s.Row*q.Columns + s.End
		count += s.End - s.Start
		if count > maxLinkBytes || q.grid.at(s.Row, s.Start).Continuation || (s.End < q.Columns && q.grid.at(s.Row, s.End).Continuation) {
			return false
		}
		for x := s.Start; x < s.End; x++ {
			if _, ok := q.Cell(x, s.Row); !ok {
				return false
			}
		}
		hit = hit || s.Row == q.Row && q.Column >= s.Start && q.Column < s.End
	}
	return hit
}

func linkDelimiter(r rune) bool {
	return r == 0 || unicode.IsSpace(r) || strings.ContainsRune("<>\"'\u0060|，。！？、；“”‘’", r)
}

// detect walks only the hovered token, following soft wraps. Matching OSC 8
// cells share an immutable target pointer even across style changes.
func (q LinkQuery) detect(explicit *string) Link {
	g := q.grid
	hit := q.Row*g.columns + q.Column
	inToken := func(i int) bool {
		c := g.at(i/g.columns, i%g.columns)
		if c.WrapPadding {
			return c.SoftWrapped
		}
		return !c.Concealed && c.link == explicit && (explicit != nil || c.Continuation || !linkDelimiter(c.Rune))
	}
	if !inToken(hit) {
		return Link{}
	}
	joins := func(at int) bool {
		return at%g.columns != 0 || g.at(at/g.columns-1, g.columns-1).SoftWrapped
	}
	lo, hi := hit, hit+1
	for lo > 0 && joins(lo) && inToken(lo-1) {
		lo--
		if hi-lo > maxLinkBytes {
			return Link{}
		}
	}
	for hi < g.rows*g.columns && joins(hi) && inToken(hi) {
		hi++
		if hi-lo > maxLinkBytes {
			return Link{}
		}
	}
	var link Link
	if explicit != nil {
		link.Target = *explicit
	} else {
		var text strings.Builder
		for i := lo; i < hi; i++ {
			c := g.at(i/g.columns, i%g.columns)
			if c.WrapPadding || c.Continuation {
				continue
			}
			c.writeTo(&text)
			if text.Len() > maxLinkBytes {
				return Link{}
			}
		}
		raw := text.String()
		token := strings.TrimLeft(raw, "([{")
		lo += len(raw) - len(token)
		// Preserve balanced parentheses in paths such as /wiki/Foo_(bar).
		paren := strings.Count(token, "(") - strings.Count(token, ")")
		bracket := strings.Count(token, "[") - strings.Count(token, "]")
		for len(token) > 0 {
			ch := token[len(token)-1]
			if ch == ')' && paren < 0 {
				paren++
			} else if ch == ']' && bracket < 0 {
				bracket++
			} else if !strings.ContainsRune(".,!?:;}", rune(ch)) {
				break
			}
			token = token[:len(token)-1]
			hi--
		}
		if hit < lo || hit >= hi || !webTarget(token) {
			return Link{}
		}
		link.Target = token
	}
	for i := lo; i < hi; {
		row := i / g.columns
		next := min((row+1)*g.columns, hi)
		end := next - row*g.columns
		if g.at(row, end-1).WrapPadding {
			end--
		}
		if start := i % g.columns; start < end {
			link.Spans = append(link.Spans, LinkSpan{Row: row, Start: start, End: end})
		}
		i = next
	}
	return link
}

func (l *LinkState) pointer(g grid, ev ui.PointerEvent, bounds ui.Rect, advance, height float64) bool {
	modified := (ev.Command || ev.Super || ev.Ctrl) && !ev.Shift && !ev.Alt
	if ev.Kind == "down" {
		l.pressed = Link{}
		if l.OnOpen == nil || !modified || ev.Button != 0 {
			return false
		}
		l.pressed = l.at(g, bounds, advance, height, ev.X, ev.Y)
		l.downX, l.downY = ev.X, ev.Y
		return l.pressed.Target != ""
	}
	if l.pressed.Target == "" {
		return false
	}
	if l.OnOpen == nil || !modified || ev.Kind == "cancel" || ev.Kind == "leave" || math.Hypot(ev.X-l.downX, ev.Y-l.downY) > 4 {
		l.pressed = Link{}
		return true
	}
	if ev.Kind == "up" {
		prev := l.pressed
		l.pressed = Link{}
		link := l.at(g, bounds, advance, height, ev.X, ev.Y)
		if prev.Target == link.Target && slices.Equal(prev.Spans, link.Spans) {
			l.OnOpen(link)
		}
	}
	return true
}
