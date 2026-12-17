package baseui

import (
	"fmt"
	"go/scanner"
	"go/token"
	"image/color"
	"math"
	"strings"
)

type CodeEditorState struct {
	visualCache                           codeVisualCache
	measuredLines                         map[string]codeMeasuredLine
	pointerUnit, pointerStart, pointerEnd int
	goalX                                 float64
	goalValid                             bool
	navigationCaret                       int
	revealCaret, viewportSeen             bool
	viewportAnchor, viewportCaret         int
	viewportSnapshot                      TextSnapshot
	viewportComposition                   string
	viewportVirtualCaret                  int
	Folded                                map[int]bool
	foldRanges                            map[int]int
	bracketPairs                          []codeBracket
	structureLanguage                     string
	structureSource                       string
	Replace                               *TextBuffer
	Text                                  *TextBuffer
	Scroll                                ScrollState
	Find                                  FindBarState
	cache                                 codeEditorCache
	measuredSnapshot                      TextSnapshot
	measuredFont                          textFaceKey
	measuredLineHeight                    float64
	measuredComposition                   string
	measuredWidth                         float64
}

// Cached runs are immutable so previously mounted elements retain their snapshot.
type codeEditorCache struct {
	valid     bool
	snapshot  TextSnapshot
	language  string
	rows      [][]codeRun
	lineCount int
	lines     []string
	states    []lexicalState
	lexed     int
}

func (s *CodeEditorState) prepare(language string) *codeEditorCache {
	snapshot := s.Text.Snapshot()
	if s.cache.valid && s.cache.language == language && s.cache.snapshot.Same(snapshot) {
		return &s.cache
	}
	s.cache = incrementalCode(s.cache, s.Text.String(), language)
	s.cache.snapshot = snapshot
	return &s.cache
}

// CodeSelection uses rune offsets, like TextBuffer.Select.
type CodeSelection struct{ Anchor, Caret int }

// CodeEditorAppearance controls document styling independently of form inputs.
// GutterWidth includes the space before source text; PaddingTop is in DIPs.
type CodeEditorAppearance struct {
	Background, Text, LineNumber, ActiveLineNumber        color.NRGBA
	Selection, InactiveSelection, Cursor, MatchingBracket color.NRGBA
	IndentGuide                                           color.NRGBA
	GutterWidth, PaddingTop                               float64
}

// CodeDiagnostic ranges use rune offsets. Severity 1 is error, 2 warning.
type CodeDiagnostic struct {
	Start, End, Severity int
	Message              string
}
type CodeEditorOptions struct {
	Diagnostics   []CodeDiagnostic
	Appearance    *CodeEditorAppearance
	HideStatus    bool
	foldState     *CodeEditorState
	Selections    []CodeSelection
	Height        float64
	Language      string
	Label         string
	FontSize      float64
	FontFamily    string
	LineHeight    float64
	SoftWrap      bool
	ReadOnly      bool
	NoInputMethod bool
	CursorBlock   bool
	ActiveLine    color.NRGBA
	TokenColors   [8]color.NRGBA
	OnKey         func(KeyEvent) bool
	OnTextInput   func(string) bool
	OnChange      func(string)
}
type codeRun struct {
	text  string
	style int
}

