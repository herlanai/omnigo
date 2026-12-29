package baseui

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-text/typesetting/segmenter"
)

// CodeFindOptions controls both the find bar and programmatic search. The
// default is a case-sensitive literal search. Within limits whole matches to
// a half-open range of rune offsets, while assertions see the entire document.
type CodeFindOptions struct {
	IgnoreCase, WholeWord, Regexp bool
	Within                        *CodeSelection
}

type codeFindKey struct {
	query                     string
	ignoreCase, word, pattern bool
	start, end                int
}

// Keep byte positions until a match is selected, displayed or replaced.
// A literal has fixed width, so a single offset is sufficient. Regexps
// already have positions in their capture table. Mounted views may keep a
// previous index alive and must never observe it being rewritten.
type codeFindIndex struct {
	doc       TextSnapshot
	key       codeFindKey
	starts    []int
	ends      []int
	folded    string
	re        *regexp.Regexp
	groups    [][]int
	err       error
	published bool
}

func (f *codeFindIndex) count() int {
	if f.groups != nil {
		return len(f.groups)
	}
	return len(f.starts)
}

func (f *codeFindIndex) bytes(i int) (int, int) {
	if f.groups != nil {
		return f.groups[i][0], f.groups[i][1]
	}
	start := f.starts[i]
	if len(f.ends) > 0 {
		return start, f.ends[i]
	}
	return start, start + len(f.key.query)
}

func (f *codeFindIndex) selection(i int) CodeSelection {
	a, z := f.bytes(i)
	return CodeSelection{f.doc.RuneOffset(a), f.doc.RuneOffset(z)}
}

func (s *CodeEditorState) search(query string) *codeFindIndex {
	b := s.Text
	if b == nil {
		return &codeFindIndex{err: ErrInvalidEdit}
	}
	doc := b.Snapshot()
	o := s.FindOptions
	k := codeFindKey{query: query, ignoreCase: o.IgnoreCase, word: o.WholeWord, pattern: o.Regexp, end: doc.Summary().Runes}
	if o.Within != nil {
		k.start, k.end = o.Within.bounds()
	}
	prev := s.findIndex
	if prev != nil && prev.key == k && prev.doc.Same(doc) {
		return prev
	}
	// Programmatic searches own their private scratch storage. Once the
	// current index is published to a view, the next query gets new storage.
	f := prev
	estimate := 0
	var folded string
	if prev != nil && prev.doc.Same(doc) {
		estimate = prev.count()
		folded = prev.folded
	}
	if f == nil || f.published || !f.doc.Same(doc) {
		f = &codeFindIndex{}
	}
	starts, ends := f.starts[:0], f.ends[:0]
	if cap(starts) > max(8192, 4*estimate) {
		starts = nil
	}
	if cap(ends) > max(8192, 4*estimate) {
		ends = nil
	}
	*f = codeFindIndex{doc: doc, key: k, starts: starts, ends: ends, folded: folded}
	s.findIndex = f
	if k.start < 0 || k.end > doc.Summary().Runes || !utf8.ValidString(query) {
		f.err = ErrInvalidEdit
		return f
	}
	if query == "" {
		return f
	}
	source := b.String()
	first, last := doc.FromRune(k.start), doc.FromRune(k.end)
	ascii := doc.Summary().Runes == len(source)
	if k.pattern || k.ignoreCase && (!ascii || utf8.RuneCountInString(query) != len(query)) {
		pattern := query
		if !k.pattern {
			pattern = regexp.QuoteMeta(query)
		}
		if k.ignoreCase {
			pattern = "(?i)" + pattern
		}
		f.re, f.err = regexp.Compile(pattern)
		if f.err != nil {
			return f
		}
		if ascii && f.re.NumSubexp() == 0 {
			if plan, ok := fixedSearchPlan(pattern); ok {
				f.scanASCII(plan, source, first, last, estimate)
				return f
			}
		}
		raw := f.re.FindAllStringSubmatchIndex(source, -1)
		f.groups = raw[:0]
		for _, g := range raw {
			a, z := g[0], g[1]
			if a < first || z > last || k.word && !wordEdges(source, a, z) {
				continue
			}
			if matchBoundary(b, source, a) && matchBoundary(b, source, z) {
				f.groups = append(f.groups, g)
			}
		}
		clear(raw[len(f.groups):])
		return f
	}
	if k.ignoreCase {
		if f.folded == "" {
			f.folded = strings.ToLower(source)
		}
		source = f.folded
		query = strings.ToLower(query)
	}
	if cap(f.starts) == 0 && estimate > 0 {
		f.starts = make([]int, 0, min(estimate, (last-first)/len(query), 1<<17))
	}
	// All printable ASCII neighbours have the same grapheme break
	// properties. Verify the two literal edges once, then only segment
	// ambiguous boundaries in their full line context.
	simple := query[0] != '\n' && query[len(query)-1] != '\r'
	if !ascii && simple && (query[0] >= utf8.RuneSelf || query[len(query)-1] >= utf8.RuneSelf) {
		head, _ := utf8.DecodeRuneInString(query)
		tail, _ := utf8.DecodeLastRuneInString(query)
		// A newline isolates the two probes. The left edge has no
		// non-ASCII context and the right edge precedes a plain letter.
		var seg segmenter.Segmenter
		seg.Init([]rune{'x', head, '\n', tail, 'x'})
		it := seg.GraphemeIterator()
		left, right := false, false
		for it.Next() {
			switch it.Grapheme().Offset {
			case 1:
				left = true
			case 4:
				right = true
			}
		}
		simple = left && right
	}
	for at := first; at < last; {
		i := strings.Index(source[at:last], query)
		if i < 0 {
			break
		}
		a := at + i
		at = a + len(query)
		if k.word && !wordEdges(source, a, at) {
			continue
		}
		if !simple || !ascii && ((a > 0 && source[a-1] >= utf8.RuneSelf) || (at < len(source) && source[at] >= utf8.RuneSelf)) {
			if !matchBoundary(b, source, a) || !matchBoundary(b, source, at) {
				continue
			}
		}
		f.starts = append(f.starts, a)
	}
	return f
}

