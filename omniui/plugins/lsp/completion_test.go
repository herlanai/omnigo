package lsp

import (
	"encoding/json"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestPerItemCompletionDefaultsAndOverrides(t *testing.T) {
	// One non-BMP character, a dot and the prefix "ab" before the cursor.
	const source = "😀.abcd"
	b := ui.NewTextBuffer(source)
	b.Select(4, 4)
	d := Document{Snapshot: b.Snapshot()}
	items, err := decodeCompletions(d, 4, json.RawMessage(`{
		"itemDefaults":{"editRange":{
			"insert":{"start":{"line":0,"character":3},"end":{"line":0,"character":5}},
			"replace":{"start":{"line":0,"character":3},"end":{"line":0,"character":7}}
		},"insertTextFormat":2},
		"items":[
			{"label":"snippet","textEditText":"${1:body}"},
			{"label":"default","insertTextFormat":1,"textEditText":"DEF"},
			{"label":"explicit","insertTextFormat":1,"textEdit":{
				"range":{"start":{"line":0,"character":2},"end":{"line":0,"character":5}},"newText":":EF"
			}},
			{"label":"drop","textEdit":{"range":{"start":{"line":0,"character":1},"end":{"line":0,"character":5}},"newText":"invalid"}},
			{"label":"bad-prefix","textEdit":{
				"insert":{"start":{"line":0,"character":3},"end":{"line":0,"character":4}},
				"replace":{"start":{"line":0,"character":3},"end":{"line":0,"character":7}},
				"newText":"too short"
			}}
		]
	}`))
	if err != nil || len(items) != 3 || !items[0].Item.Disabled || items[1].Item.Disabled || items[2].Item.Disabled {
		t.Fatal(items, err)
	}
	if *items[1].Item.Range != (ui.CodeSelection{Anchor: 2, Caret: 6}) || *items[2].Item.Range != (ui.CodeSelection{Anchor: 1, Caret: 4}) {
		t.Fatal(*items[1].Item.Range, *items[2].Item.Range)
	}
	editor := &ui.CodeEditorState{Text: b}
	for i, want := range map[int]string{1: "😀.DEF", 2: "😀:EFcd"} {
		state := &ui.CompletionState{}
		list := BindCompletions(state, editor, items)
		if len(list) != 3 || state.Apply(b, list[0]) || !state.Apply(b, list[i]) || b.String() != want || !b.Undo() || b.String() != source {
			t.Fatal(i, b.String(), list)
		}
	}
	state := &ui.CompletionState{}
	list := BindCompletions(state, editor, items)
	list[1].Range.Anchor = 0
	if state.Apply(b, list[1]) || b.String() != source {
		t.Fatal("changed range must never change the provider edit")
	}
}

func TestCompletionSimpleDefaultEditRange(t *testing.T) {
	b := ui.NewTextBuffer("x.abc")
	d := Document{Snapshot: b.Snapshot()}
	items, err := decodeCompletions(d, 5, json.RawMessage(`{
		"itemDefaults":{"editRange":{"start":{"line":0,"character":1},"end":{"line":0,"character":5}}},
		"items":[{"label":"()","insertText":"ignore"},{"label":"remove","textEditText":""}]
	}`))
	if err != nil || len(items) != 2 || items[0].Item.InsertText != "()" || items[1].Item.InsertText != "" {
		t.Fatal(items, err)
	}
	if err := items[1].Apply(&ui.CodeEditorState{Text: b}); err != nil || b.String() != "x" {
		t.Fatal(err, b.String())
	}
}
