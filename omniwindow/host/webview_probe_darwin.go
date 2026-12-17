//go:build darwin && (amd64 || arm64)

package host

import (
	"fmt"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// CheckEmbeddedWeb is an opt-in native smoke probe run on the process main
// thread. It waits for WebKit's navigation callback, never a guessed sleep.
func CheckEmbeddedWeb() error {
	if _, err := purego.Dlopen("/System/Library/Frameworks/Cocoa.framework/Cocoa", purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
		return err
	}
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer pool.Send(sel("drain"))
	app := objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication"))
	app.Send(sel("setActivationPolicy:"), int64(1))
	window := objc.ID(objc.GetClass("NSWindow")).Send(sel("alloc")).Send(sel("initWithContentRect:styleMask:backing:defer:"), rect{S: size{W: width, H: height}}, uint64(1|2|4), uint64(2), false)
	window.Send(sel("setReleasedWhenClosed:"), false)
	defer window.Send(sel("release"))
	defer window.Send(sel("close"))
	parent := objc.ID(objc.GetClass("NSImageView")).Send(sel("alloc")).Send(sel("initWithFrame:"), rect{S: size{W: width, H: height}})
	window.Send(sel("setContentView:"), parent)
	defer parent.Send(sel("release"))
	web, err := newEmbeddedWeb(parent)
	if err != nil {
		return err
	}
	defer web.Close()
	surface, err := ui.NewSurface(width, height, ui.NewTheme(false))
	if err != nil {
		return err
	}
	defer surface.Close()
	if err = surface.Mount(ui.Column("root", ui.WebView("web", ui.NewWebViewState(web)).Width(500).Height(300)).Padding(30)); err != nil {
		return err
	}
	surface.SyncNativeViews()
	loaded := false
	var result error
	stop := func() {
		app.Send(sel("stop:"), objc.ID(0))
		event := objc.ID(objc.GetClass("NSEvent")).Send(sel("otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:"), uint64(15), point{}, uint64(0), float64(0), int64(0), objc.ID(0), int16(0), int64(0), int64(0))
		app.Send(sel("postEvent:atStart:"), event, true)
	}
	var page WebPageController = web
	if page.LoadURL("file:///invalid") == nil {
		return fmt.Errorf("accepted local URL")
	}
	completion := func(value any, err error) {
		if err != nil {
			result = err
		} else if value != "OmniGo WebView probe:Native input" || page.Navigation().Title != "OmniGo WebView probe" {
			result = fmt.Errorf("unexpected WebKit state: %v, %v", value, page.Navigation())
		} else {
			loaded = true
		}
		stop()
	}
	cls, err := objc.RegisterClass("OmniEmbeddedWebProbe", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("webView:didFinishNavigation:"), Fn: func(_ objc.ID, _ objc.SEL, v objc.ID, _ objc.ID) {
			if v.Send(sel("superview")) != web.container {
				result = fmt.Errorf("web view was not embedded")
				stop()
				return
			}
			page.Evaluate("document.title + ':' + document.querySelector('input').value", completion)
		}},
		{Cmd: sel("webView:didFailProvisionalNavigation:withError:"), Fn: func(objc.ID, objc.SEL, objc.ID, objc.ID, objc.ID) {
			result = fmt.Errorf("native WebKit load failed")
			stop()
		}},
	})
	if err != nil {
		return err
	}
	delegate := objc.ID(cls).Send(sel("new"))
	defer delegate.Send(sel("release"))
	web.web.Send(sel("setNavigationDelegate:"), delegate)
	defer web.web.Send(sel("setNavigationDelegate:"), objc.ID(0))
	page.LoadHTML("<!doctype html><title>OmniGo WebView probe</title><input value='Native input'><p>Embedded WebKit is active.</p>")
	window.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	if err := probeWebLayer(parent, surface, web); err != nil {
		return err
	}
	app.Send(sel("run"))
	if result != nil {
		return result
	}
	if !loaded {
		return fmt.Errorf("native navigation callback missing")
	}
	page.Stop()
	if err = surface.Mount(ui.Text("other", "unmounted")); err != nil {
		return err
	}
	surface.SyncNativeViews()
	if web.container.Send(sel("isHidden")) == 0 {
		return fmt.Errorf("unmounted web view remained visible")
	}
	cancelled := 0
	page.Evaluate("document.title", func(_ any, err error) {
		if err != nil {
			cancelled++
		}
	})
	web.Close()
	if cancelled != 1 {
		return fmt.Errorf("pending script was not cancelled")
	}
	return nil
}

func probeWebLayer(parent objc.ID, s *ui.Surface, web *embeddedWeb) error {
	w := &window{view: parent, width: width, height: height, surface: s}
	w.renderer = w.content.configureRenderer(s, openWindowGPU)
	defer w.content.close()
	if w.renderer == nil || w.renderer.device == nil {
		return nil
	}
	windows[parent] = w
	defer delete(windows, parent)
	defer func() {
		if w.idle != nil {
			w.idle.Stop()
		}
		if w.metalLayer != 0 {
			w.metalLayer.Send(sel("removeFromSuperlayer"))
		}
	}()
	if err := w.presentControls(1, &Controller{}); err != nil {
		return err
	}
	if w.metalLayer == 0 || w.metalLayer.Send(sel("isHidden")) != 0 || parent.Send(sel("image")) != 0 {
		return fmt.Errorf("expected direct Metal presentation")
	}
	objc.ID(objc.GetClass("CATransaction")).Send(sel("flush"))
	layers := parent.Send(sel("layer")).Send(sel("sublayers"))
	if layers.Send(sel("firstObject")) != w.metalLayer || web.container.Send(sel("layer")).Send(sel("superlayer")) != parent.Send(sel("layer")) {
		return fmt.Errorf("WebKit is not above Metal")
	}
	return nil
}
