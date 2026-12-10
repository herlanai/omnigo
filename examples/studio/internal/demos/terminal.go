package demos

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/terminal"
)

type terminalDemo struct {
	screen                        *terminal.Screen
	selection                     terminal.SelectionState
	input                         *ui.TextBuffer
	scroll                        ui.ScrollState
	run                           *shellRun
	status                        string
	setTitle                      func(string)
	onExit                        func()
	session                       *terminal.Session
	viewportWidth, viewportHeight float64
	focus                         bool
}

type shellRun struct {
	ctx    context.Context
	cancel context.CancelFunc
	input  chan []byte
	output [32 << 10]byte
}

func (t *terminalDemo) stop() {
	if t.run != nil {
		t.run.cancel()
		t.run = nil
	}
	t.session = nil
	t.status = "会话已结束"
}

func (t *terminalDemo) send(data []byte) {
	if t.run == nil {
		return
	}
	select {
	case t.run.input <- data:
	default:
		t.status = "输入队列已满，请重试"
	}
}

func (t *terminalDemo) start(task func(func() func())) {
	if t.run != nil || task == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	run := &shellRun{ctx: ctx, cancel: cancel, input: make(chan []byte, 64)}
	t.run, t.status, t.focus = run, "正在启动…", true
	columns, rows := t.screen.Size()
	shell := os.Getenv("SHELL")
	if !filepath.IsAbs(shell) {
		shell = "/bin/sh"
		if runtime.GOOS == "darwin" {
			shell = "/bin/zsh"
		}
	}
	task(func() func() {
		dir, err := os.UserHomeDir()
		var session *terminal.Session
		if err == nil {
			session, err = terminal.Start(ctx, terminal.Options{Command: shell, Args: []string{"-l", "-i"}, Dir: dir, Env: []string{"TERM=xterm-256color"}, Columns: columns, Rows: rows})
			if err == nil {
				context.AfterFunc(ctx, func() { _ = session.Close() })
			}
		}
		return func() {
			if t.run != run {
				return
			}
			if err != nil {
				t.stop()
				t.status = err.Error()
				return
			}
			t.session = session
			currentColumns, currentRows := t.screen.Size()
			if currentColumns != columns || currentRows != rows {
				_ = session.Resize(currentColumns, currentRows)
			}
			t.selection = terminal.SelectionState{}
			t.input = ui.NewTextBuffer("")
			t.scroll = ui.ScrollState{}
			t.status = shell
			go run.writeInput(session)
			t.read(task, run, session)
		}
	})
}

func (r *shellRun) writeInput(session *terminal.Session) {
	for {
		select {
		case <-r.ctx.Done():
			return
		case data := <-r.input:
			if _, err := session.Write(data); err != nil {
				r.cancel()
				return
			}
		}
	}
}

// Keep one read in flight. The next read starts after the UI has consumed the
// previous bytes so a fast command cannot flood the window's dispatch queue.
func (t *terminalDemo) read(task func(func() func()), run *shellRun, session *terminal.Session) {
	task(func() func() {
		data := run.output[:]
		n, err := session.Read(data)
		if err != nil {
			_ = session.Close()
		}
		return func() {
			if t.run != run {
				return
			}
			previous := t.screen.Title()
			_ = t.screen.Feed(data[:n])
			if title := t.screen.Title(); previous != title && t.setTitle != nil {
				if title == "" {
					title = "Terminal"
				}
				t.setTitle(title)
			}
			if response := t.screen.DrainResponses(); len(response) > 0 {
				t.send(response)
			}
			if err != nil {
				t.stop()
				if errors.Is(err, io.EOF) && t.onExit != nil {
					t.onExit()
					return
				}
				if !errors.Is(err, io.EOF) {
					t.status = err.Error()
				}
				return
			}
			t.read(task, run, session)
		}
	})
}

const terminalPadding = 8

func (t *terminalDemo) fit(width, height float64) {
	if width == t.viewportWidth && height == t.viewportHeight {
		return
	}
	cols, rows := terminal.ViewportCells("", 13, width-2*terminalPadding, height-2*terminalPadding)
	rows = min(rows, 262144/cols)
	if c, r := t.screen.Size(); c == cols && r == rows {
		t.viewportWidth, t.viewportHeight = width, height
		return
	}
	if t.session != nil {
		if err := t.session.Resize(cols, rows); err != nil {
			return
		}
	}
	if t.screen.Resize(cols, rows) == nil {
		t.viewportWidth, t.viewportHeight = width, height
	}
}

func (d *Demo) terminalContent() *ui.Element {
	if d.plugins.terminal == nil {
		screen, _ := terminal.NewScreen(80, 24)
		d.plugins.terminal = &terminalDemo{screen: screen, input: ui.NewTextBuffer("")}
	}
	t := d.plugins.terminal
	if t.run == nil && t.status != "" {
		return ui.Column("root", ui.Text("terminal/error", t.status).Wrap(true), ui.Button("terminal/retry", "重新打开 shell", func() { t.start(d.RunTask) }).Disabled(d.RunTask == nil)).Padding(16).Gap(12)
	}
	options := terminal.ViewOptions{Selection: &t.selection, ScrollState: &t.scroll, InputBuffer: t.input, OnInput: t.send}
	return ui.Column("root", terminal.View("terminal/view", t.screen, options).Width(0).Grow(1)).Padding(terminalPadding)
}