func codeLines(source, language string) [][]codeRun {
	lines := strings.Split(source, "\n")
	out := make([][]codeRun, len(lines))
	language = canonicalCodeLanguage(language)
	if language != "go" {
		state := lexNormal
		for i, line := range lines {
			out[i], state = scanLanguageLine(line, state, language)
		}
		return out
	}
	styles := make([]int, len(source))
	var scan scanner.Scanner
	file := token.NewFileSet().AddFile("editor.go", -1, len(source))
	scan.Init(file, []byte(source), nil, scanner.ScanComments)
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
		for j := start; j < min(len(styles), start+length); j++ {
			styles[j] = style
		}
	}
	offset := 0
	for i, line := range lines {
		for at := 0; at < len(line); {
			style := styles[offset+at]
			end := at + 1
			for end < len(line) && styles[offset+end] == style {
				end++
			}
			out[i] = append(out[i], codeRun{line[at:end], style})
			at = end
		}
		offset += len(line) + 1
	}
	return out
}
func (s *CodeEditorState) FindNext(query string, backward bool) bool {
	if s.Text == nil || query == "" {
		return false
	}
	r := []rune(s.Text.String())
	q := []rune(query)
	a, c := s.Text.Selection()
	start := max(a, c)
	direction := 1
	if backward {
		start = min(a, c) - 1
		direction = -1
	}
	for n := 0; n <= len(r); n++ {
		i := (start + n*direction) % (len(r) + 1)
		if i < 0 {
			i += len(r) + 1
		}
		if i+len(q) <= len(r) && string(r[i:i+len(q)]) == query {
			s.Text.Select(i, i+len(q))
			return true
		}
	}
	return false
}
func CodeEditor(id string, state *CodeEditorState, o CodeEditorOptions) *Element {
	if state == nil {
		panic("baseui: nil code editor")
	}
	if state.Text == nil {
		state.Text = NewTextBuffer("")
	}
	if o.Height == 0 {
		o.Height = 280
	}
	if !finite(o.Height) || o.Height <= 0 {
		panic("baseui: invalid editor height")
	}
	cache := state.prepare(o.Language)
	state.structure()
	_, selectedCaret := state.Text.Selection()
	state.revealFoldedOffset(state.Text.Snapshot().FromRune(selectedCaret))
	o.foldState = state
	if o.FontSize == 0 {
		o.FontSize = 14
	}
	if o.Label == "" {
		o.Label = "Code editor"
	}
	edit := Textarea(id+"/input", o.Label, state.Text).FontSize(o.FontSize).ReadOnly(o.ReadOnly)
	edit.height = 0 // Document height comes from measured visual rows, not Textarea's form-field default.
	edit.codeConfig = &o
	if o.OnTextInput != nil {
		edit.OnTextInput(func(value string) {
			if o.OnTextInput(value) {
				return
			}
			before := state.Text.String()
			state.Text.Replace(value)
			if before != state.Text.String() && o.OnChange != nil {
				o.OnChange(state.Text.String())
			}
		})
	}
	edit.monospace = true
	edit.codeRows = cache.rows
	edit.captureTab = true
	fontKey := textFaceKey{family: o.FontFamily, size: o.FontSize, mono: true}
	virtualSource, _ := codeVirtualDocument(state.Text)
	if state.measuredFont != fontKey || !state.measuredSnapshot.Same(state.Text.Snapshot()) || state.measuredComposition != state.Text.Composition() {
		face := codeEditorFace(o, o.FontSize)
		state.measuredLineHeight = float64(face.Metrics().Height.Ceil()) + 4
		state.measuredWidth = 0
		measureFace := &codeMeasureFace{Face: face}
		previous := state.measuredLines
		if state.measuredFont != fontKey {
			previous = nil
		}
		widths := make(map[string]codeMeasuredLine, len(previous))
		for line := range strings.SplitSeq(virtualSource, "\n") {
			width, ok := widths[line]
			if !ok {
				width, ok = previous[line]
				if !ok {
					width = codeMeasuredLine{text: strings.Clone(line), width: float64(measureFace.measureString(codeExpanded(line, 0)).Ceil())}
				}
				// Clone keys so a reused line cannot retain an obsolete document.
				widths[width.text] = width
			}
			state.measuredWidth = max(state.measuredWidth, width.width)
		}
		state.measuredLines = widths
		state.measuredWidth += inputTextInset(edit) + 16
		state.measuredFont, state.measuredSnapshot = fontKey, state.Text.Snapshot()
		state.measuredComposition = state.Text.Composition()
		face.Close()
	}
	lineHeight := state.measuredLineHeight
	if o.LineHeight > 0 {
		lineHeight = math.Round(o.FontSize * o.LineHeight)
	}
	edit.MinHeight(o.Height - 10)
	layoutWidth := state.measuredWidth
	edit.measureContent = func(width float64) (float64, float64) {
		layoutWidth = width
		// Unwrapped rows use byte offsets only, without glyph metrics.
		rows := state.visualRows(virtualSource, 1e20, o, nil)
		state.updateCaretViewport(o, edit, rows, width, o.Height, lineHeight)
		return max(width, state.measuredWidth), max(o.Height-10, float64(len(rows))*lineHeight+20)
	}
	if o.SoftWrap {
		edit.width = 0
		edit.measureContent = func(width float64) (float64, float64) {
			layoutWidth = width
			face := codeEditorFace(o, o.FontSize)
			defer face.Close()
			rows := state.visualRows(virtualSource, max(1, width-inputTextInset(edit)-12), o, face)
			state.updateCaretViewport(o, edit, rows, width, o.Height, lineHeight)
			return width, max(o.Height-10, float64(len(rows))*lineHeight+20)
		}
		edit.height = 0
	}
	edit.onChange = o.OnChange
	insert := func(value string) {
		if o.ReadOnly {
			return
		}
		before := state.Text.String()
		state.Text.Replace(value)
		if before != state.Text.String() && o.OnChange != nil {
			o.OnChange(state.Text.String())
		}
	}
	edit.onKey = func(ev KeyEvent) bool {
		if state.Text.Composition() != "" {
			return false
		}
		if o.OnKey != nil && o.OnKey(ev) {
			return true
		}
		if (ev.Command && ev.Alt || ev.Ctrl && ev.Shift) && (ev.Key == "[" || ev.Key == "]") {
			_, caret := state.Text.Selection()
			line := state.Text.Snapshot().LineOf(state.Text.Snapshot().FromRune(caret))
			state.structure()
			header := -1
			for start, end := range state.foldRanges {
				if start <= line && line <= end && start > header {
					header = start
				}
			}
			if header >= 0 && state.Folded[header] != (ev.Key == "[") {
				state.ToggleFold(header)
			}
			return true
		}
		if ev.Command && ev.Shift && ev.Key == "\\" {
			a, z := state.matchingBrackets()
			if a >= 0 {
				target := state.Text.Snapshot().RuneOffset(z)
				state.revealFoldedOffset(z)
				state.Text.Select(target, target)
			}
			return true
		}
		if state.Text.Composition() != "" {
			return false
		}
		return state.codeKey(ev, o, edit, layoutWidth, lineHeight, o.Height)
	}

	matches := 0
	if state.Find.Query != nil && state.Find.Query.String() != "" {
		matches = strings.Count(state.Text.String(), state.Find.Query.String())
	}
	selectMatch := func(index int) {
		if state.Find.Query == nil || state.Find.Query.String() == "" {
			return
		}
		source, query := state.Text.String(), state.Find.Query.String()
		at := 0
		for i := 0; i <= index; i++ {
			n := strings.Index(source[at:], query)
			if n < 0 {
				return
			}
			at += n
			if i < index {
				at += len(query)
			}
		}
		state.revealFoldedOffset(at)
		state.Text.Select(len([]rune(source[:at])), len([]rune(source[:at+len(query)])))
		state.Scroll.Y = max(0, float64(strings.Count(source[:at], "\n"))*lineHeight)
	}
	find := FindBar(id+"/find", &state.Find, FindBarOptions{Matches: matches, OnQuery: func(string) { selectMatch(0) }, OnSelect: selectMatch})
	if state.Replace == nil {
		state.Replace = NewTextBuffer("")
	}
	replace := Row(id+"/replace", Input(id+"/replace/value", "Replace with", state.Replace).Grow(1), Button(id+"/replace/one", "Replace", func() {
		query := state.Find.Query.String()
		if query == "" {
			return
		}
		if state.Text.Selected() != query && !state.FindNext(query, false) {
			return
		}
		insert(state.Replace.String())
	}), Button(id+"/replace/all", "Replace all", func() {
		query := state.Find.Query.String()
		if query == "" {
			return
		}
		before := state.Text.String()
		next := strings.ReplaceAll(before, query, state.Replace.String())
		if next != before {
			state.Text.Set(next)
			if o.OnChange != nil {
				o.OnChange(next)
			}
		}
	})).Hidden(!state.Find.Open || o.ReadOnly)

	return Column(id, find, replace, ScrollArea(id+"/scroll", &state.Scroll, edit).Height(o.Height).HorizontalScroll(!o.SoftWrap).OverlayScrollbars(true).AutoHideScrollbars(true), Text(id+"/status", fmt.Sprintf("%d lines · %s · Ctrl/Cmd+F find · Ctrl/Cmd+Tab leave editor", cache.lineCount, o.Language)).FontSize(12).Muted(true).Hidden(o.HideStatus)).Gap(0)
}
