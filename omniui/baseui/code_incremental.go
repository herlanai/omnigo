package baseui

import (
	"go/scanner"
	"go/token"
	"slices"
	"strings"
)

type lexicalState uint8

const (
	lexNormal lexicalState = iota
	lexComment
	lexRaw
)

// A line checkpoint carries only Go's multiline lexical modes. Invalid quoted
// strings stop at the line boundary, exactly as Go's scanner does.
func scanCodeLine(line string, before lexicalState, language string) ([]codeRun, lexicalState) {
	if language != "go" {
		return scanLanguageLine(line, before, language)
	}
	prefix := ""
	if before == lexComment {
		prefix = "/*"
	}
	if before == lexRaw {
		prefix = "`"
	}
	// Reused runs must not pin an entire obsolete document string after an edit.
	source := prefix + strings.Clone(line)
	styles := make([]int, len(source))
	var scan scanner.Scanner
	file := token.NewFileSet().AddFile("line.go", -1, len(source))
	scan.Init(file, []byte(source), func(token.Position, string) {}, scanner.ScanComments)
	after := lexNormal
	for {
		pos, tok, lit := scan.Scan()
		if tok == token.EOF {
			break
		}
		style := goCodeTokenStyle(tok, lit, source[min(len(source), file.Offset(pos)+len(lit)):])
		start := file.Offset(pos)
		length := len(lit)
		if length == 0 {
			length = len(tok.String())
		}
		// Scanner removes CR from comments/raw literals. Find their original extent
		// instead of using the normalized token length for painting.
		if tok == token.COMMENT && strings.HasPrefix(source[start:], "/*") {
			end := strings.Index(source[start+2:], "*/")
			if end < 0 {
				length = len(source) - start
				after = lexComment
			} else {
				length = end + 4
			}
		}
		if tok == token.COMMENT && strings.HasPrefix(source[start:], "//") {
			length = len(source) - start
		}
		if tok == token.STRING && strings.HasPrefix(source[start:], "`") {
			end := strings.IndexByte(source[start+1:], '`')
			if end < 0 {
				length = len(source) - start
				after = lexRaw
			} else {
				length = end + 2
			}
		}
		if style != 0 {
			for j := start; j < min(len(styles), start+length); j++ {
				styles[j] = style
			}
		}
	}
	runs := []codeRun{}
	for at := len(prefix); at < len(source); {
		end := at + 1
		for end < len(source) && styles[end] == styles[at] {
			end++
		}
		runs = append(runs, codeRun{source[at:end], styles[at]})
		at = end
	}
	return runs, after
}

// Preserve old mounted views while editing one line. The top table
// contains one pointer per 512 lines. Each modified page in turn shares
// immutable 64-line leaves with all prior versions.
const codeRunPageSize = 512
const codeRunLeafSize = 64

type codeRunLeaf [codeRunLeafSize][]codeRun
type codeRunPage [codeRunPageSize / codeRunLeafSize]*codeRunLeaf
type codeRunPages []*codeRunPage

func (p codeRunPages) row(base [][]codeRun, i int) []codeRun {
	if len(p) != 0 {
		if page := p[i/codeRunPageSize]; page != nil {
			if leaf := page[(i%codeRunPageSize)/codeRunLeafSize]; leaf != nil {
				return leaf[i%codeRunLeafSize]
			}
		}
	}
	return base[i]
}
func (c *codeEditorCache) row(i int) []codeRun { return c.pages.row(c.rows, i) }
func (c *codeEditorCache) setRow(i int, runs []codeRun) {
	if len(c.rows) <= codeRunPageSize {
		c.rows = slices.Clone(c.rows)
		c.rows[i] = runs
		return
	}
	if len(c.pages) == 0 {
		c.pages = make(codeRunPages, (len(c.rows)+codeRunPageSize-1)/codeRunPageSize)
	} else {
		c.pages = slices.Clone(c.pages)
	}
	index := i / codeRunPageSize
	page := new(codeRunPage)
	if old := c.pages[index]; old != nil {
		*page = *old
	}
	group := (i % codeRunPageSize) / codeRunLeafSize
	leaf := new(codeRunLeaf)
	if old := page[group]; old != nil {
		*leaf = *old
	} else {
		start := i - i%codeRunLeafSize
		copy(leaf[:], c.rows[start:])
	}
	leaf[i%codeRunLeafSize] = runs
	page[group] = leaf
	c.pages[index] = page
}
func (c *codeEditorCache) copyRows(out [][]codeRun, first int) {
	if len(c.pages) == 0 {
		copy(out, c.rows[first:])
		return
	}
	for i := range out {
		out[i] = c.row(first + i)
	}
}
func (c *codeEditorCache) fullSource() string {
	if c.source == "" && c.snapshot.Len() > 0 {
		return c.snapshot.String()
	}
	return c.source
}

