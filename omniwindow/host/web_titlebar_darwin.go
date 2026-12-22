//go:build darwin && (amd64 || arm64)

package host

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"time"

	"github.com/ebitengine/purego/objc"
)

type webTitleInsets struct{ height, left, controlsLeft, controlsBottom float64 }

func (in webTitleInsets) script() string {
	return fmt.Sprintf(`(()=>{
 const root=document.documentElement;
 if(!root)return;
 const s=root.style;
 s.setProperty('--omnigo-titlebar-height','%[1]gpx');
 s.setProperty('--omnigo-safe-area-inset-top','%[1]gpx');
 s.setProperty('--omnigo-titlebar-inset-left','%[2]gpx');
 s.setProperty('--omnigo-titlebar-inset-right','0px');
 s.setProperty('--omnigo-titlebar-controls-left','%[3]gpx');
 s.setProperty('--omnigo-titlebar-controls-right','0px');
 s.setProperty('--omnigo-titlebar-controls-bottom','%[4]gpx');
})()`, in.height, in.left, in.controlsLeft, in.controlsBottom)
}

func (in webTitleInsets) draggable(x, y float64) bool {
	return in.height > 0 && in.left > 0 && x >= in.left && y >= 0 && y < in.height
}

// The drag handler lives in WebKit's isolated client world. The page can
// mark regions in its DOM, but cannot invoke the native handler directly.
const webDragScript = `(()=>{
 const excluded='[data-omnigo-no-drag],a[href],button,input,select,textarea,label,summary,iframe,audio,video,[contenteditable],[draggable="true"],[role="button"],[role="link"],[role="menuitem"],[role="textbox"],[role="slider"],[role="checkbox"],[role="switch"],[role="tab"]';
 window.addEventListener('mousedown',e=>{
   if(!e.isTrusted || e.button!==0 || e.detail!==1 || e.ctrlKey || e.altKey || e.shiftKey || e.metaKey)return;
   const root=getComputedStyle(document.documentElement);
   if(!(e.clientY>=0 && e.clientY<parseFloat(root.getPropertyValue('--omnigo-titlebar-height')) &&
        e.clientX>=parseFloat(root.getPropertyValue('--omnigo-titlebar-inset-left'))))return;
   const path=e.composedPath().filter(node=>node instanceof Element);
   if(!path.length || path.some(node=>node.matches(excluded)))return;
   const region=getComputedStyle(path[0]).getPropertyValue('--app-region').trim();
   if(region==='no-drag' || (region!=='drag' && !path.some(node=>node.hasAttribute('data-omnigo-drag'))))return;
   window.webkit.messageHandlers.omnigoTitleBar.postMessage(JSON.stringify({x:e.clientX,y:e.clientY}));
   e.preventDefault();
 },true);
})()`

type webTitleBar struct {
	window, web, controller, world, monitor objc.ID
	origin                                  string
	insets                                  webTitleInsets
	down                                    objc.ID
	pressed                                 time.Time
	position                                point
}

func newWebTitleBar(chrome *windowChrome, web, delegate objc.ID, origin string, drag bool) *webTitleBar {
	bar := &webTitleBar{window: chrome.window, web: web, origin: origin}
	bar.controller = web.Send(sel("configuration")).Send(sel("userContentController"))
	bar.insets = bar.measure(chrome.layout())
	defer bar.installScripts()
	if !drag {
		return bar
	}
	world := objc.ID(objc.GetClass("WKContentWorld"))
	if world == 0 {
		return bar
	}
	bar.world = world.Send(sel("defaultClientWorld"))
	if bar.world == 0 {
		return bar
	}
	bar.controller.Send(sel("addScriptMessageHandler:contentWorld:name:"), delegate, bar.world, stringID("omnigoTitleBar"))
	block := objc.NewBlock(func(_ objc.Block, event objc.ID) objc.ID {
		guard(func() { bar.observe(event) })
		return event
	})
	bar.monitor = objc.ID(objc.GetClass("NSEvent")).Send(sel("addLocalMonitorForEventsMatchingMask:handler:"), uint64(1<<1|1<<2), block)
	block.Release()
	return bar
}

// The shell creates a private controller and owns all its user scripts.
// Refresh the document-start values too, so a reload after a style change
// never sees the previous traffic-light positions in the first inline script.
func (b *webTitleBar) installScripts() {
	b.controller.Send(sel("removeAllUserScripts"))
	script := objc.ID(objc.GetClass("WKUserScript")).Send(sel("alloc")).Send(sel("initWithSource:injectionTime:forMainFrameOnly:"), stringID(b.insets.script()), int64(0), true)
	b.controller.Send(sel("addUserScript:"), script)
	script.Send(sel("release"))
	if b.world != 0 {
		script = objc.ID(objc.GetClass("WKUserScript")).Send(sel("alloc")).Send(sel("initWithSource:injectionTime:forMainFrameOnly:inContentWorld:"), stringID(webDragScript), int64(0), true, b.world)
		b.controller.Send(sel("addUserScript:"), script)
		script.Send(sel("release"))
	}
}

