//go:build omnigo_webview2 && (amd64 || arm64)

package host

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/windows"
)

func enableDesktopPages(w *softwareWindow) {
	w.pageDriver = func(p *desktopPage) desktopPageDriver { return &winPage{page: p} }
}

type winPage struct {
	inline               bool
	page                 *desktopPage
	initialized, loading bool
	child                uintptr
	controller, web      *comObject
}

var pageUser = windows.NewLazySystemDLL("user32.dll")
var pageGDI = windows.NewLazySystemDLL("gdi32.dll")
var embeddedRuntime = sync.OnceValues(func() (*windows.Proc, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	loader, err := windows.LoadDLL(filepath.Join(filepath.Dir(exe), "WebView2Loader.dll"))
	if err != nil {
		return nil, fmt.Errorf("webview2: deploy WebView2Loader.dll next to executable: %w", err)
	}
	return loader.FindProc("CreateCoreWebView2EnvironmentWithOptions")
})

func (g *winPage) open() error {
	create, err := embeddedRuntime()
	if err != nil {
		return err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	// Embedded documents have no access to the main shell's profile or RPC.
	profile := filepath.Join(cache, "OmniGo", filepath.Base(exe), "EmbeddedWebView2")
	if err = os.MkdirAll(profile, 0700); err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(profile)
	if err != nil {
		return err
	}
	hr, _, _ := ole.NewProc("CoInitializeEx").Call(0, 2)
	if int32(hr) < 0 {
		return fmt.Errorf("webview2: COM STA initialization: %08x", hr)
	}
	g.initialized = true
	parent := g.page.owner.native.HWND()
	const styleIndex = ^uintptr(15)
	style, _, _ := pageUser.NewProc("GetWindowLongPtrW").Call(parent, styleIndex)
	pageUser.NewProc("SetWindowLongPtrW").Call(parent, styleIndex, style|0x02000000) // WS_CLIPCHILDREN
	class, _ := windows.UTF16PtrFromString("STATIC")
	child, _, err := pageUser.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0x46000000, 0, 0, 1, 1, parent, 0, 0, 0)
	if child == 0 {
		return fmt.Errorf("webview2: child window: %w", err)
	}
	g.child = child
	env := newCOMHandler("{4E8A3389-C9D8-4BD2-B6B5-124FEE6CC14D}", func(result uintptr, environment *comObject) uintptr {
		if g.page.closed {
			return 0
		}
		if int32(result) < 0 || environment == nil {
			g.page.fail(fmt.Errorf("webview2: environment: %08x", result))
			return 0
		}
		ready := newCOMHandler("{6C4819F3-C9B7-4260-8127-C9F5BDE7F68C}", func(result uintptr, controller *comObject) uintptr {
			if g.page.closed {
				if controller != nil {
					_ = comCall(controller, 24)
				}
				return 0
			}
			if int32(result) < 0 || controller == nil {
				g.page.fail(fmt.Errorf("webview2: controller: %08x", result))
				return 0
			}
			g.page.fail(g.attach(controller))
			return 0
		})
		defer ready.release()
		g.page.fail(comCall(environment, 3, g.child, uintptr(unsafe.Pointer(ready))))
		return 0
	})
	defer env.release()
	hr, _, _ = create.Call(0, uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(env)))
	runtime.KeepAlive(name)
	if int32(hr) < 0 {
		return fmt.Errorf("webview2: runtime initialization: %08x", hr)
	}
	return nil
}

