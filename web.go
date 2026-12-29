//go:build !ios && !android && !omnigo_goonly

package omnigo

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/herlanai/omnigo/internal/apphost"
	"github.com/herlanai/omnigo/internal/codegen"
	"github.com/herlanai/omnigo/omniweb"
	"github.com/herlanai/omnigo/omniwindow"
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

func (a *Application) Handle(pattern string, handler http.Handler) (err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.used {
		return errors.New("omnigo: configure routes before Run")
	}
	if pattern == "/" || strings.HasPrefix(pattern, omniweb.Prefix) {
		return errors.New("omnigo: reserved framework route")
	}
	defer func() {
		if recover() != nil {
			err = errors.New("omnigo: invalid or conflicting HTTP route")
		}
	}()
	a.routes.Handle(pattern, handler)
	return nil
}

// Route adds an application HTTP handler, retaining framework route validation.
func Route(pattern string, handler http.Handler) Registration {
	return func(app *Application) error { return app.Handle(pattern, handler) }
}

func (a *Application) serveWindow(ctx context.Context, native func(context.Context, host.Options) error, options host.Options) error {
	return apphost.ServeWindow(ctx, native, options, apphost.WebOptions{
		Assets: a.options.Assets, Router: a.router, Routes: a.routes,
		Streams: a.options.Streams, Events: a.options.Events,
		Permissions: a.options.Lifecycle.Permissions, Window: *a.window,
	})
}

// GenerateTypeScript snapshots registered RPC, event and stream contracts without starting
// services or a window. Bind all application methods before generating.
func (a *Application) GenerateTypeScript() ([]byte, error) {
	return omniweb.GenerateTypeScriptContracts(a.router, a.options.Events, a.options.Streams)
}

// WriteTypeScript updates the generated application contracts. Identical content is
// untouched; generation errors leave the previous file intact. Replacement uses
// a same-directory rename (atomic on Unix; other filesystems follow os.Rename).
func (a *Application) WriteTypeScript(path string) error {
	return codegen.WriteTypeScript(path, a.GenerateTypeScript)
}

// DesktopBridge explicitly exposes existing native services through OmniWeb.
// Every method requires desktop.read or desktop.dialog permission. The caller
// must grant these in Lifecycle.Permissions for trusted application content.
// No service is exposed merely by importing the framework. Handlers execute on
// RPC workers and use the host's cancelable UI dispatch path.
func DesktopBridge() Registration {
	return func(a *Application) error {
		return Group(
			Query("desktop.platform", omniwindow.CurrentPlatform, "desktop.read"),
			Method("desktop.screen", func(ctx context.Context, _ struct{}) (ScreenState, error) { return a.Screen(ctx) }, "desktop.read"),
			Method("desktop.appearance", func(ctx context.Context, _ struct{}) (AppearanceState, error) { return a.Appearance(ctx) }, "desktop.read"),
			Method("desktop.titlebar", func(ctx context.Context, _ struct{}) (host.TitleBarState, error) { return a.TitleBarState(ctx) }, "desktop.read"),
			Method("desktop.dialog.open", a.OpenDialog, "desktop.dialog"),
			Method("desktop.dialog.save", a.SaveDialog, "desktop.dialog"),
			Method("desktop.dialog.message", a.MessageDialog, "desktop.dialog"),
		)(a)
	}
}