func wordEdges(text string, start, end int) bool {
	left, _ := utf8.DecodeLastRuneInString(text[:start])
	right, _ := utf8.DecodeRuneInString(text[end:])
	return !wordPart(left) && !wordPart(right)
}

func wordPart(r rune) bool {
	if r < utf8.RuneSelf {
		return r == '_' || r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z'
	}
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r)
}

func matchBoundary(b *TextBuffer, source string, at int) bool {
	if at == 0 || at == len(source) {
		return true
	}
	if source[at-1] < utf8.RuneSelf && source[at] < utf8.RuneSelf {
		return source[at-1] != '\r' || source[at] != '\n'
	}
	pos := b.document.RuneOffset(at)
	return b.snapGrapheme(pos) == pos
}

// FindMatchCount returns the number of non-overlapping matches. An invalid
// regular expression or range is reported without changing the selection.
func (s *CodeEditorState) FindMatchCount(query string) (int, error) {
	f := s.search(query)
	return f.count(), f.err
}

func (f *codeFindIndex) lowerBound(pos int) int {
	at := f.doc.FromRune(pos)
	if f.groups == nil {
		i, _ := slices.BinarySearch(f.starts, at)
		return i
	}
	return sort.Search(len(f.groups), func(i int) bool { return f.groups[i][0] >= at })
}

func (f *codeFindIndex) next(b *TextBuffer, backward bool) int {
	a, z := min(b.anchor, b.caret), max(b.anchor, b.caret)
	n := f.count()
	if backward {
		i := f.lowerBound(a)
		return (i + n - 1) % n
	}
	i := f.lowerBound(z)
	if i < n && a == z && f.groups != nil && f.groups[i][0] == f.groups[i][1] && f.doc.RuneOffset(f.groups[i][0]) == a {
		i++
	}
	return i % n
}

func (s *CodeEditorState) selectFound(f *codeFindIndex, i int) bool {
	if i < 0 || i >= f.count() || !s.Text.Snapshot().Same(f.doc) || s.Text.Composition() != "" {
		return false
	}
	match := f.selection(i)
	s.Find.Current = i
	s.Text.Select(match.Anchor, match.Caret)
	s.goalValid = false
	s.revealCaret = true
	start, _ := f.bytes(i)
	s.revealFoldedOffset(start)
	return true
}

// FindNext advances from the current selection and wraps at either end.
func (s *CodeEditorState) FindNext(query string, backward bool) bool {
	f := s.search(query)
	return f.count() > 0 && s.selectFound(f, f.next(s.Text, backward))
}

// ReplaceAll replaces every match as one undoable edit. In regular expression
// mode the replacement supports regexp.ExpandString capture references.
// Callers of this state method own their application's read-only policy.
func (s *CodeEditorState) ReplaceAll(query, replacement string) (int, error) {
	return s.replaceFound(query, replacement, true)
}

// ReplaceNext replaces the selected match, or the next match from the caret.
func (s *CodeEditorState) ReplaceNext(query, replacement string) (bool, error) {
	n, err := s.replaceFound(query, replacement, false)
	return n != 0, err
}

func (s *CodeEditorState) replaceFound(query, replacement string, all bool) (int, error) {
	if s.Text == nil || !utf8.ValidString(replacement) {
		return 0, ErrInvalidEdit
	}
	if s.Text.Composition() != "" {
		return 0, ErrMarkedText
	}
	f := s.search(query)
	if f.err != nil || f.count() == 0 {
		return 0, f.err
	}
	first, last := 0, f.count()
	if !all {
		a, c := s.Text.Selection()
		want := CodeSelection{min(a, c), max(a, c)}
		first = f.lowerBound(want.Anchor)
		if first == last || f.selection(first) != want {
			first = f.next(s.Text, false)
		}
		last = first + 1
	}
	edits := make([]CodeEdit, 0, last-first)
	for i := first; i < last; i++ {
		match := f.selection(i)
		text := replacement
		if f.key.pattern && strings.Contains(replacement, "$") {
			start, end := f.bytes(i)
			groups := []int{start, end}
			if f.groups != nil {
				groups = f.groups[i]
			}
			text = string(f.re.ExpandString(nil, replacement, s.Text.String(), groups))
		}
		edits = append(edits, CodeEdit{Start: match.Anchor, End: match.Caret, Text: text})
	}
	// A failed edit must leave the original caret and all secondary
	// selections intact, including when a replacement exceeds Limit.
	var collapse []codeRange
	if !all {
		collapse = []codeRange{{primary: true}}
	}
	if err := s.Text.applyCodeEdits(edits, collapse); err != nil {
		return 0, err
	}
	if scope := s.FindOptions.Within; scope != nil {
		delta := s.Text.Snapshot().Summary().Runes - f.doc.Summary().Runes
		s.FindOptions.Within = &CodeSelection{f.key.start, f.key.end + delta}
	}
	s.revealCaret = true
	s.goalValid = false
	return len(edits), nil
}
