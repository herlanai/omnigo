//go:build ((windows && omnigo_webview2) || (linux && !android && omnigo_webkitgtk)) && (amd64 || arm64)

package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestEmbeddedDesktopNative(t *testing.T) {
	if os.Getenv("OMNIGO_DESKTOP_PROBE") != "1" {
		t.Skip("requires a display and native web runtime")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()
	var pages [2]*desktopPage
	var states [2]*ui.WebViewState
	var confirmed [2]bool
	var attempts [2]int
	var problem error
	var uiHost *Controller
	var check func(int)
	fail := func(err error) {
		if problem == nil {
			problem = err
		}
		cancel()
	}
	check = func(i int) {
		p := pages[i]
		if ctx.Err() != nil || p == nil || confirmed[i] || uiHost == nil {
			return
		}
		p.Evaluate("document.body && document.body.dataset.omni || ''", func(value any, err error) {
			attempts[i]++
			if n := attempts[i]; n <= 3 || n&(n-1) == 0 {
				t.Logf("page=%d result=%d value=%v err=%v clip=%+v navigation=%+v", i, n, value, err, p.clip, p.Navigation())
			}
			if ctx.Err() != nil {
				return
			}
			if err != nil || value == "" || value == nil || p.clip.W <= 0 || p.Navigation().Loading {
				if _, e := uiHost.Post(ctx, func() error { check(i); return nil }); e != nil {
					fail(e)
				}
				return
			}
			if value != fmt.Sprint(i) {
				fail(fmt.Errorf("unexpected embedded page %d result %v", i, value))
				return
			}
			if err := verifyNativePage(p); err != nil {
				fail(err)
				return
			}
			p.SetZoom(1.1)
			confirmed[i] = true
			if confirmed[0] && confirmed[1] {
				_, e := uiHost.Post(ctx, func() error {
					callbacks := 0
					p.Evaluate("42", func(_ any, err error) {
						callbacks++
						if err == nil {
							fail(errors.New("pending script should be canceled on destroy"))
						}
					})
					p.Destroy()
					p.Destroy()
					if callbacks != 1 {
						fail(fmt.Errorf("script completion count %d", callbacks))
					}
					cancel()
					return nil
				})
				if e != nil {
					fail(e)
				}
			}
		})
	}
	option := func(i int) WebViewOptions {
		return WebViewOptions{
			HTML:         fmt.Sprintf("<!doctype html><title>Page %d</title><body data-omni='%d'><input value='hello'></body>", i, i),
			OnStateReady: func(s *ui.WebViewState) { states[i] = s },
			OnReady:      func(p WebPage) { t.Logf("page %d ready", i); pages[i] = p.(*desktopPage); check(i) },
		}
	}
	err := Run(ctx, Options{InitialWindow: "probe", CreateWindow: func(_ string, _ bool, _ WindowServices) (ContentWindowOptions, error) {
		first := option(0)
		return ContentWindowOptions{Title: "OmniGo Native WebView Probe", Width: 600, Height: 420, DisableGPU: true, WebView: &first, WebViews: []WebViewOptions{option(1)}, View: func() *ui.Element {
			return ui.Column("root", ui.Button("native", "Go button", func() {}), ui.WebView("first", states[0]).Height(130), ui.WebView("second", states[1]).Height(130)).Padding(12).Gap(8)
		}}, nil
	}, OnReady: func(h *Controller) { uiHost = h; check(0); check(1) }})
	if err != nil || problem != nil || !confirmed[0] || !confirmed[1] || !pages[0].closed || !pages[1].closed {
		t.Fatalf("native web probe confirmed=%v err=%v problem=%v", confirmed, err, problem)
	}
}