func (g *winPage) attach(controller *comObject) error {
	g.controller = controller
	if err := comCall(controller, 1); err != nil {
		return err
	}
	if err := comCall(controller, 25, uintptr(unsafe.Pointer(&g.web))); err != nil {
		return err
	}
	if g.web == nil {
		return errors.New("webview2: missing page")
	}
	for _, s := range []struct {
		slot int
		iid  string
		fn   func(*comObject)
	}{
		{7, "{9ADBE429-F36D-432B-9DDC-F8881FBD76E3}", func(args *comObject) {
			address, err := comString(args, 3)
			// NavigateToString may issue an initial data:text/html navigation,
			// while get_Source subsequently reports about:blank.
			initial := g.inline
			inline := initial && (strings.HasPrefix(address, "data:text/html;") || strings.HasPrefix(address, "data:text/html,"))
			g.inline = false
			if err != nil || (!inline && address != "about:blank" && !desktopHTTPURL(address)) {
				if initial {
					g.page.fail(errors.New("webview2: initial HTML navigation rejected"))
				}
				_ = comCall(args, 8, 1)
			} else {
				g.loading = true
			}
		}},
		{15, "{D33A35BF-1C49-4F98-93AB-006E0533FE1C}", func(*comObject) { g.loading = false }},
		{23, "{15E1C6A3-C72A-4DF3-91D7-D097FBEC6BFD}", func(args *comObject) { _ = comCall(args, 7, 2) }},
		{25, "{79E0AEA4-990B-42D9-AA1D-0FCC2E5BC7F1}", func(*comObject) { g.page.fail(errors.New("webview2: browser process failed")) }},
		{44, "{D4C185FE-C81C-4989-97AF-2D3FA7AB5651}", func(args *comObject) { _ = comCall(args, 6, 1) }},
	} {
		callback := newCOMHandler(s.iid, func(_ uintptr, args *comObject) uintptr {
			if !g.page.closed {
				s.fn(args)
			}
			return 0
		})
		var token int64
		err := comCall(g.web, s.slot, uintptr(unsafe.Pointer(callback)), uintptr(unsafe.Pointer(&token)))
		callback.release()
		if err != nil {
			return err
		}
	}
	return g.page.nativeReady()
}
func (g *winPage) load(value string, isURL bool) error {
	g.inline = !isURL
	slot := 6
	if isURL {
		slot = 5
	}
	if err := comText(g.web, slot, value); err != nil {
		return err
	}
	g.loading = true
	return nil
}
func (g *winPage) place(frame image.Rectangle, parts []image.Rectangle) error {
	if len(parts) == 0 {
		pageUser.NewProc("ShowWindow").Call(g.child, 0)
		return comCall(g.controller, 4, 0)
	}
	// Clip the container, leaving browser layout at its original full size.
	create := pageGDI.NewProc("CreateRectRgn")
	release := pageGDI.NewProc("DeleteObject")
	region, _, _ := create.Call(0, 0, 0, 0)
	if region == 0 {
		return errors.New("webview2: failed to allocate clipping region")
	}
	defer func() {
		if region != 0 {
			release.Call(region)
		}
	}()
	for _, r := range parts {
		rect, _, _ := create.Call(uintptr(r.Min.X), uintptr(r.Min.Y), uintptr(r.Max.X), uintptr(r.Max.Y))
		if rect == 0 {
			return errors.New("webview2: invalid clipping rectangle")
		}
		ok, _, _ := pageGDI.NewProc("CombineRgn").Call(region, region, rect, 2)
		release.Call(rect)
		if ok == 0 {
			return errors.New("webview2: failed to combine clip")
		}
	}
	if ok, _, e := pageUser.NewProc("SetWindowRgn").Call(g.child, region, 1); ok == 0 {
		return fmt.Errorf("webview2: clipping: %w", e)
	}
	region = 0 // now owned by USER32
	if ok, _, e := pageUser.NewProc("SetWindowPos").Call(g.child, 0, uintptr(frame.Min.X), uintptr(frame.Min.Y), uintptr(frame.Dx()), uintptr(frame.Dy()), 0x50); ok == 0 {
		return fmt.Errorf("webview2: position: %w", e)
	}
	if err := comBounds(g.controller, int32(frame.Dx()), int32(frame.Dy())); err != nil {
		return err
	}
	if err := comCall(g.controller, 23); err != nil {
		return err
	}
	return comCall(g.controller, 4, 1)
}
func (g *winPage) command(op string) {
	switch op {
	case "focus":
		_ = comCall(g.controller, 12, 0)
	case "back":
		_ = comCall(g.web, 40)
	case "forward":
		_ = comCall(g.web, 41)
	case "reload":
		_ = comCall(g.web, 31)
	case "stop":
		_ = comCall(g.web, 43)
	}
}
func (g *winPage) zoom(v float64) {
	var put func(*comObject, float64) int32
	purego.RegisterFunc(&put, g.controller.table[8])
	if hr := put(g.controller, v); hr < 0 {
		g.page.fail(fmt.Errorf("webview2: zoom: %08x", uint32(hr)))
	}
}
func (g *winPage) navigation() PageNavigation {
	url, _ := comString(g.web, 4)
	title, _ := comString(g.web, 48)
	var back, forward int32
	_ = comCall(g.web, 38, uintptr(unsafe.Pointer(&back)))
	_ = comCall(g.web, 39, uintptr(unsafe.Pointer(&forward)))
	state := PageNavigation{URL: url, Title: title, Loading: g.loading, CanGoBack: back != 0, CanGoForward: forward != 0}
	if !g.loading {
		state.Progress = 1
	}
	return state
}
func (g *winPage) evaluate(script string, id uint64) error {
	text, e := windows.UTF16PtrFromString(script)
	if e != nil {
		return e
	}
	callback := newCOMHandler("{49511172-CC67-4BCA-9923-137112F4C4CC}", func(hr uintptr, json *uint16) uintptr {
		if !g.page.closed {
			if int32(hr) < 0 || json == nil {
				g.page.result(id, "", fmt.Errorf("webview2: execute script: %08x", hr))
			} else {
				g.page.result(id, windows.UTF16PtrToString(json), nil)
			}
		}
		return 0
	})
	defer callback.release()
	return comCall(g.web, 29, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(callback)))
}
func (g *winPage) close() {
	if g.controller != nil {
		_ = comCall(g.controller, 24)
		_ = comCall(g.controller, 2)
	}
	if g.web != nil {
		_ = comCall(g.web, 2)
	}
	if g.child != 0 {
		pageUser.NewProc("DestroyWindow").Call(g.child)
	}
	if g.initialized {
		ole.NewProc("CoUninitialize").Call()
	}
}
