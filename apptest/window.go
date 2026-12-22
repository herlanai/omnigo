//go:build !ios && !android

// Package apptest mounts Go content on a real baseui Surface without a native
// event loop. Use one goroutine for all operations, including task execution.
package apptest

import (
	"context"
	"errors"
	"fmt"

	"github.com/herlanai/omnigo"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniwindow/host"
)

type Window struct {
	Surface   *ui.Surface
	Title     string
	Clipboard string
	ctx       context.Context
	cancel    context.CancelFunc
	content   omnigo.ContentWindowOptions
	tasks     []func() func()
	closed    bool
	dirty     bool
}

// Open mounts the same factory passed to Options.GoWindow. Call Close even
// if the parent context is cancelled. WebViews require a native host.
func Open(ctx context.Context, dark bool, create func(omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error)) (*Window, error) {
	if ctx == nil || create == nil {
		return nil, errors.New("apptest: context and window factory required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	life, cancel := context.WithCancel(ctx)
	w := &Window{ctx: life, cancel: cancel}
	ok := false
	defer func() {
		if !ok {
			w.Close()
		}
	}()
	services := host.WindowServices{
		Context: life, NativeHandle: func() uintptr { return 0 }, Show: func() {},
		Invalidate: func() { w.dirty = true },
		SetTitle:   func(s string) { w.Title = s },
		WriteClipboard: func(s string) bool {
			if life.Err() != nil {
				return false
			}
			w.Clipboard = s
			return true
		},
		Close: func() {
			if w.Surface != nil && !w.closed && (w.content.CanClose == nil || w.content.CanClose()) {
				w.Close()
			}
		},
		RunTask: func(work func() func()) {
			if work != nil && life.Err() == nil {
				w.tasks = append(w.tasks, work)
			}
		},
	}
	content, err := create(omnigo.WindowEnvironment{WindowServices: services, Dark: dark})
	if err != nil {
		return nil, err
	}
	w.content, err = content.Normalize()
	if err != nil {
		return nil, err
	}
	if content.WebView != nil || len(content.WebViews) > 0 {
		return nil, errors.New("apptest: native WebView unavailable")
	}
	w.Title = content.Title
	w.Surface, err = ui.NewSurface(w.content.Width, w.content.Height, ui.NewTheme(dark))
	if err != nil {
		return nil, err
	}
	w.Surface.SetRenderer(content.Renderer)
	if err = w.Render(); err != nil {
		return nil, err
	}
	ok = true
	return w, nil
}

// Render rebuilds the view or flushes an opted-in binding refresh.
// Use Surface.Advance to set an explicit clock.
func (w *Window) Render() error {
	if err := w.ctx.Err(); err != nil {
		return err
	}
	rebuild := w.dirty
	w.dirty = false
	if before := w.content.BeforeRender; before != nil {
		if err := before(w.Surface); err != nil {
			return err
		}
	}
	if err := w.ctx.Err(); err != nil {
		return err
	}
	if w.content.RetainOnBindingChange && !rebuild && !w.dirty && w.Surface.BindingsPending() {
		return w.Surface.FlushBindings()
	}
	view := w.content.View()
	if err := w.ctx.Err(); err != nil {
		return err
	}
	if err := w.Surface.Mount(view); err != nil {
		return err
	}
	if after := w.content.AfterMount; after != nil {
		after(w.Surface)
	}
	return w.ctx.Err()
}

// Click sends primary pointer events at the center of a mounted element.
func (w *Window) Click(id string) error {
	if err := w.ctx.Err(); err != nil {
		return err
	}
	if w.dirty || (w.content.RetainOnBindingChange && w.Surface.BindingsPending()) {
		if err := w.Render(); err != nil {
			return err
		}
	}
	r, ok := w.Surface.Bounds(id)
	if !ok || r.W <= 0 || r.H <= 0 {
		return fmt.Errorf("apptest: no bounds for %q", id)
	}
	for _, kind := range []string{"down", "up"} {
		e := ui.PointerEvent{Kind: kind, X: r.X + r.W/2, Y: r.Y + r.H/2, Clicks: 1}
		if w.content.HandlePointer == nil || !w.content.HandlePointer(e) {
			if w.closed {
				return nil
			}
			if err := w.Surface.Pointer(e); err != nil {
				return err
			}
		}
		if w.closed {
			return nil
		}
		if err := w.Render(); err != nil {
			return err
		}
	}
	return nil
}

// Step runs at most one FIFO task and its completion synchronously. Work
// must not block waiting for the UI. Panics fail the calling test directly.
func (w *Window) Step() (bool, error) {
	if err := w.ctx.Err(); err != nil {
		return false, err
	}
	if len(w.tasks) == 0 {
		return false, nil
	}
	work := w.tasks[0]
	w.tasks[0] = nil
	w.tasks = w.tasks[1:]
	apply := work()
	if err := w.ctx.Err(); err != nil {
		return true, err
	}
	if apply != nil {
		apply()
	}
	if w.closed {
		return true, nil
	}
	return true, w.Render()
}

// Close forces teardown regardless of CanClose, and drops pending work.
func (w *Window) Close() error {
	if w.closed {
		return nil
	}
	w.closed = true
	w.cancel()
	w.tasks = nil
	if w.content.Close != nil {
		w.content.Close()
	}
	if w.Surface != nil {
		return w.Surface.Close()
	}
	return nil
}
