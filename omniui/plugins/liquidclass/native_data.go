package liquidclass

import (
	"image/color"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// The document controls keep their original root, IDs, text buffers, gutters
// and viewports. Paint one frame on the outer layout, never on every line.
func dataPanel(e *ui.Element) *ui.Element {
	return e.CornerRadius(20).Padding(10).AnimateSurface(true).
		WithSurfacePainter(paintSuggestion, true).
		PaintSurface(func(p *ui.Painter, r ui.Rect) {
			finish{fill: milk(p.Theme()), radius: 20, shadow: 4}.draw(p, r)
		})
}

// CodeEditor preserves the application's syntax colors and custom appearance.
// A soft current-line wash helps track the caret across a long document.
func CodeEditor(id string, state *ui.CodeEditorState, o ui.CodeEditorOptions) *ui.Element {
	if o.Appearance == nil && o.ActiveLine.A == 0 {
		o.ActiveLine = color.NRGBA{R: 109, G: 143, B: 221, A: 29}
	}
	return dataPanel(ui.CodeEditor(id, state, o)).Gap(6)
}

func CodeBlock(id, title, source string, state *ui.CodeBlockState, maxLines int, copyText func(string)) *ui.Element {
	return Frost(ui.CodeBlock(id, title, source, state, maxLines, copyText).CornerRadius(20).Padding(16).Gap(10))
}

func CompletionMenu(id string, state *ui.CompletionState, document *ui.TextBuffer, items []ui.CompletionItem, onApply func(ui.CompletionItem)) *ui.Element {
	return dataPanel(ui.CompletionMenu(id, state, document, items, onApply)).Gap(8)
}

// CompletionPopup stays attached to the caret, with focus on the document.
func CompletionPopup(id, anchor string, point ui.Rect, state *ui.CompletionState, document *ui.TextBuffer, items []ui.CompletionItem, onApply func(ui.CompletionItem)) *ui.Element {
	return choices(ui.CompletionPopup(id, anchor, point, state, document, items, onApply).CornerRadius(17).Padding(8))
}

func EditorPopover(id, anchor string, point ui.Rect, children ...*ui.Element) *ui.Element {
	return Frost(ui.EditorPopover(id, anchor, point, children...).CornerRadius(17).Padding(12).Gap(6))
}

func FindBar(id string, state *ui.FindBarState, o ui.FindBarOptions) *ui.Element {
	return dataPanel(ui.FindBar(id, state, o)).Gap(6).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
}

func GoToLine(id string, state *ui.GoToLineState, document *ui.TextBuffer, onNavigate func(int)) *ui.Element {
	return dataPanel(ui.GoToLine(id, state, document, onNavigate)).Gap(6)
}

func DiffReview(id string, s *ui.DiffState, height float64) *ui.Element {
	return dataPanel(ui.DiffReview(id, s, height)).Gap(8)
}

func DiffView(id string, s *ui.DiffState, height float64, onChange func(string)) *ui.Element {
	return dataPanel(ui.DiffView(id, s, height, onChange)).Gap(8)
}

func RichTextEditor(id string, state *ui.RichEditorState, onChange func([]ui.TextSpan)) *ui.Element {
	return dataPanel(ui.RichTextEditor(id, state, onChange)).Gap(10)
}

func RichText(id string, spans []ui.TextSpan, o ui.RichTextOptions) *ui.Element {
	if o.LineHeight == 0 {
		o.LineHeight = 1.6
	}
	return displayFrame(ui.RichText(id, spans, o), 8)
}

// SelectableText keeps document text free of input chrome. Its highlight
// and focus ring follow Theme and use the same glyph metrics as hit testing.
func SelectableText(id, label string, buffer *ui.TextBuffer) *ui.Element {
	return ui.SelectableText(id, label, buffer).FontSize(15).CornerRadius(7)
}

func DataTable(id string, state *ui.DataTableState, columns []ui.TableColumn, source []ui.DataRow) *ui.Element {
	return dataPanel(ui.DataTable(id, state, columns, source)).Gap(12)
}

func TreeOutline[K comparable](id string, state *ui.OutlineState[K], roots []K, o ui.OutlineOptions[K]) *ui.Element {
	return dataPanel(ui.TreeOutline(id, state, roots, o))
}

func OutlineTable[K comparable](id string, state *ui.OutlineState[K], roots []K, o ui.OutlineOptions[K], columns []ui.OutlineColumn[K]) *ui.Element {
	return dataPanel(ui.OutlineTable(id, state, roots, o, columns))
}

// The scroll element owns the virtual range and must remain the root.
// Draw before the scrollbar pass, without changing padding, row height,
// overscan, grid columns or the offsets used by Surface.ScrollVirtualList.
func dataViewport(e *ui.Element) *ui.Element {
	return e.CornerRadius(16).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		if a.Kind == ui.ScrollKind {
			finish{fill: milk(p.Theme()), radius: a.Radius, shadow: 3}.draw(p, a.Bounds)
			return true
		}
		return paintSuggestion(p, a)
	}, true)
}

func FileTree(id string, state *ui.FileTreeState, nodes []ui.FileNode, onOpen func(ui.FileNode)) *ui.Element {
	return dataViewport(ui.FileTree(id, state, nodes, onOpen))
}

func VirtualList(id string, state *ui.VirtualListState, o ui.VirtualListOptions, item func(string, int) *ui.Element) *ui.Element {
	return dataViewport(ui.VirtualList(id, state, o, item))
}

func VirtualTextList(id string, state *ui.VirtualListState, o ui.VirtualListOptions) *ui.Element {
	return dataViewport(ui.VirtualTextList(id, state, o))
}

func VariableList(id string, state *ui.VariableListState, o ui.VariableListOptions, item func(string, int) *ui.Element) *ui.Element {
	return dataViewport(ui.VariableList(id, state, o, item))
}

func GridView(id string, state *ui.VirtualListState, o ui.GridViewOptions, item func(string, int) *ui.Element) *ui.Element {
	return dataViewport(ui.GridView(id, state, o, item))
}

func Resizable(id string, state *ui.SplitState, vertical bool, first, second *ui.Element) *ui.Element {
	return displayFrame(ui.Resizable(id, state, vertical, first, second), 18)
}

// Video retains the native frame player and draws its shadow behind the
// opaque image. Use VideoPlayer for an application-controlled transport.
func Video(id string, player *ui.VideoPlayer) *ui.Element {
	return ui.Video(id, player).CornerRadius(12).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		p.RaisedShadow(a.Bounds, a.Radius, 6, 3, 28)
		return true
	}, false)
}

// WebView styles the backing surface only. Native pixels and their
// rectangular clipping remain under the host's control.
func WebView(id string, state *ui.WebViewState) *ui.Element {
	return ui.WebView(id, state).CornerRadius(18).PaintSurface(func(p *ui.Painter, r ui.Rect) {
		finish{fill: milk(p.Theme()), radius: 18, shadow: 4}.draw(p, r)
	})
}
