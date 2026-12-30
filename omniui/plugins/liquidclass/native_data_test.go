package liquidclass

import (
	"strconv"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestFrostedVirtualViewportRetainsIncrementalScrolling(t *testing.T) {
	s := dataSurface(t, false)
	var state ui.VirtualListState
	o := ui.VirtualListOptions{Count: 1_000_000, RowHeight: 60, Height: 180, Overscan: 1, Disabled: func(i int) bool { return i == 999_999 }}
	built := 0
	build := func() *ui.Element {
		return VirtualList("items", &state, o, func(id string, i int) *ui.Element {
			built++
			return ui.Text(id, strconv.Itoa(i))
		})
	}
	mountData(t, s, build())
	if built != 4 {
		t.Fatalf("built %d initial rows, want 4", built)
	}
	if err := s.ScrollVirtualList("items", 60); err != nil {
		t.Fatal(err)
	}
	if state.Scroll.Y != 60 || built != 5 {
		t.Fatalf("offset %v, built %d rows", state.Scroll.Y, built)
	}
	if r, _ := s.VisibleBounds("items/item/0/select"); r.H > 0 {
		t.Fatal("overscan row escaped", r)
	}
	dataKey(t, s, "items/item/1/select", "End")
	mountData(t, s, build())
	if state.Selected != "999998" || s.Focused() != "items/item/999998/select" || built > 10 {
		t.Fatalf("remote selection %q, focus %q, built %d", state.Selected, s.Focused(), built)
	}
	if _, err := s.RenderScaled(1.25, nil); err != nil {
		t.Fatal(err)
	}

	state = ui.VirtualListState{}
	mountData(t, s, VirtualTextList("text", &state, o))
	if err := s.ScrollVirtualTextList("text", 600); err != nil {
		t.Fatal(err)
	}
	dataPress(t, s, "text/item/10/select")
	if state.Selected != "10" {
		t.Fatal("entering text row did not receive events")
	}
	mountData(t, s, VirtualTextList("text", &state, o).ReadOnly(true))
	if err := s.ScrollVirtualTextList("text", 1200); err != nil || state.Scroll.Y != 600 {
		t.Fatal("read-only scroll", state.Scroll.Y, err)
	}
}

func TestFrostedEditorIMEAndCompletion(t *testing.T) {
	s := dataSurface(t, true)
	buffer := ui.NewTextBuffer("var ")
	buffer.Select(4, 4)
	doc := &ui.CodeEditorState{Text: buffer}
	changed := ""
	build := func() *ui.Element {
		return CodeEditor("editor", doc, ui.CodeEditorOptions{Height: 180, Language: "go", OnChange: func(value string) { changed = value }})
	}
	mountData(t, s, build())
	if !s.Focus("editor/input") {
		t.Fatal("editor not focusable")
	}
	s.SetComposition("雪")
	mountData(t, s, build())
	if buffer.Composition() != "雪" || buffer.String() != "var " || changed != "" {
		t.Fatal("composition was committed too soon")
	}
	if _, err := s.Render(); err != nil {
		t.Fatal(err)
	}
	if err := s.CommitComposition(); err != nil || changed != "var 雪" {
		t.Fatal("IME commit", changed, err)
	}
	if err := s.TextInput(" = fo"); err != nil {
		t.Fatal(err)
	}
	var completion ui.CompletionState
	if !completion.Begin(buffer, 8, 10) {
		t.Fatal("completion range")
	}
	items := []ui.CompletionItem{{ID: "foo", Label: "foo", InsertText: "foo()"}}
	popup := CompletionPopup("results", "editor/input", ui.Rect{X: 72, Y: 12, H: 18}, &completion, buffer, items, nil)
	mountData(t, s, ui.Column("workspace", build(), popup))
	if s.Focused() != "editor/input" {
		t.Fatal("caret popup stole focus")
	}
	dataPress(t, s, "results/item/foo")
	if buffer.String() != "var 雪 = foo()" || !buffer.Undo() || buffer.String() != "var 雪 = fo" {
		t.Fatal("completion was not a single edit", buffer.String())
	}
	mountData(t, s, build().ReadOnly(true))
	if err := s.Paste("readonly"); err != nil || buffer.String() != "var 雪 = fo" {
		t.Fatal("read-only paste", buffer.String(), err)
	}
}

func TestFrostedFormattingAndSelectableText(t *testing.T) {
	s := dataSurface(t, false)
	doc := ui.NewRichEditor("Edit me")
	doc.Text.Select(0, 4)
	mountData(t, s, RichTextEditor("rich", doc, nil))
	dataPress(t, s, "rich/bold")
	spans := doc.Spans()
	if len(spans) != 2 || !spans[0].Bold || spans[0].Text != "Edit" || spans[1].Bold {
		t.Fatal(spans)
	}
	if !doc.Undo() {
		t.Fatal("format undo")
	}
	mountData(t, s, SelectableText("read", "Read", doc.Text))
	if !s.Focus("read") {
		t.Fatal("selectable text not focusable")
	}
	doc.Text.Select(0, 4)
	if value, ok := s.CopySelection(); !ok || value != "Edit" {
		t.Fatal("copy selection", value)
	}
	if _, ok, err := s.CutSelection(); ok || err != nil {
		t.Fatal("cut modified read-only text", err)
	}
}

func TestFrostedDataRowsAndOutline(t *testing.T) {
	s := dataSurface(t, false)
	state := ui.NewDataTableState(1)
	cols := []ui.TableColumn{{ID: "label", Title: "Name", Width: 240, Sortable: true}}
	rows := []ui.DataRow{
		{Key: "b", Cells: map[string]string{"label": "Boreal"}},
		{Key: "a", Cells: map[string]string{"label": "Alpine"}},
	}
	table := func() *ui.Element { return DataTable("records", state, cols, rows) }
	mountData(t, s, table())
	dataPress(t, s, "records/head/label")
	mountData(t, s, table())
	dataPress(t, s, "records/select-page")
	if !state.Selected["a"] || state.Selected["b"] {
		t.Fatal("wrong sorted page", state.Selected)
	}
	if !s.Focus("records/filter") {
		t.Fatal("filter not focusable")
	}
	if err := s.TextInput("boreal"); err != nil {
		t.Fatal(err)
	}
	mountData(t, s, table())
	if _, ok := s.Bounds("records/cell/b/label"); !ok {
		t.Fatal("missing filtered row")
	}
	if _, err := s.Render(); err != nil {
		t.Fatal(err)
	}

	var outline ui.OutlineState[int]
	opts := ui.OutlineOptions[int]{
		ID: strconv.Itoa, Label: strconv.Itoa, RowHeight: 36, Height: 108,
		Children: func(k int) []int {
			if k == 1 {
				return []int{2, 3}
			}
			return nil
		},
	}
	mountData(t, s, TreeOutline("tree", &outline, []int{1}, opts))
	dataKey(t, s, "tree/item/1/select", "Right")
	mountData(t, s, OutlineTable("tree", &outline, []int{1}, opts, []ui.OutlineColumn[int]{{Title: "Item"}}))
	dataKey(t, s, "tree/item/1/select", "Right")
	if !outline.HasSelection || outline.Selected != 2 {
		t.Fatal("child selection", outline.Selected)
	}
}

type dataNativeView struct {
	bounds, clip                ui.Rect
	shown, interactive, focused bool
}

func (view *dataNativeView) Place(bounds, clip ui.Rect, visible, interactive bool) {
	view.bounds, view.clip, view.shown, view.interactive = bounds, clip, visible, interactive
}

func (view *dataNativeView) Focus() { view.focused = true }

func TestFrostedWebViewGeometry(t *testing.T) {
	s := dataSurface(t, false)
	host := &dataNativeView{}
	state := ui.NewWebViewState(host)
	scroll := &ui.ScrollState{}
	mountData(t, s, ui.ScrollArea("scroll", scroll, WebView("web", state)).Height(130))
	s.SyncNativeViews()
	if !host.shown || !host.interactive || host.bounds.H != 280 || host.clip.H != 130 {
		t.Fatal("web view must retain native bounds and clip", host)
	}
	if !s.Focus("web") || !host.focused {
		t.Fatal("native focus")
	}
	mountData(t, s, ui.Text("empty", "Empty"))
	s.SyncNativeViews()
	if host.shown {
		t.Fatal("native view still visible after unmount")
	}
}
