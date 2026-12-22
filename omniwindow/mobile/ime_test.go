package mobile

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"testing"
)

func TestMobileIMETransactions(t *testing.T) {
	b := ui.NewTextBuffer("😀abc")
	readOnly := false
	c, err := newCanvas(Options{Create: func() Content {
		return Content{InitialFocus: "field", View: func() *ui.Element {
			return ui.Column("root", ui.Input("field", "", b).ReadOnly(readOnly), ui.Textarea("area", "", ui.NewTextBuffer("")))
		}}
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.close()
	if err = c.resize(320, 500, 2); err != nil {
		t.Fatal(err)
	}
	b.Select(1, 4)
	var session imeSession
	var publish func(ui.NativeTextState, error)
	var pending imeEvent
	opened, closed := 0, 0
	sync := func() {
		t.Helper()
		if err := session.sync(c, func(state ui.NativeTextState, multi, secure bool, emit func(ui.NativeTextState, error)) (func(), error) {
			if multi || secure {
				t.Fatal("unexpected keyboard traits")
			}
			opened++
			publish = emit
			return func() { closed++ }, nil
		}, func(e any) { pending = e.(imeEvent) }); err != nil {
			t.Fatal(err)
		}
	}
	sync()
	edit := func(text string, at, mark, n int) error {
		publish(ui.NativeTextState{Text: text, Selected: ui.TextRange{Location: at}, Marked: ui.TextRange{Location: mark, Length: n}}, nil)
		return session.apply(c, pending)
	}
	send := func(text string, at, mark, n int) {
		t.Helper()
		if err := edit(text, at, mark, n); err != nil {
			t.Fatal(err)
		}
		sync()
	}
	if err := edit("😀", 1, -1, 0); err == nil || b.String() != "😀abc" {
		t.Fatal("split surrogate")
	}
	send("😀ni", 4, 2, 2)
	send("😀你", 3, 2, 1)
	if b.String() != "😀abc" {
		t.Fatal("early commit", b.String())
	}
	send("😀abc", 2, -1, 0)
	if b.String() != "😀abc" || b.Undo() {
		t.Fatal("cancel created undo")
	}
	send("😀niabc", 4, 2, 2)
	send("😀你abc", 3, 2, 1)
	send("😀你abc", 3, -1, 0)
	if b.String() != "😀你abc" || opened != 1 || closed != 0 || !b.Undo() || b.String() != "😀abc" {
		t.Fatalf("undo/sync %s, %d/%d", b.String(), opened, closed)
	}
	old := publish
	sync()
	old(ui.NativeTextState{Text: "late", Marked: ui.TextRange{Location: -1}}, nil)
	if err = session.apply(c, pending); err != nil || b.String() != "😀abc" {
		t.Fatal("stale callback", err)
	}
	readOnly = true
	if err = c.mount(); err != nil {
		t.Fatal(err)
	}
	sync()
	if closed != opened {
		t.Fatal("still editing read-only field")
	}
}

func TestMobileTextTraits(t *testing.T) {
	b := ui.NewTextBuffer("")
	c, err := newCanvas(Options{Create: func() Content {
		return Content{InitialFocus: "pass", View: func() *ui.Element {
			return ui.Column("root", ui.Input("pass", "", b).Password(true), ui.Textarea("area", "", b))
		}}
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.close()
	if err = c.resize(320, 500, 2); err != nil {
		t.Fatal(err)
	}
	if m, s := c.surface.NativeTextTraits(); m || !s {
		t.Fatal("password traits")
	}
	c.surface.Focus("area")
	if err = c.resize(500, 320, 2); err != nil {
		t.Fatal(err)
	}
	if m, s := c.surface.NativeTextTraits(); !m || s {
		t.Fatal("multiline focus lost on resize")
	}
}

func BenchmarkInputChange(b *testing.B) {
	old := ui.NativeTextState{Text: "Hello 👋🏼 abc", Marked: ui.TextRange{Location: 13, Length: 1}}
	next := ui.NativeTextState{Text: "Hello 👋🏼 ab中", Selected: ui.TextRange{Location: 14}, Marked: ui.TextRange{Location: -1}}
	b.ReportAllocs()
	for b.Loop() {
		inputChange(old, next)
	}
}

func TestIMECommitAndPreeditInOneTransaction(t *testing.T) {
	buf := ui.NewTextBuffer("")
	c, err := newCanvas(Options{Create: func() Content {
		return Content{InitialFocus: "edit", View: func() *ui.Element { return ui.Input("edit", "", buf) }}
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.close()
	if err = c.resize(320, 500, 2); err != nil {
		t.Fatal(err)
	}
	initial, _ := c.surface.NativeText()
	session := imeSession{field: "edit", last: initial}
	update := func(text string, at, start, n int) {
		t.Helper()
		next := ui.NativeTextState{Text: text, Selected: ui.TextRange{Location: at}, Marked: ui.TextRange{Location: start, Length: n}, Editable: true}
		if err := session.apply(c, imeEvent{state: next}); err != nil {
			t.Fatal(err)
		}
		if got, _ := c.surface.NativeText(); got != next {
			t.Fatalf("got %+v want %+v", got, next)
		}
	}
	update("ni", 2, 0, 2)
	update("你hao", 4, 1, 3)
	if buf.String() != "你" {
		t.Fatal("commit retained as preedit", buf.String())
	}
	update("你", 1, -1, 0)
	if !buf.Undo() || buf.String() != "" {
		t.Fatal("cancel damaged prior commit")
	}
}
