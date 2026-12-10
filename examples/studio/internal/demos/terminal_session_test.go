//go:build darwin || linux

package demos

import (
	"fmt"
	"strings"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/terminal"
	"github.com/herlanai/omnigo/omniwindow/host"
)

func TestStudioTerminalRunsInteractiveShell(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	callbacks := make(chan func(), 1)
	var closed bool
	var title string
	w, err := Window("plugin/terminal", false, host.WindowServices{
		RunTask:  func(work func() func()) { go func() { callbacks <- work() }() },
		SetTitle: func(v string) { title = v }, Close: func() { closed = true },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	s, err := ui.NewSurface(w.Width, w.Height, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	mount := func() {
		t.Helper()
		if err := w.BeforeRender(s); err != nil {
			t.Fatal(err)
		}
		if err := s.Mount(w.View()); err != nil {
			t.Fatal(err)
		}
		w.AfterMount(s)
	}
	next := func() {
		t.Helper()
		select {
		case apply := <-callbacks:
			apply()
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for PTY")
		}
	}
	mount()
	if s.Focused() != "terminal/view" {
		t.Fatal("initial focus", s.Focused())
	}
	next()
	if err := s.Resize(704, 480); err != nil {
		t.Fatal(err)
	}
	mount()
	cols, rows := terminal.ViewportCells("", 13, 704-2*terminalPadding, 480-2*terminalPadding)
	size := fmt.Sprintf("grid=%d %d", rows, cols)
	s.TextInput(`printf '\033]2;观测记录\007'; printf 'grid='; stty size`)
	s.Key(ui.KeyEvent{Key: "Enter"})
	for {
		next()
		mount()
		found := false
		for _, n := range s.Accessibility() {
			if n.Role == "terminal" && strings.Contains(n.Description, size) {
				found = true
			}
		}
		if found && title == "观测记录" {
			break
		}
	}
	s.TextInput("exit")
	s.Key(ui.KeyEvent{Key: "Enter"})
	for !closed {
		next()
	}
}

func TestMarkdownSplitEditsLivePreview(t *testing.T) {
	d := New("markdown")
	s, err := ui.NewSurface(1040, 840, ui.NewTheme(false))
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
	mount()
	s.Focus("md/edit")
	s.Key(ui.KeyEvent{Key: "Enter"})
	mount()
	left, ok := s.Bounds("md/source/input")
	right, ok2 := s.Bounds("md/scroll")
	if !ok || !ok2 || right.X <= left.X || right.W < 150 || left.W < 150 {
		t.Fatal("split geometry", left, right)
	}
	s.Focus("md/source/input")
	s.Key(ui.KeyEvent{Key: "a", Command: true})
	s.TextInput("# 实时标题")
	mount()
	for _, n := range s.Accessibility() {
		if n.Role == "heading" && (n.Label == "实时标题" || n.Value == "实时标题") {
			return
		}
	}
	t.Fatal("edited heading missing", s.Accessibility())
}

func TestStudioTerminalCanCloseWhileWaitingForOutput(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	d := New("plugin/terminal")
	d.View()
	tm := d.plugins.terminal
	results := make(chan func(), 1)
	task := func(work func() func()) { go func() { results <- work() }() }
	tm.start(task)
	select {
	case apply := <-results:
		apply()
	case <-time.After(5 * time.Second):
		t.Fatal("shell did not start")
	}
	if tm.run == nil {
		t.Fatal(tm.status)
	}
	d.Close()
	select {
	case apply := <-results:
		apply()
	case <-time.After(5 * time.Second):
		t.Fatal("terminal read outlived window")
	}
	if tm.run != nil {
		t.Fatal("closed shell was restored")
	}
}
