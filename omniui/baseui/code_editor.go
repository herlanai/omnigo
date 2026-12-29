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
	structureSnapshot                     TextSnapshot
	Replace                               *TextBuffer
	Text                                  *TextBuffer
	Scroll                                ScrollState
	Find                                  FindBarState
	FindOptions                           CodeFindOptions
	findIndex                             *codeFindIndex
	replaceError                          error
	cache                                 codeEditorCache
	measuredSnapshot                      TextSnapshot
	measuredFont                          textFaceKey
	measuredShape                         uint64
	measuredLineHeight                    float64
	measuredComposition                   string
	measuredAnchor, measuredCaret         int
	measuredWidth                         float64
}

// Cached runs are immutable so previously mounted elements retain their snapshot.
type codeEditorCache struct {
	valid        bool
	snapshot     TextSnapshot
	language     string
	source       string
	change       *codeLineChange
	rows         [][]codeRun
	pages        codeRunPages
	lineCount    int
	lines        []string
	states       []lexicalState
	first, lexed int // range of lines re-lexed before the old suffix was reusable
}

func (s *CodeEditorState) prepare(language string) *codeEditorCache {
	snapshot := s.Text.Snapshot()
	if s.cache.valid && s.cache.language == language && s.cache.snapshot.Same(snapshot) {
		return &s.cache
	}
	old := s.cache
	if patched, ok := old.patchLine(s.Text, language); ok {
		s.cache = patched
	} else {
		s.cache = incrementalCode(old, s.Text.String(), language)
	}
	s.cache.snapshot = snapshot
	if s.reuseStructure(old) {
		s.structureSnapshot = snapshot
	}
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
	Gutter        *LineGutter
	ScrollMarks   []ScrollMark
	Diagnostics   []CodeDiagnostic
	Appearance    *CodeEditorAppearance
	HideStatus    bool
	foldState     *CodeEditorState
	find          *codeFindIndex
	pages         codeRunPages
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
	if len(state.Folded) > 0 {
		for _, r := range state.Text.extra {
			state.revealFoldedOffset(state.Text.Snapshot().FromRune(r.Caret))
		}
	}
	o.foldState = state
	o.pages = cache.pages
	o.Gutter = o.Gutter.snapshot()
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
			var before string
			if o.OnChange != nil {
				before = state.Text.String()
			}
			state.Text.Replace(value)
			if o.OnChange != nil && before != state.Text.String() {
				o.OnChange(state.Text.String())
			}
		})
	}
	edit.monospace = true
	edit.codeRows = cache.rows
	edit.captureTab = true
	fontKey := textFaceKey{family: o.FontFamily, size: o.FontSize, mono: true}
	// Without folding, wrapping or IME, the rope already indexes every
	// visual line. Avoid building a second full document just to measure it.
	direct := !o.SoftWrap && len(state.Folded) == 0 && state.Text.Composition() == ""
	var virtualSource string
	if !direct {
		virtualSource, _ = codeVirtualDocument(state.Text)
	}
	state.measureDocument(virtualSource, o, fontKey)
	lineHeight := state.measuredLineHeight
	if o.LineHeight > 0 {
		lineHeight = math.Round(o.FontSize * o.LineHeight)
	}
	edit.MinHeight(o.Height - 10)
	measuredWidth := state.measuredWidth + inputTextInset(edit) + 16
	layoutWidth := measuredWidth
	edit.measureContent = func(width float64) (float64, float64) {
		layoutWidth = width
		var rows []codeVisualLine
		count := state.Text.Snapshot().LineCount()
		if !direct {
			rows = state.visualRows(virtualSource, 1e20, o, nil)
			count = len(rows)
		}
		state.updateCaretViewport(o, edit, rows, width, o.Height, lineHeight)
		return max(width, measuredWidth), max(o.Height-10, float64(count)*lineHeight+20)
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
	edit.onKey = func(ev KeyEvent) bool {
		if state.Text.Composition() != "" {
			return false
		}
		if o.OnKey != nil && o.OnKey(ev) {
			return true
		}
		if state.findKey(id, ev, o.ReadOnly) {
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

	children := state.findControls(id, &o)
	scroll := ScrollArea(id+"/scroll", &state.Scroll, edit).Height(o.Height).HorizontalScroll(!o.SoftWrap).OverlayScrollbars(true).AutoHideScrollbars(true).ScrollMarks(o.ScrollMarks)
	if o.Gutter != nil {
		scroll.lineGutter(layoutCodeGutter)
	}
	children = append(children, scroll, Text(id+"/status", fmt.Sprintf("%d lines · %s · Ctrl/Cmd+F find · Ctrl/Cmd+Tab leave editor", cache.lineCount, o.Language)).FontSize(12).Muted(true).Hidden(o.HideStatus))
	return Column(id, children...).Gap(0)
}
