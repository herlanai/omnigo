package demos

import (
	"testing"
	"unicode/utf8"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestMarkdownReplayUnits(t *testing.T) {
	const source = "a b.\n\n中文"
	for _, tc := range []struct{ unit, first string }{
		{"character", "a"}, {"word", "a "}, {"sentence", ""}, {"line", ""}, {"paragraph", ""}, {"immediate", "a b"},
	} {
		p := markdownPlayback{source: source}
		p.advance(tc.unit)
		if got := p.source[:p.visible]; got != tc.first {
			t.Errorf("%s first frame = %q", tc.unit, got)
		}
		for p.received < len(source) {
			p.advance(tc.unit)
			if !utf8.ValidString(source[:p.visible]) {
				t.Fatal(tc.unit, p.visible)
			}
		}
		if p.visible != len(source) {
			t.Fatal(tc.unit, p.visible)
		}
	}
}

func TestMarkdownReplayKeepsEditedDocumentAndIgnoresQueuedFrame(t *testing.T) {
	d := New("markdown")
	defer d.Close()
	d.View()
	m := d.markdown
	m.editor.Text.Set("自定义文档")
	var work func() func()
	task := func(f func() func()) { work = f }
	m.replay(task)
	queued := work()
	m.replay(task)
	queued()
	if m.play == nil || m.play.visible != 0 || m.play.source != "自定义文档" {
		t.Fatal(m.play)
	}
	stale := work()
	d.Close()
	stale()
	if m.play != nil || m.editor.Text.String() != "自定义文档" {
		t.Fatal("closed stream changed source")
	}
}

func TestMarkdownToolbarReplaysCurrentDocument(t *testing.T) {
	d := New("markdown")
	defer d.Close()
	var work func() func()
	d.RunTask = func(f func() func()) { work = f }
	s, err := ui.NewSurface(620, 360, ui.NewTheme(true))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	mount := func() {
		t.Helper()
		if err := s.Mount(d.View()); err != nil {
			t.Fatal(err)
		}
	}
	key := func(id, key string) {
		t.Helper()
		s.Focus(id)
		if err := s.Key(ui.KeyEvent{Key: key}); err != nil {
			t.Fatal(err)
		}
		mount()
	}
	mount()
	key("md/edit", "Enter")
	s.Focus("md/source/input")
	s.Key(ui.KeyEvent{Key: "a", Command: true})
	s.TextInput("# 甲乙丙")
	mount()
	key("md/wrap", "Enter")
	key("md/unit/word", "End")
	key("md/stream", "Enter")
	if work == nil || d.markdown.editing || !d.markdown.wrap || d.markdown.unit != "immediate" {
		t.Fatal("toolbar did not start playback with the selected options")
	}
	work()()
	mount()
	if p := d.markdown.play; p == nil || p.source[:p.visible] != "# 甲" {
		t.Fatal(p)
	}
	work()()
	mount()
	if d.markdown.play != nil {
		t.Fatal("stream did not finish")
	}
	for _, n := range s.Accessibility() {
		if n.Role == "heading" && (n.Label == "甲乙丙" || n.Value == "甲乙丙") {
			return
		}
	}
	t.Fatal("final heading missing")
}
