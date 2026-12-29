//go:build !ios && !android && omnigo_goonly

package omnigo

import (
	"context"
	"errors"

	"github.com/herlanai/omnigo/omniwindow/host"
)

// Options in a Go-only build excludes the Web main window, HTTP routes,
// events, streams and frontend assets. Single-instance handling, services,
// desktop callbacks and the native UI follow the normal application lifecycle.
type Options struct {
	Name           string
	OnReady        func(*Application)
	OnOpenFiles    func(paths []string)
	OnOpenFile     func(path string)
	OnOpenURL      func(rawURL string)
	SingleInstance *SingleInstanceOptions
	GoWindow       func(WindowEnvironment) (ContentWindowOptions, error)
	Services       []Service
	Registrations  []Registration
	Icon           []byte
	CreateWindow   host.WindowFactory
	InitialWindow  string
	Lifecycle      LifecycleOptions
}

type webHost struct{}

func (a *Application) configureWeb() error { return nil }
func (o Options) hasAssets() bool          { return false }

func (a *Application) generate(string) error {
	return errors.New("omnigo: TypeScript generation requires a build without omnigo_goonly")
}
func (a *Application) serveWindow(context.Context, func(context.Context, host.Options) error, host.Options) error {
	return errors.New("omnigo: Web main windows require a build without omnigo_goonly")
}
