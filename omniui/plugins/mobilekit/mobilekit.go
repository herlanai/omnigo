// Package mobilekit provides optional iOS and Android mobile services.
// Desktop builds do not link native mobile frameworks.
package mobilekit

import (
	"errors"
	"strings"
	"sync"
	"unicode/utf8"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

var ErrUnsupported = errors.New("mobilekit: service unavailable on this platform")
var ErrClosed = errors.New("mobilekit: page closed")

type pageDriver interface {
	place(bounds, clip ui.Rect, show bool)
	focus()
	close()
}

var createPage func(string, func(error)) (pageDriver, error)
var feedback func() error
var copyText func(string) error

// SelectionFeedback requests a short system selection haptic. A successful
// request does not imply that a device has a haptic engine or enables it.
func SelectionFeedback() error {
	if feedback == nil {
		return ErrUnsupported
	}
	return feedback()
}

// CopyText writes only. Applications should call it in response to user action.
func CopyText(text string) error {
	if copyText == nil {
		return ErrUnsupported
	}
	if strings.ContainsRune(text, 0) || !utf8.ValidString(text) {
		return errors.New("mobilekit: invalid clipboard text")
	}
	return copyText(text)
}

// Page owns a single, nonpersistent view. Apart from receiving Loaded,
// interact with the page on the mobile event goroutine. Register Close in
// MobileContent.Close. A page can be hidden and mounted again without reload.
type Page struct {
	state  *ui.WebViewState
	driver pageDriver
	markup string
	loaded chan error
	once   sync.Once
	closed bool
}

// NewPage accepts trusted, application-owned HTML. The native view is
// created on first presentation. No application script bridge is exposed.
func NewPage(markup string) (*Page, error) {
	if createPage == nil {
		return nil, ErrUnsupported
	}
	if !utf8.ValidString(markup) || len(markup) > 4<<20 || strings.ContainsRune(markup, 0) {
		return nil, errors.New("mobilekit: invalid HTML or size exceeds 4 MiB")
	}
	p := &Page{markup: markup, loaded: make(chan error, 1)}
	p.state = ui.NewWebViewState(p)
	return p, nil
}

func (p *Page) State() *ui.WebViewState { return p.state }

// Loaded delivers one result for the initial document. Do not block the UI
// waiting for it. Closing a page before it loads delivers ErrClosed.
func (p *Page) Loaded() <-chan error { return p.loaded }
func (p *Page) finish(err error)     { p.once.Do(func() { p.loaded <- err; close(p.loaded) }) }
func (p *Page) Focus() {
	if !p.closed && p.driver != nil {
		p.driver.focus()
	}
}
func (p *Page) Place(bounds, clip ui.Rect, visible, interactive bool) {
	if p.closed {
		return
	}
	show := visible && interactive && clip.W > 0 && clip.H > 0
	if p.driver == nil {
		if !show {
			return
		}
		d, err := createPage(p.markup, p.finish)
		p.markup = ""
		if err != nil {
			p.closed = true
			p.finish(err)
			return
		}
		p.driver = d
	}
	p.driver.place(bounds, clip, show)
}
func (p *Page) Close() {
	if p.closed {
		return
	}
	p.closed = true
	p.markup = ""
	if p.driver != nil {
		p.driver.close()
		p.driver = nil
	}
	p.finish(ErrClosed)
}
