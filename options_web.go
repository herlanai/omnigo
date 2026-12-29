//go:build !ios && !android && !omnigo_goonly

package omnigo

import (
	"io/fs"
	"net/http"

	"github.com/herlanai/omnigo/omniweb"
	"github.com/herlanai/omnigo/omniwindow/host"
)

// Options configures a desktop application and its optional Web transport.
type Options struct {
	// Name scopes application data, cache and logs. Defaults to the executable name.
	Name string
	// OnReady runs once on the UI goroutine after native host readiness.
	OnReady func(*Application)
	// OnOpenFiles, OnOpenFile and OnOpenURL receive macOS open events on the UI goroutine,
	// including launches from Finder. Validate inputs before using them.
	// Windows and Linux installers pass open targets as process arguments.
	// OnOpenFiles receives its own slice of decoded paths once per event
	// containing files, before the individual file and URL callbacks.
	OnOpenFiles func(paths []string)
	OnOpenFile  func(path string)
	OnOpenURL   func(rawURL string)
	Streams     *omniweb.Streams
	// Events is application-owned; active HTTP subscriptions end on shutdown.
	Events         *omniweb.Events
	SingleInstance *SingleInstanceOptions
	// Window configures the primary Web window during construction.
	Window *WindowOptions
	// GoWindow creates the initial native content on the UI goroutine.
	GoWindow      func(WindowEnvironment) (ContentWindowOptions, error)
	Services      []Service
	Registrations []Registration
	Assets        fs.FS
	Icon          []byte
	CreateWindow  host.WindowFactory
	InitialWindow string
	Lifecycle     LifecycleOptions
}

type webHost struct {
	routes *http.ServeMux
}

func (a *Application) configureWeb() error {
	a.routes = http.NewServeMux()
	if a.options.Window != nil {
		return a.ConfigureMainWindow(*a.options.Window)
	}
	return nil
}

func (o Options) hasAssets() bool { return o.Assets != nil }

func (a *Application) generate(path string) error { return a.WriteTypeScript(path) }
