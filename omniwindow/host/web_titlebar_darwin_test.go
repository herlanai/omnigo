//go:build darwin && (amd64 || arm64)

package host

import (
	"math"
	"os/exec"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/herlanai/omnigo/omniwindow"
)

func TestTitleBarDragRules(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	const env = `
let send=0, listener;
const document={documentElement:{}};
const window={addEventListener:(event,fn)=>{listener=fn},webkit:{messageHandlers:{omnigoTitleBar:{postMessage:()=>send++}}}};
class Element {
 constructor(drag=false,exclude=false){this.drag=drag;this.exclude=exclude}
 matches(){return this.exclude}
 hasAttribute(){return this.drag}
}
let region='';
const getComputedStyle=()=>({getPropertyValue:key=>key==='--app-region'?region:key.endsWith('height')?'32px':'72px'});
`
	const checks = `
const drag=new Element(true);
const event={isTrusted:true,button:0,detail:1,clientX:112,clientY:13,composedPath:()=>[drag],preventDefault:()=>{}};
function check(expected,options={}) {
 send=0;
 listener({...event,...options});
 if(send!==expected)throw Error('unexpected handoff '+send+' '+JSON.stringify(options));
}
check(1);
for(const e of [{button:2},{isTrusted:false},{detail:2},{ctrlKey:true},{clientX:40},{clientY:98},{composedPath:()=>[new Element(false,true),drag]},{composedPath:()=>[new Element()]}])check(0,e);
region='no-drag';
check(0);
region='drag';
check(1,{composedPath:()=>[new Element()]});
`
	if out, err := exec.Command(node, "--input-type=module", "-e", env+webDragScript+checks).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
}

// Called only by the opt-in main-thread test dispatcher. This checks native
// event coordinates and lifetime without synthesizing a real system drag.
func checkWebTitleBar() {
	for _, name := range []string{"Cocoa", "WebKit"} {
		if _, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
			panic(err)
		}
	}
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer pool.Send(sel("drain"))
	objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication"))
	frame := rect{S: size{W: 600, H: 400}}
	window := objc.ID(objc.GetClass("NSWindow")).Send(sel("alloc")).Send(sel("initWithContentRect:styleMask:backing:defer:"), frame, uint64(1|2|4|8), uint64(2), false)
	window.Send(sel("setReleasedWhenClosed:"), false)
	defer window.Send(sel("release"))
	defer window.Send(sel("close"))
	config := objc.ID(objc.GetClass("WKWebViewConfiguration")).Send(sel("new"))
	defer config.Send(sel("release"))
	web := objc.ID(objc.GetClass("WKWebView")).Send(sel("alloc")).Send(sel("initWithFrame:configuration:"), frame, config)
	defer web.Send(sel("release"))
	window.Send(sel("setContentView:"), web)
	chrome := newWindowChrome(window)
	if _, err := chrome.apply(TitleBarRequest{Style: omniwindow.TitleBarHiddenInset}); err != nil {
		panic(err)
	}
	cls, err := objc.RegisterClass("OmniTitleBarProbeDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("userContentController:didReceiveScriptMessage:"), Fn: func(objc.ID, objc.SEL, objc.ID, objc.ID) {}},
	})
	if err != nil {
		panic(err)
	}
	delegate := objc.ID(cls).Send(sel("new"))
	defer delegate.Send(sel("release"))
	bar := newWebTitleBar(chrome, web, delegate, "https://example.org", true)
	defer bar.close()
	if bar.monitor == 0 || bar.world == 0 {
		panic("monitor or isolated world unavailable")
	}
	observe := func(kind uint64, x, y float64, clicks int64) {
		p := point{X: x, Y: y}
		if web.Send(sel("isFlipped")) == 0 {
			p.Y = objc.Send[rect](web, sel("bounds")).S.H - y
		}
		p = objc.Send[point](web, sel("convertPoint:toView:"), p, objc.ID(0))
		event := objc.ID(objc.GetClass("NSEvent")).Send(sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"), kind, p, uint64(0), float64(0), int64(window.Send(sel("windowNumber"))), objc.ID(0), int64(0), clicks, float32(1))
		bar.observe(event)
	}
	observe(1, 180, 14, 1)
	if bar.down == 0 || math.Abs(bar.position.Y-14) > 1 {
		panic("valid title bar press missed")
	}
	observe(2, 180, 14, 1)
	if bar.down != 0 {
		panic("mouse up retained press")
	}
	for _, p := range []point{{X: 10, Y: 14}, {X: 180, Y: 170}} {
		observe(1, p.X, p.Y, 1)
		if bar.down != 0 {
			panic("accepted controls or body")
		}
	}
	observe(1, 180, 14, 2)
	if bar.down != 0 {
		panic("accepted double-click")
	}
	observe(1, 180, 14, 1)
	bar.close()
	if bar.down != 0 || bar.monitor != 0 || bar.world != 0 {
		panic("stale title bar resources")
	}
}
