//go:build darwin && (amd64 || arm64)

package host

import (
	"encoding/json"
	"fmt"
	"net/url"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// embeddedWeb owns an NSView clipping container and a WKWebView. It is a child
// of the Go window's NSImageView; only this dedicated control renders web content.
type embeddedWeb struct {
	owner                  *window
	state                  *ui.WebViewState
	placement              pagePlacement
	container, web, parent objc.ID
	closed                 bool
	detachUpload           func()
	next                   uint64
	pending                map[uint64]func(any, error)
}

func newEmbeddedWeb(parent objc.ID) (*embeddedWeb, error) {
	if _, err := purego.Dlopen("/System/Library/Frameworks/WebKit.framework/WebKit", purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
		return nil, err
	}
	cls, err := pageContainerClass()
	if err != nil {
		return nil, err
	}
	container := objc.ID(cls).Send(sel("alloc")).Send(sel("initWithFrame:"), rect{})
	container.Send(sel("setHidden:"), true)
	container.Send(sel("setWantsLayer:"), true)
	container.Send(sel("layer")).Send(sel("setMasksToBounds:"), true)
	config := objc.ID(objc.GetClass("WKWebViewConfiguration")).Send(sel("new"))
	config.Send(sel("setWebsiteDataStore:"), objc.ID(objc.GetClass("WKWebsiteDataStore")).Send(sel("nonPersistentDataStore")))
	web := objc.ID(objc.GetClass("WKWebView")).Send(sel("alloc")).Send(sel("initWithFrame:configuration:"), rect{}, config)
	config.Send(sel("release"))
	if web == 0 {
		container.Send(sel("release"))
		return nil, fmt.Errorf("could not create embedded WKWebView")
	}
	detachUpload, err := attachUploadDelegate(web)
	if err != nil {
		web.Send(sel("release"))
		container.Send(sel("release"))
		return nil, err
	}
	container.Send(sel("addSubview:"), web)
	parent.Send(sel("setWantsLayer:"), true)
	parent.Send(sel("addSubview:"), container)
	w := &embeddedWeb{container: container, web: web, parent: parent, detachUpload: detachUpload}
	pageContainers[container] = w
	// Local, functional document: no network is needed to verify native input,
	// DOM events and navigation inside the clipped Go control.
	return w, nil
}
func (w *embeddedWeb) HTML(value string) {
	if !w.closed {
		w.web.Send(sel("loadHTMLString:baseURL:"), stringID(value), objc.ID(0))
	}
}
func (w *embeddedWeb) Place(bounds, clip ui.Rect, visible, interactive bool) {
	if w.closed {
		return
	}
	// A disabled native page is hidden so it cannot intercept native input.
	if !visible || !interactive {
		if w.placement.interactive {
			w.yieldFocus()
		}
		w.placement = pagePlacement{}
		w.container.Send(sel("setHidden:"), true)
		return
	}
	w.PlaceWithOverlays(bounds, clip, true, nil)
}
func (w *embeddedWeb) Focus() {
	if !w.closed && w.placement.interactive {
		w.parent.Send(sel("window")).Send(sel("makeFirstResponder:"), w.web)
	}
}
func (w *embeddedWeb) Close() {
	if w.closed {
		return
	}
	w.closed = true
	if w.owner != nil {
		delete(w.owner.pages, w)
		w.owner = nil
	}
	delete(pageContainers, w.container)
	pending := w.pending
	w.pending = nil
	w.detachUpload()
	w.web.Send(sel("stopLoading"))
	w.container.Send(sel("removeFromSuperview"))
	w.web.Send(sel("release"))
	w.container.Send(sel("release"))
	for _, done := range pending {
		guard(func() { done(nil, fmt.Errorf("webview closed")) })
	}
}

func (w *embeddedWeb) LoadHTML(value string) { w.HTML(value) }
func (w *embeddedWeb) Back() {
	if !w.closed {
		w.web.Send(sel("goBack"))
	}
}
func (w *embeddedWeb) Forward() {
	if !w.closed {
		w.web.Send(sel("goForward"))
	}
}
func (w *embeddedWeb) SetZoom(value float64) {
	if !w.closed && value >= 0.5 && value <= 2 {
		w.web.Send(sel("setPageZoom:"), value)
	}
}

// LoadURL navigates an isolated WKWebView without privileged application bridges.
func (w *embeddedWeb) LoadURL(raw string) error {
	if w.closed {
		return fmt.Errorf("webview closed")
	}
	u, e := url.Parse(raw)
	if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("webview: absolute HTTP(S) URL required")
	}
	target := objc.ID(objc.GetClass("NSURL")).Send(sel("URLWithString:"), stringID(raw))
	if target == 0 {
		return fmt.Errorf("webview: invalid native URL")
	}
	request := objc.ID(objc.GetClass("NSURLRequest")).Send(sel("requestWithURL:"), target)
	w.web.Send(sel("loadRequest:"), request)
	return nil
}
func (w *embeddedWeb) Reload() {
	if !w.closed {
		w.web.Send(sel("reloadFromOrigin"))
	}
}

