package host

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"sync"
	"sync/atomic"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniwindow"
)

var started atomic.Bool

type WindowServices struct {
	// NewWebView is available once the native window is ready. Windows and
	// Linux require their respective WebView backend tags and runtimes.
	// Call only from a UI callback. Destroy the page on final tab removal.
	NewWebView func(WebViewOptions) (EmbeddedPage, error)
	// Context is cancelled before Close, on failed creation or on host shutdown.
	// Workers may use it from any goroutine.
	Context          context.Context
	SupportsTitleBar bool
	// UI-thread capabilities scoped to this live native content window.
	NativeHandle   func() uintptr
	Invalidate     func()
	Show           func()
	Close          func()
	SetTitle       func(string)
	RunTask        func(work func() func())
	WriteClipboard func(string) bool
}

// WebPage controls an embedded page on the UI goroutine. The host owns its lifetime.
type WebPage interface {
	LoadHTML(string)
	Back()
	Forward()
	SetZoom(float64)
}

// WebPageController extends WebPage for embedded native browsers. Use a type
// assertion in OnReady. Evaluate takes trusted application scripts and
// reports JSON-compatible results on the UI thread. Closing cancels pending calls.
type WebPageController interface {
	WebPage
	LoadURL(string) error
	Reload()
	Stop()
	Navigation() PageNavigation
	Evaluate(script string, done func(any, error))
}

type PageNavigation struct {
	URL, Title                       string
	Loading, CanGoBack, CanGoForward bool
	Progress                         float64
}

type WebViewOptions struct {
	URL          string
	HTML         string
	OnReady      func(WebPage)
	OnStateReady func(*ui.WebViewState)
}

// ContentWindowOptions describes one Go window; callbacks run on its UI goroutine.
// WindowButtonLayout places native macOS traffic lights in a hidden titlebar.
// Left/Top are content-view DIP offsets; Spacing is the distance between buttons.
// Nil leaves the existing hidden-button behavior unchanged.
type WindowButtonLayout struct{ Left, Top, Spacing float64 }

type ContentWindowOptions struct {
	// NativeContextMenus uses platform menus for Surface context commands.
	NativeContextMenus  bool
	MinWidth, MinHeight int
	WindowButtons       *WindowButtonLayout
	WebView             *WebViewOptions
	// WebViews are additional independent pages owned by this window.
	WebViews      []WebViewOptions
	Title         string
	Width, Height int
	View          func() *ui.Element
	// RetainOnBindingChange lets pending bindings, including width and height,
	// refresh the mounted tree without calling View or AfterMount.
	// Use WindowServices.Invalidate when the same action also changes structure
	// or unbound properties. Frames without pending bindings rebuild as usual.
	RetainOnBindingChange bool
	// AnimationFrame optionally updates the mounted tree instead of calling
	// View and AfterMount on continuous animation ticks. Use this for a
	// stable layout. Input, invalidation and resize still rebuild the view.
	// The callback runs on the UI thread after BeforeRender.
	AnimationFrame func(*ui.Surface) error
	// Renderer overrides automatic GPU selection and remains caller-owned.
	// DisableGPU selects CPU painting when Renderer is nil.
	DisableGPU     bool
	Renderer       ui.Renderer
	BeforeRender   func(*ui.Surface) error
	AfterMount     func(*ui.Surface)
	CanClose       func() bool
	HandleKey      func(ui.KeyEvent) bool
	HandleText     func(string) bool
	HandlePointer  func(ui.PointerEvent) bool
	Close          func()
	TitleBarHidden func() bool
	DragRegion     string
	DragRegionID   func() string
}

func (c ContentWindowOptions) close() {
	if c.Close != nil {
		c.Close()
	}
}

// Normalize validates content and returns a copy with host defaults applied.
func (c ContentWindowOptions) Normalize() (ContentWindowOptions, error) {
	if c.View == nil {
		return c, errors.New("host: content View is required")
	}
	if c.Width == 0 {
		c.Width = 1040
	}
	if c.Height == 0 {
		c.Height = 840
	}
	if c.MinWidth < 0 || c.MinHeight < 0 || c.MinWidth > c.Width || c.MinHeight > c.Height {
		return c, errors.New("host: minimum size must fit initial window size")
	}
	if c.WindowButtons != nil {
		b := *c.WindowButtons
		if b.Spacing == 0 {
			b.Spacing = 22
		}
		for _, v := range []float64{b.Left, b.Top, b.Spacing} {
			if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 16384 {
				return c, errors.New("host: invalid window button layout")
			}
		}
		if b.Spacing < 16 {
			return c, errors.New("host: window button spacing too small")
		}
		c.WindowButtons = &b
	}
	if err := (omniwindow.WindowOptions{Title: c.Title, Width: c.Width, Height: c.Height}).Validate(); err != nil {
		return c, err
	}
	if c.Width > 16384 || c.Height > 16384 || int64(c.Width)*int64(c.Height) > 16_000_000 {
		return c, errors.New("host: canvas exceeds pixel budget")
	}
	return c, nil
}

type WindowFactory func(key string, dark bool, services WindowServices) (ContentWindowOptions, error)
type Options struct {
	// NativeExchange handles trusted same-origin RPC off the UI goroutine.
	NativeExchange func(context.Context, []byte) ([]byte, error)
	Window         omniwindow.WindowOptions
	Icon           []byte
	CreateWindow   WindowFactory
	InitialWindow  string               // Required without a Web UI shell URL.
	OnReady        func(*Controller)    // UI callback; start workers here, never wait on Controller methods.
	OnOpenFiles    func(paths []string) // macOS batch before individual file and URL callbacks.
	OnOpenFile     func(path string)    // macOS file open events, on the UI goroutine.
	OnOpenURL      func(rawURL string)  // macOS non-file URL events, on the UI goroutine.
	OnQuit         func()
}

func (o Options) normalized() (Options, error) {
	if o.Window.Width == 0 {
		o.Window.Width = 1280
	}
	if o.Window.Height == 0 {
		o.Window.Height = 820
	}
	if o.Window.Title == "" {
		o.Window.Title = "OmniGo"
	}
	if err := o.Window.Validate(); err != nil {
		return o, err
	}
	if o.Window.URL != "" {
		u, err := url.Parse(o.Window.URL)
		if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return o, fmt.Errorf("host: shell requires an absolute HTTP(S) URL")
		}
	} else if o.InitialWindow == "" || o.CreateWindow == nil {
		return o, errors.New("host: shell URL or initial content window required")
	}
	o.Icon = append([]byte(nil), o.Icon...)
	if p := o.Window.TrafficLightPosition; p != nil {
		copy := *p
		o.Window.TrafficLightPosition = &copy
	}
	return o, nil
}

// Run owns the native loop and must be entered from the process main thread.
// Native hosts are single-use per process. Web shells may require build tags.
func Run(ctx context.Context, options Options) error {
	if ctx == nil {
		return errors.New("host: nil context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	options, err := options.normalized()
	if err != nil {
		return err
	}
	if !Available {
		return ErrUnsupported
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	quit := options.OnQuit
	var once sync.Once
	options.OnQuit = func() {
		once.Do(func() {
			defer cancel()
			if quit != nil {
				quit()
			}
		})
	}
	return runNative(ctx, options)
}

// EmbeddedPage is confined to its owner window's UI goroutine. Unmounting
// State hides the page without losing navigation history. Destroy cancels
// pending evaluations, releases native resources and is idempotent.
type EmbeddedPage interface {
	WebPageController
	State() *ui.WebViewState
	Focus()
	Destroy()
}
