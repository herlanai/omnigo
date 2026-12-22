//go:build (windows || (linux && !android) || (darwin && !ios)) && (amd64 || arm64)

package host

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"math"
	"net/url"
	"slices"
	"strings"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

type desktopPageDriver interface {
	open() error // calls nativeReady when the controller is available
	place(image.Rectangle, []image.Rectangle) error
	load(string, bool) error
	command(string)
	zoom(float64)
	navigation() PageNavigation
	evaluate(string, uint64) error
	close()
}

type desktopPage struct {
	owner                  *softwareWindow
	state                  *ui.WebViewState
	driver                 desktopPageDriver
	options                WebViewOptions
	ready, closed, visible bool
	userZoom               float64
	next                   uint64
	pending                map[uint64]func(any, error)
	bounds, clip           ui.Rect
	scale                  float64
	holes                  []ui.Rect
}

func (w *softwareWindow) addPage(o WebViewOptions) (p EmbeddedPage, err error) {
	if w.native == nil || w.closed {
		return nil, errors.New("webview: window not ready or already closed")
	}
	if w.pageDriver == nil {
		return nil, fmt.Errorf("%w: embedded pages require omnigo_webview2 on Windows or omnigo_webkitgtk on Linux", ErrUnsupported)
	}
	if o.URL != "" && !desktopHTTPURL(o.URL) {
		return nil, errors.New("webview: absolute HTTP(S) URL required")
	}
	if w.pages == nil {
		w.pages = make(map[*desktopPage]struct{})
	}
	web := &desktopPage{owner: w, options: o}
	web.state = ui.NewWebViewState(web)
	w.pages[web] = struct{}{}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("webview: setup failed: %v", r)
		}
		if err != nil {
			web.Destroy()
			p = nil
		}
	}()
	web.driver = w.pageDriver(web)
	if o.OnStateReady != nil {
		o.OnStateReady(web.state)
	}
	if !web.closed {
		err = web.driver.open()
	}
	if web.closed && err == nil {
		err = errors.New("webview: closed during creation")
	}
	return web, err
}

func (p *desktopPage) nativeReady() (err error) {
	if p.closed {
		return nil
	}
	p.ready = true
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("webview: ready callback: %v", r)
		}
	}()
	o := p.options
	p.options = WebViewOptions{}
	if o.URL != "" {
		err = p.driver.load(o.URL, true)
	} else {
		err = p.driver.load(o.HTML, false)
	}
	if err != nil {
		return err
	}
	if p.userZoom != 0 {
		p.driver.zoom(p.userZoom)
	}
	p.scale = 0 // asynchronous WebView2 creation may follow the first layout
	p.owner.native.Invalidate()
	if o.OnReady != nil {
		o.OnReady(p)
	}
	return nil
}

func (p *desktopPage) fail(err error) {
	if err != nil && !p.closed && p.owner.pageErr == nil {
		p.owner.pageErr = err
		p.owner.native.Invalidate()
	}
}
func desktopHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Hostname() != "" && u.User == nil && (u.Scheme == "https" || u.Scheme == "http")
}
func (p *desktopPage) State() *ui.WebViewState { return p.state }
func (p *desktopPage) LoadURL(raw string) error {
	if p.closed {
		return errors.New("webview closed")
	}
	if !desktopHTTPURL(raw) {
		return errors.New("webview: absolute HTTP(S) URL required")
	}
	if !p.ready {
		p.options.URL = raw
		p.options.HTML = ""
		return nil
	}
	return p.driver.load(raw, true)
}
func (p *desktopPage) LoadHTML(html string) {
	if p.closed {
		return
	}
	if !p.ready {
		p.options.URL = ""
		p.options.HTML = html
		return
	}
	p.fail(p.driver.load(html, false))
}
func (p *desktopPage) command(op string) {
	if p.ready && !p.closed {
		p.driver.command(op)
	}
}
func (p *desktopPage) Back()    { p.command("back") }
func (p *desktopPage) Forward() { p.command("forward") }
func (p *desktopPage) Reload()  { p.command("reload") }
func (p *desktopPage) Stop()    { p.command("stop") }
func (p *desktopPage) Focus() {
	if p.visible {
		p.command("focus")
	}
}
func (p *desktopPage) SetZoom(value float64) {
	if !p.closed && value >= .5 && value <= 2 {
		p.userZoom = value
		if p.ready {
			p.driver.zoom(value)
		}
	}
}
func (p *desktopPage) Navigation() PageNavigation {
	if p.ready && !p.closed {
		return p.driver.navigation()
	}
	return PageNavigation{}
}
func completeEvaluation(done func(any, error), value any, err error) {
	defer func() { _ = recover() }()
	done(value, err)
}
func (p *desktopPage) Evaluate(script string, done func(any, error)) {
	if done == nil {
		return
	}
	if !p.ready || p.closed || len(p.pending) >= 128 || strings.IndexByte(script, 0) >= 0 {
		completeEvaluation(done, nil, errors.New("webview: evaluation unavailable or invalid script"))
		return
	}
	if p.pending == nil {
		p.pending = make(map[uint64]func(any, error))
	}
	p.next++
	id := p.next
	p.pending[id] = done
	if err := p.driver.evaluate(script, id); err != nil {
		p.result(id, "", err)
	}
}
func (p *desktopPage) result(id uint64, raw string, err error) {
	done := p.pending[id]
	if done == nil {
		return
	}
	delete(p.pending, id)
	var value any
	if err == nil {
		err = json.Unmarshal([]byte(raw), &value)
	}
	completeEvaluation(done, value, err)
}
func (p *desktopPage) Destroy() {
	if p.closed {
		return
	}
	p.closed = true
	delete(p.owner.pages, p)
	p.owner = nil
	p.options = WebViewOptions{}
	if p.driver != nil {
		p.driver.close()
	}
	p.driver = nil
	pending := p.pending
	p.pending = nil
	for _, done := range pending {
		completeEvaluation(done, nil, errors.New("webview closed"))
	}
}

func (p *desktopPage) Place(bounds, clip ui.Rect, visible, interactive bool) {
	p.PlaceWithOverlays(bounds, clip, visible && interactive, nil)
}
func (p *desktopPage) PlaceWithOverlays(bounds, clip ui.Rect, interactive bool, holes []ui.Rect) {
	if p.closed || !p.ready {
		return
	}
	if !interactive || clip.W <= 0 || clip.H <= 0 || bounds.W <= 0 || bounds.H <= 0 {
		bounds = ui.Rect{}
		clip = ui.Rect{}
		holes = nil
	}
	scale := p.owner.scale()
	if p.scale == scale && bounds == p.bounds && clip == p.clip && slices.Equal(p.holes, holes) {
		return
	}
	p.bounds, p.clip, p.scale = bounds, clip, scale
	p.holes = append(p.holes[:0], holes...)
	pixels := func(r ui.Rect) image.Rectangle {
		return image.Rect(int(math.Round(r.X*scale)), int(math.Round(r.Y*scale)), int(math.Round((r.X+r.W)*scale)), int(math.Round((r.Y+r.H)*scale)))
	}
	frame := pixels(bounds)
	var parts []image.Rectangle
	if !frame.Empty() {
		for _, r := range visiblePageRects(clip, holes) {
			if part := pixels(r).Intersect(frame); !part.Empty() {
				parts = append(parts, part.Sub(frame.Min))
			}
		}
	}
	p.visible = len(parts) != 0
	p.fail(p.driver.place(frame, parts))
}
