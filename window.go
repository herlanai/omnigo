//go:build !ios && !android

package omnigo

import (
	"context"
	"errors"

	"github.com/herlanai/omnigo/omniwindow/host"
)

// OpenContentWindow and SetTitleBar are worker-facing calls. Do not wait for them from
// a content factory, UI callback or BeforeRender callback.
func (a *Application) OpenContentWindow(ctx context.Context, key string, dark bool) error {
	h := a.host.Load()
	if h == nil {
		return ErrNotReady
	}
	return h.Open(ctx, key, dark)
}
func (a *Application) SetTitleBar(ctx context.Context, r host.TitleBarRequest) (host.TitleBarState, error) {
	h := a.host.Load()
	if h == nil {
		return host.TitleBarState{}, ErrNotReady
	}
	return h.SetTitleBar(ctx, r)
}

// ContentWindowOptions describes native Go content; its callbacks run on the UI goroutine.
type ContentWindowOptions = host.ContentWindowOptions

// WindowButtonLayout positions native macOS buttons in a hidden Go titlebar.
type WindowButtonLayout = host.WindowButtonLayout

// WindowEnvironment provides capabilities scoped to the content window. RunTask
// dispatches completion to the live window; do not retain transient paint state.
type WindowEnvironment struct {
	host.WindowServices
	Dark bool
}

// TitleBarState reads the primary window state without modifying it.
func (a *Application) TitleBarState(ctx context.Context) (host.TitleBarState, error) {
	h := a.host.Load()
	if h == nil {
		return host.TitleBarState{}, ErrNotReady
	}
	return h.TitleBarState(ctx)
}

// Activate queues a foreground request and restores the front native window if
// minimized. A UI callback may enqueue it but must not wait on the result.
// Completion means the OS request was issued, not guaranteed focus ownership.
func (a *Application) Activate(ctx context.Context) (<-chan error, error) {
	h := a.host.Load()
	if h == nil {
		return nil, ErrNotReady
	}
	return h.Activate(ctx)
}

// Dispatch schedules an application callback on the UI goroutine. Never wait
// for the result from another UI callback.
func (a *Application) Dispatch(ctx context.Context, fn func() error) (<-chan error, error) {
	h := a.host.Load()
	if h == nil {
		return nil, ErrNotReady
	}
	return h.Post(ctx, fn)
}

// Task runs work with the window lifetime and delivers its value or error
// on the UI goroutine while the window is live. Call from a UI callback.
// Use env.RunTask directly for work that needs no typed result.
func Task[T any](env WindowEnvironment, work func(context.Context) (T, error), apply func(T, error)) error {
	if env.Context == nil || env.RunTask == nil {
		return ErrNotReady
	}
	if err := env.Context.Err(); err != nil {
		return err
	}
	if work == nil || apply == nil {
		return errors.New("omnigo: task requires work and completion")
	}
	ctx := env.Context
	env.RunTask(func() func() {
		if ctx.Err() != nil {
			return nil
		}
		value, err := work(ctx)
		return func() {
			if ctx.Err() == nil {
				apply(value, err)
			}
		}
	})
	return nil
}