type codeLineChange struct {
	before           TextSnapshot
	line, start, end int
}

// Common typing edits are local to the caret's line. Prove that the rest
// of the document is unchanged using the exact replaced range, and verify
// lexical convergence before reusing the suffix. The full path handles
// missed edits, undo, buffer replacements and changes spanning lines.
func (old codeEditorCache) patchLine(b *TextBuffer, language string) (codeEditorCache, bool) {
	snap := b.Snapshot()
	if !old.valid || old.lineCount != snap.LineCount() || old.language != language ||
		language == "python" || language == "yaml" {
		return codeEditorCache{}, false
	}
	edit := b.lastEdit
	if !edit.direct || !old.snapshot.Same(edit.before) {
		return codeEditorCache{}, false
	}
	i := snap.LineOf(edit.start)
	start, end := snap.LineStart(i), snap.LineEnd(i)
	oldEnd := old.snapshot.LineEnd(i)
	if max(end, oldEnd)-start > 64<<10 || edit.end > oldEnd {
		return codeEditorCache{}, false
	}
	before, after := lexNormal, lexNormal
	if len(old.states) > 0 {
		if i > 0 {
			before = old.states[i-1]
		}
		after = old.states[i]
	}
	runs, state := scanCodeLine(snap.Slice(start, end), before, language)
	if state != after {
		return codeEditorCache{}, false
	}
	next := old
	next.source = ""
	next.change = &codeLineChange{before: old.snapshot, line: i, start: start, end: end}
	next.lines = nil // split on demand if a subsequent edit spans lines
	next.first, next.lexed = i, 1
	next.setRow(i, runs)
	return next, true
}

func incrementalCode(old codeEditorCache, text, language string) codeEditorCache {
	n := strings.Count(text, "\n") + 1
	next := codeEditorCache{valid: true, source: text, language: language, lineCount: n, rows: make([][]codeRun, n)}
	// Plain text has no lexical state. A single run arena references only the
	// current document; rebuilding it avoids one clone/allocation per line and
	// never retains obsolete snapshots through incrementally reused runs.
	if language == "" || language == "text" {
		arena := make([]codeRun, n)
		i := 0
		for line := range strings.SplitSeq(text, "\n") {
			arena[i] = codeRun{text: line}
			next.rows[i] = arena[i : i+1 : i+1]
			i++
		}
		return next
	}
	lines := strings.Split(text, "\n")
	next.lines = lines
	next.states = make([]lexicalState, n)
	prefix, suffix := 0, 0
	if old.valid && old.language == language {
		if old.lines == nil {
			old.lines = strings.Split(old.fullSource(), "\n")
		}
		for prefix < min(len(lines), len(old.lines)) && lines[prefix] == old.lines[prefix] {
			prefix++
		}
		for suffix < min(len(lines), len(old.lines))-prefix && lines[len(lines)-1-suffix] == old.lines[len(old.lines)-1-suffix] {
			suffix++
		}
		old.copyRows(next.rows[:prefix], 0)
		copy(next.states, old.states[:prefix])
	}
	next.first = prefix
	state := lexNormal
	if prefix > 0 {
		state = next.states[prefix-1]
	}
	for i := prefix; i < len(lines); i++ {
		oldIndex := len(old.lines) - (len(lines) - i)
		if i >= len(lines)-suffix && oldIndex >= 0 {
			oldBefore := lexNormal
			if oldIndex > 0 {
				oldBefore = old.states[oldIndex-1]
			}
			if state == oldBefore {
				old.copyRows(next.rows[i:], oldIndex)
				copy(next.states[i:], old.states[oldIndex:])
				break
			}
		}
		next.rows[i], state = scanCodeLine(lines[i], state, language)
		next.states[i] = state
		next.lexed++
	}
	return next
}
