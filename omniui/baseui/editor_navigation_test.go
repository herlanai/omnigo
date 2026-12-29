package baseui

import "testing"

func TestGoToLineUnicodeValidationAndReadOnly(t *testing.T) {
	s := surface(t)
	document := NewTextBuffer("你好\r\n世界\n")
	state := &GoToLineState{Query: NewTextBuffer("2")}
	line := 0
	build := func() *Element { return GoToLine("goto", state, document, func(v int) { line = v }) }
	mount(t, s, build())
	click(t, s, "goto/go")
	a, b := document.Selection()
	if a != 4 || b != 4 || line != 2 {
		t.Fatal(a, b, line)
	}
	state.Query.Set("4")
	mount(t, s, build())
	click(t, s, "goto/go")
	if state.Error == "" || line != 2 {
		t.Fatal("invalid line accepted")
	}
	state.Query.Set("3")
	mount(t, s, build().ReadOnly(true))
	click(t, s, "goto/go")
	if line != 2 {
		t.Fatal("readonly navigation")
	}
	mount(t, s, build())
	click(t, s, "goto/go")
	a, b = document.Selection()
	if a != 7 || b != 7 || line != 3 || state.Error != "" {
		t.Fatal(a, b, line, state.Error)
	}
	if document.String() != "你好\r\n世界\n" {
		t.Fatal("document modified")
	}
}
func TestCompletionStaleUnicodeUndoAndDisabled(t *testing.T) {
	doc := NewTextBuffer("你.Pr")
	state := &CompletionState{}
	item := CompletionItem{ID: "print", Label: "Print", InsertText: "Print()"}
	if state.Begin(doc, -1, 2) || state.Begin(doc, 1, 99) {
		t.Fatal("bad range")
	}
	if !state.Begin(doc, 2, 4) || !state.Apply(doc, item) || doc.String() != "你.Print()" {
		t.Fatal("unicode insertion", doc.String())
	}
	doc.Undo()
	if doc.String() != "你.Pr" {
		t.Fatal("undo")
	}
	state.Begin(doc, 2, 4)
	doc.Set("changed")
	if state.Apply(doc, item) {
		t.Fatal("stale edit applied")
	}
	state.Begin(doc, 0, 7)
	item.Disabled = true
	if state.Apply(doc, item) {
		t.Fatal("disabled completion")
	}
	item.Disabled = false
	s := surface(t)
	mount(t, s, CompletionMenu("complete", state, doc, []CompletionItem{item}, nil).ReadOnly(true))
	// Every activation route still goes through the control's inherited read-only guard.
	click(t, s, "complete/item/print")
	if doc.String() != "changed" {
		t.Fatal("readonly edit")
	}
}

func TestCompletionItemRangesAreAtomic(t *testing.T) {
	const original = "e\u0301\r\n你.Pr!"
	doc := NewTextBuffer(original)
	doc.Select(8, 8)
	state := &CompletionState{}
	if !state.Begin(doc, 6, 8) {
		t.Fatal("begin")
	}
	before := doc.Snapshot()
	count := 0
	doc.OnChange = func(string) { count++ }
	for _, r := range []CodeSelection{{-1, 3}, {1, 2}, {3, 5}, {0, 10}} {
		if state.Apply(doc, CompletionItem{InsertText: "ignored", Range: &r}) {
			t.Fatal("bad range", r)
		}
	}
	doc.Limit = 10
	item := CompletionItem{Range: &CodeSelection{9, 6}, InsertText: "Print()"}
	if state.Apply(doc, item) || state.Apply(doc, CompletionItem{InsertText: "\xff"}) || count != 0 || doc.Undo() || !before.Same(doc.Snapshot()) {
		t.Fatal("rejected completion changed text or history")
	}
	doc.Limit = 0
	doc.SetComposition("字")
	if state.Apply(doc, item) || !before.Same(doc.Snapshot()) {
		t.Fatal("completion during composition")
	}
	doc.CancelComposition()
	if !state.Apply(doc, item) || doc.String() != "e\u0301\r\n你.Print()" || count != 1 {
		t.Fatal(doc.String(), count)
	}
	if a, c := doc.Selection(); a != 13 || c != 13 {
		t.Fatal("caret", a, c)
	}
	if state.Apply(doc, item) || !doc.Undo() || doc.String() != original {
		t.Fatal("undo")
	}
	if a, c := doc.Selection(); a != 8 || c != 8 {
		t.Fatal("original selection", a, c)
	}
	if !state.Begin(doc, 6, 8) || !state.Apply(doc, CompletionItem{Range: &CodeSelection{0, 0}, InsertText: "//"}) || doc.String() != "//"+original {
		t.Fatal("insert at zero")
	}
}
