//go:build darwin && (arm64 || amd64)

package host

import (
	"errors"
	"fmt"
	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// Ownership is registered before publishing the page. A callback can destroy
// its own page, and a pending evaluation can destroy another during shutdown.
func (w *window) newPage(o WebViewOptions) (page EmbeddedPage, err error) {
	if w.view == 0 || w.pagesClosed {
		return nil, errors.New("webview: window not ready or already closed")
	}
	web, err := newEmbeddedWeb(w.view)
	if err != nil {
		return nil, err
	}
	if w.pages == nil {
		w.pages = make(map[*embeddedWeb]struct{})
	}
	w.pages[web] = struct{}{}
	web.owner = w
	web.state = ui.NewWebViewState(web)
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("webview: setup callback failed: %v", p)
		}
		if err != nil {
			web.Close()
			page = nil
		}
	}()
	if o.URL != "" {
		if err = web.LoadURL(o.URL); err != nil {
			return nil, err
		}
	} else {
		web.HTML(o.HTML)
	}
	if o.OnStateReady != nil {
		o.OnStateReady(web.state)
	}
	if !web.closed && o.OnReady != nil {
		o.OnReady(web)
	}
	if web.closed {
		return nil, errors.New("webview: closed during creation")
	}
	return web, nil
}
func (w *window) closePages() {
	w.pagesClosed = true
	for web := range w.pages {
		web.Close()
	}
	w.pages = nil
}
func (w *embeddedWeb) State() *ui.WebViewState { return w.state }
func (w *embeddedWeb) Destroy()                { w.Close() }