var _ WebPageController = (*embeddedWeb)(nil)

func (w *embeddedWeb) Stop() {
	if !w.closed {
		w.web.Send(sel("stopLoading"))
	}
}

func (w *embeddedWeb) Navigation() PageNavigation {
	if w.closed {
		return PageNavigation{}
	}
	text := func(s objc.ID) string {
		if s == 0 {
			return ""
		}
		return objc.Send[string](s, sel("UTF8String"))
	}
	return PageNavigation{
		URL:          text(w.web.Send(sel("URL")).Send(sel("absoluteString"))),
		Title:        text(w.web.Send(sel("title"))),
		Loading:      w.web.Send(sel("isLoading")) != 0,
		CanGoBack:    w.web.Send(sel("canGoBack")) != 0,
		CanGoForward: w.web.Send(sel("canGoForward")) != 0,
		Progress:     objc.Send[float64](w.web, sel("estimatedProgress")),
	}
}

// Evaluate invokes done on the UI thread and never retains the returned native object.
func (w *embeddedWeb) Evaluate(script string, done func(any, error)) {
	if done == nil {
		return
	}
	if w.closed {
		done(nil, fmt.Errorf("webview closed"))
		return
	}
	if w.pending == nil {
		w.pending = make(map[uint64]func(any, error))
	}
	w.next++
	id := w.next
	w.pending[id] = done
	block := objc.NewBlock(func(_ objc.Block, value, problem objc.ID) {
		callback := w.pending[id]
		if callback == nil {
			return
		}
		delete(w.pending, id)
		done := func(value any, err error) { guard(func() { callback(value, err) }) }
		if problem != 0 {
			done(nil, fmt.Errorf("javascript: %s", objc.Send[string](problem.Send(sel("localizedDescription")), sel("UTF8String"))))
			return
		}
		if value == 0 {
			done(nil, nil)
			return
		}
		jsonClass := objc.ID(objc.GetClass("NSJSONSerialization"))
		wrapped := objc.ID(objc.GetClass("NSArray")).Send(sel("arrayWithObject:"), value)
		if jsonClass.Send(sel("isValidJSONObject:"), wrapped) == 0 {
			done(nil, fmt.Errorf("javascript: result is not JSON serializable"))
			return
		}
		var nativeError objc.ID
		data := objc.ID(objc.GetClass("NSJSONSerialization")).Send(sel("dataWithJSONObject:options:error:"), wrapped, uint64(0), &nativeError)
		if data == 0 {
			done(nil, fmt.Errorf("javascript: result is not JSON serializable"))
			return
		}
		n := int(data.Send(sel("length")))
		ptr := objc.Send[unsafe.Pointer](data, sel("bytes"))
		bytes := append([]byte(nil), unsafe.Slice((*byte)(ptr), n)...)
		var result []any
		if e := json.Unmarshal(bytes, &result); e != nil {
			done(nil, e)
		} else if len(result) == 1 {
			done(result[0], nil)
		} else {
			done(nil, nil)
		}
	})
	w.web.Send(sel("evaluateJavaScript:completionHandler:"), stringID(script), block)
	block.Release()
}
