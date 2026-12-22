//go:build !android && omnigo_webkitgtk && (amd64 || arm64)

package host

import (
	"errors"
	"fmt"
	"image"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

func enableDesktopPages(w *softwareWindow) {
	w.pageDriver = func(p *desktopPage) desktopPageDriver { return &gtkPage{page: p} }
}

type xShapeRect struct {
	X, Y          int16
	Width, Height uint16
}

type embeddedGTK struct {
	*gtkAPI
	backends                        func(string)
	decorated, visible              func(uintptr, int32)
	realize, unref                  func(uintptr)
	surface, display, xdisplay, xid func(uintptr) uintptr
	grab                            func(uintptr) int32
	click                           func() uintptr
	phase                           func(uintptr, int32)
	addController                   func(uintptr, uintptr)
	reparent                        func(uintptr, uintptr, uintptr, int32, int32) int32
	position                        func(uintptr, uintptr, int32, int32, uint32, uint32) int32
	shape                           func(uintptr, uintptr, int32, int32, int32, *xShapeRect, int32, int32, int32)
	focus                           func(uintptr, uintptr, int32, uintptr) int32
	sync                            func(uintptr, int32) int32
	loadHTML                        func(uintptr, string, uintptr)
	reload, back, forward           func(uintptr)
	address, pageTitle              func(uintptr) string
	canBack, canForward, loading    func(uintptr) int32
	progress                        func(uintptr) float64
	zoom                            func(uintptr, float64)
	eval                            func(uintptr, string, int64, uintptr, uintptr, uintptr, uintptr, uintptr)
	finish                          func(uintptr, uintptr, *uintptr) uintptr
	toJSON                          func(uintptr, uint32) *byte
	free                            func(*byte)
	freeError                       func(uintptr)
	cancellable                     func() uintptr
	cancel                          func(uintptr)
	defaultContext                  func() uintptr
	ctx                             uintptr
	acquire                         func(uintptr) int32
	prepare                         func(uintptr, *int32) int32
	query                           func(uintptr, int32, *int32, *unix.PollFd, int32) int32
	check                           func(uintptr, int32, *unix.PollFd, int32) int32
	dispatch, release               func(uintptr)
	fds                             []unix.PollFd
	done, pressed, policy           uintptr
	serial                          uintptr
	calls                           map[uintptr]gtkEvaluation
	pages                           map[uintptr]*gtkPage
}
type gtkEvaluation struct {
	page *desktopPage
	id   uint64
}
type gtkPage struct {
	a                                 *embeddedGTK
	page                              *desktopPage
	window, web, display, xid, cancel uintptr
	mapped                            bool
}

var embeddedKit = sync.OnceValues(func() (*embeddedGTK, error) {
	base, err := loadGTK()
	if err != nil {
		return nil, err
	}
	a := &embeddedGTK{gtkAPI: base, pages: make(map[uintptr]*gtkPage), calls: make(map[uintptr]gtkEvaluation)}
	libs := map[string]map[string]any{
		"libgtk-4.so.1": {
			"gdk_set_allowed_backends": &a.backends, "gtk_widget_set_visible": &a.visible, "gtk_window_set_decorated": &a.decorated,
			"gtk_widget_realize": &a.realize, "gtk_native_get_surface": &a.surface, "gtk_widget_get_display": &a.display, "gdk_x11_display_get_xdisplay": &a.xdisplay,
			"gdk_x11_surface_get_xid": &a.xid, "gtk_widget_grab_focus": &a.grab,
			"gtk_gesture_click_new": &a.click, "gtk_event_controller_set_propagation_phase": &a.phase, "gtk_widget_add_controller": &a.addController,
		},
		"libX11.so.6":  {"XReparentWindow": &a.reparent, "XMoveResizeWindow": &a.position, "XSetInputFocus": &a.focus, "XSync": &a.sync},
		"libXext.so.6": {"XShapeCombineRectangles": &a.shape},
		"libwebkitgtk-6.0.so.4": {
			"webkit_web_view_load_html": &a.loadHTML, "webkit_web_view_reload": &a.reload, "webkit_web_view_go_back": &a.back, "webkit_web_view_go_forward": &a.forward,
			"webkit_web_view_get_uri": &a.address, "webkit_web_view_get_title": &a.pageTitle, "webkit_web_view_can_go_back": &a.canBack, "webkit_web_view_can_go_forward": &a.canForward,
			"webkit_web_view_is_loading": &a.loading, "webkit_web_view_get_estimated_load_progress": &a.progress, "webkit_web_view_set_zoom_level": &a.zoom,
			"webkit_web_view_evaluate_javascript": &a.eval, "webkit_web_view_evaluate_javascript_finish": &a.finish,
		},
		"libjavascriptcoregtk-6.0.so.1": {"jsc_value_to_json": &a.toJSON},
		"libgio-2.0.so.0":               {"g_cancellable_new": &a.cancellable, "g_cancellable_cancel": &a.cancel},
		"libgobject-2.0.so.0":           {"g_object_unref": &a.unref},
		"libglib-2.0.so.0": {
			"g_free": &a.free, "g_error_free": &a.freeError, "g_main_context_default": &a.defaultContext, "g_main_context_acquire": &a.acquire, "g_main_context_prepare": &a.prepare,
			"g_main_context_query": &a.query, "g_main_context_check": &a.check, "g_main_context_dispatch": &a.dispatch, "g_main_context_release": &a.release,
		},
	}
	for lib, symbols := range libs {
		handle, e := purego.Dlopen(lib, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if e != nil {
			return nil, fmt.Errorf("host: embedded WebKitGTK requires %s: %w", lib, e)
		}
		for name, fn := range symbols {
			addr, e := purego.Dlsym(handle, name)
			if e != nil {
				return nil, fmt.Errorf("host: missing %s: %w", name, e)
			}
			purego.RegisterFunc(fn, addr)
		}
	}
	a.backends("x11")
	if a.init() == 0 {
		return nil, errors.New("host: embedded WebKitGTK requires GTK's X11 backend")
	}
	// Purego callback slots have process lifetime. Route all pages and
	// evaluations through one callback per signal, never one per operation.
	a.ctx = a.defaultContext()
	if a.ctx == 0 {
		return nil, errors.New("host: missing GLib default context")
	}
	a.done = purego.NewCallback(a.complete)
	a.policy = purego.NewCallback(func(_ uintptr, decision uintptr, kind int32, _ uintptr) int32 {
		if kind == 1 {
			a.ignore(decision)
			return 1
		}
		if kind == 0 {
			uri := a.uri(a.request(a.action(decision)))
			if uri != "about:blank" && !desktopHTTPURL(uri) {
				a.ignore(decision)
				return 1
			}
		}
		return 0
	})
	a.pressed = purego.NewCallback(func(_ uintptr, _ int32, _, _ float64, id uintptr) {
		if page := a.pages[id]; page != nil {
			page.command("focus")
		}
	})
	return a, nil
})

// Merge GLib and Xlib into one blocking poll. The GTK default context is
// driven exclusively on the owning software UI thread, including child pages.
func (a *embeddedGTK) poll(native []unix.PollFd, timeout int) error {
	if a.acquire(a.ctx) == 0 {
		return errors.New("host: GTK default context owned by another thread")
	}
	defer a.release(a.ctx)
	var priority, deadline, n int32
	ready := a.prepare(a.ctx, &priority)
	for {
		if len(a.fds) < 64 {
			a.fds = make([]unix.PollFd, 64)
		}
		n = a.query(a.ctx, priority, &deadline, &a.fds[0], int32(len(a.fds)-len(native)))
		if n < 0 || n > 65536 {
			return errors.New("host: invalid GTK descriptor count")
		}
		if int(n)+len(native) <= len(a.fds) {
			break
		}
		a.fds = make([]unix.PollFd, int(n)+len(native)+16)
	}
	if ready != 0 {
		timeout = 0
	} else if deadline >= 0 && (timeout < 0 || int(deadline) < timeout) {
		timeout = int(deadline)
	}
	fds := a.fds[:int(n)+len(native)]
	copy(fds[n:], native)
	if _, err := unix.Poll(fds, timeout); err != nil {
		return err
	}
	copy(native, fds[n:])
	if a.check(a.ctx, priority, &a.fds[0], n) != 0 {
		a.dispatch(a.ctx)
	}
	return nil
}

func (g *gtkPage) open() error {
	a, err := embeddedKit()
	if err != nil {
		return err
	}
	g.a = a
	g.window = a.window()
	if g.window == 0 {
		return errors.New("host: failed to create GTK container")
	}
	a.decorated(g.window, 0)
	g.web = a.webview()
	if g.web == 0 {
		return errors.New("host: failed to create WebKitGTK view")
	}
	a.child(g.window, g.web)
	a.realize(g.window)
	g.display = a.xdisplay(a.display(g.window))
	g.xid = a.xid(a.surface(g.window))
	if g.xid == 0 || g.display == 0 {
		return errors.New("host: cannot obtain GTK X11 child")
	}
	parent := g.page.owner.native
	a.reparent(g.display, g.xid, parent.NativeHandle(), 0, 0)
	a.sync(g.display, 0)
	parent.SetX11Poll(a.poll)
	g.cancel = a.cancellable()
	a.pages[g.xid] = g
	click := a.click()
	a.phase(click, 1)
	a.connect(click, "pressed", a.pressed, g.xid, 0, 0)
	a.addController(g.web, click)
	a.connect(g.web, "decide-policy", a.policy, 0, 0, 0)
	return g.page.nativeReady()
}

func (g *gtkPage) place(frame image.Rectangle, parts []image.Rectangle) error {
	a := g.a
	if len(parts) == 0 {
		if g.mapped {
			a.visible(g.window, 0)
			g.mapped = false
		}
		return nil
	}
	if frame.Dx() > 32767 || frame.Dy() > 32767 {
		return errors.New("host: GTK child exceeds X11 extent")
	}
	regions := make([]xShapeRect, len(parts))
	for i, r := range parts {
		regions[i] = xShapeRect{int16(r.Min.X), int16(r.Min.Y), uint16(r.Dx()), uint16(r.Dy())}
	}
	a.size(g.window, int32(frame.Dx()), int32(frame.Dy()))
	if !g.mapped {
		a.visible(g.window, 1)
		g.mapped = true
	}
	a.position(g.display, g.xid, int32(frame.Min.X), int32(frame.Min.Y), uint32(frame.Dx()), uint32(frame.Dy()))
	a.shape(g.display, g.xid, 0, 0, 0, &regions[0], int32(len(regions)), 0, 0)
	return nil
}
func (g *gtkPage) load(value string, url bool) error {
	if strings.IndexByte(value, 0) >= 0 {
		return errors.New("webview: invalid NUL in page source")
	}
	if url {
		g.a.load(g.web, value)
	} else {
		g.a.loadHTML(g.web, value, 0)
	}
	return nil
}
func (g *gtkPage) command(op string) {
	a := g.a
	switch op {
	case "back":
		a.back(g.web)
	case "forward":
		a.forward(g.web)
	case "reload":
		a.reload(g.web)
	case "stop":
		a.stop(g.web)
	case "focus":
		if g.mapped {
			a.grab(g.web)
			a.focus(g.display, g.xid, 2, 0)
		}
	}
}
func (g *gtkPage) zoom(v float64) { g.a.zoom(g.web, v) }
func (g *gtkPage) navigation() PageNavigation {
	a, w := g.a, g.web
	return PageNavigation{URL: a.address(w), Title: a.pageTitle(w), Loading: a.loading(w) != 0, CanGoBack: a.canBack(w) != 0, CanGoForward: a.canForward(w) != 0, Progress: a.progress(w)}
}
func (g *gtkPage) evaluate(script string, id uint64) error {
	a := g.a
	a.serial++
	a.calls[a.serial] = gtkEvaluation{g.page, id}
	a.eval(g.web, script, int64(len(script)), 0, 0, g.cancel, a.done, a.serial)
	return nil
}
func (a *embeddedGTK) complete(web, result, token uintptr) {
	call := a.calls[token]
	delete(a.calls, token)
	var problem uintptr
	value := a.finish(web, result, &problem)
	if problem != 0 {
		defer a.freeError(problem)
	}
	if value != 0 {
		defer a.unref(value)
	}
	if call.page == nil {
		return
	}
	if value == 0 || problem != 0 {
		call.page.result(call.id, "", errors.New("webview: JavaScript evaluation failed"))
		return
	}
	json := a.toJSON(value, 0)
	if json == nil {
		call.page.result(call.id, "", errors.New("webview: result is not JSON"))
		return
	}
	defer a.free(json)
	call.page.result(call.id, unix.BytePtrToString(json), nil)
}
func (g *gtkPage) close() {
	a := g.a
	if a == nil {
		return
	}
	delete(a.pages, g.xid)
	for id, c := range a.calls {
		if c.page == g.page {
			delete(a.calls, id)
		}
	}
	if g.cancel != 0 {
		a.cancel(g.cancel)
		a.unref(g.cancel)
	}
	if g.web != 0 {
		a.stop(g.web)
	}
	if g.window != 0 {
		a.destroy(g.window)
	}
	if g.display != 0 {
		a.sync(g.display, 0)
	}
}
