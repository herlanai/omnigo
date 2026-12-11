//go:build !ios && !android

package omnigo

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/herlanai/omnigo/omniwindow/host"
)

// ConfigureMainWindow configures the primary Web UI window. URL is an application-relative
// path, resolved against the framework's private loopback resource server.
// Additional Go content windows are opened through OpenContentWindow after startup.
func (a *Application) ConfigureMainWindow(options WindowOptions) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.used {
		return errors.New("omnigo: configure the primary window before Run")
	}
	if a.options.GoWindow != nil {
		return errors.New("omnigo: choose Window or GoWindow for the primary window")
	}
	if a.window != nil {
		return errors.New("omnigo: primary window already configured")
	}
	if a.options.Assets == nil {
		return errors.New("omnigo: Web UI window requires assets")
	}
	if options.URL == "" {
		options.URL = "/"
	}
	u, err := url.Parse(options.URL)
	if err != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(options.URL, "/") || strings.HasPrefix(options.URL, "//") {
		return errors.New("omnigo: window URL must be an application-relative path")
	}
	if err = options.Validate(); err != nil {
		return err
	}
	if p := options.TrafficLightPosition; p != nil {
		copy := *p
		options.TrafficLightPosition = &copy
	}
	a.window = &options
	return nil
}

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