func (b *webTitleBar) measure(state TitleBarState) webTitleInsets {
	if state.TopInset <= 0 {
		return webTitleInsets{}
	}
	in := webTitleInsets{height: state.TopInset}
	frame := objc.Send[rect](b.window, sel("frame"))
	for i := range 3 {
		button := b.window.Send(sel("standardWindowButton:"), uint64(i))
		if button == 0 || button.Send(sel("isHidden")) != 0 {
			continue
		}
		r := objc.Send[rect](button, sel("convertRect:toView:"), objc.Send[rect](button, sel("bounds")), objc.ID(0))
		if in.left == 0 || r.P.X < in.controlsLeft {
			in.controlsLeft = max(0, r.P.X)
		}
		in.left = max(in.left, r.P.X+r.S.W)
		in.controlsBottom = max(in.controlsBottom, frame.S.H-r.P.Y)
	}
	return in
}

func (b *webTitleBar) update(state TitleBarState, force bool) {
	in := b.measure(state)
	if !force && in == b.insets {
		return
	}
	b.clear()
	if b.insets != in {
		b.insets = in
		b.installScripts()
	}
	b.web.Send(sel("evaluateJavaScript:completionHandler:"), stringID(in.script()), objc.ID(0))
}

func (b *webTitleBar) clear() {
	if b.down != 0 {
		b.down.Send(sel("release"))
		b.down = 0
	}
}

// Keep the original native down event only until mouse-up or one handoff.
// No web-provided coordinates are ever used to move the window.
func (b *webTitleBar) observe(event objc.ID) {
	b.clear()
	if event.Send(sel("type")) != 1 || event.Send(sel("window")) != b.window || event.Send(sel("clickCount")) != 1 || b.insets.height <= 0 {
		return
	}
	p := objc.Send[point](b.web, sel("convertPoint:fromView:"), objc.Send[point](event, sel("locationInWindow")), objc.ID(0))
	if b.web.Send(sel("isFlipped")) == 0 {
		p.Y = objc.Send[rect](b.web, sel("bounds")).S.H - p.Y
	}
	if !b.insets.draggable(p.X, p.Y) {
		return
	}
	b.position, b.pressed = p, time.Now()
	b.down = event.Send(sel("retain"))
}

func (b *webTitleBar) drag(message objc.ID) {
	if b.down == 0 || time.Since(b.pressed) > 500*time.Millisecond || message.Send(sel("webView")) != b.web || b.window.Send(sel("isKeyWindow")) == 0 || b.window.Send(sel("styleMask"))&(1<<14) != 0 {
		return
	}
	frame := message.Send(sel("frameInfo"))
	if frame.Send(sel("isMainFrame")) == 0 {
		return
	}
	address := objc.Send[string](frame.Send(sel("request")).Send(sel("URL")).Send(sel("absoluteString")), sel("UTF8String"))
	u, err := url.Parse(address)
	if err != nil || u.User != nil || u.Scheme+"://"+u.Host != b.origin {
		return
	}
	body := message.Send(sel("body"))
	if body.Send(sel("isKindOfClass:"), objc.GetClass("NSString")) == 0 || body.Send(sel("length")) > 128 {
		return
	}
	var pos struct{ X, Y float64 }
	if json.Unmarshal([]byte(objc.Send[string](body, sel("UTF8String"))), &pos) != nil || !b.insets.draggable(pos.X, pos.Y) ||
		math.Abs(pos.X-b.position.X) > 2 || math.Abs(pos.Y-b.position.Y) > 2 || objc.ID(objc.GetClass("NSEvent")).Send(sel("pressedMouseButtons"))&1 == 0 {
		return
	}
	event := b.down
	b.down = 0
	defer event.Send(sel("release"))
	b.window.Send(sel("performWindowDragWithEvent:"), event)
}

func (b *webTitleBar) close() {
	if b.monitor != 0 {
		objc.ID(objc.GetClass("NSEvent")).Send(sel("removeMonitor:"), b.monitor)
		b.monitor = 0
	}
	if b.world != 0 {
		b.controller.Send(sel("removeScriptMessageHandlerForName:contentWorld:"), stringID("omnigoTitleBar"), b.world)
		b.world = 0
	}
	b.clear()
}
