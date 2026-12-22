package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/herlanai/omnigo/omniwindow"
	"github.com/herlanai/omnigo/omniwindow/host"
)

// The first inline script runs before DOMContentLoaded. Later style changes
// must propagate without an application-side CSS bridge or a page refresh.
const titlePage = `<!doctype html><meta charset="utf-8"><title>Title bar check</title>
<style>body{margin:0}header{height:var(--omnigo-titlebar-height);padding-left:var(--omnigo-titlebar-inset-left);--app-region:drag}button{--app-region:no-drag}</style>
<script>
const read=n=>parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--omnigo-titlebar-'+n));
const initial=read('height');
const initialLeft=read('controls-left');
async function expect(top) {
 for(let i=0;i<90;i++) {
  if(read('height')===top && parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--omnigo-safe-area-inset-top'))===top)return;
  await new Promise(requestAnimationFrame);
 }
 throw Error('height '+read('height')+' expected '+top);
}
async function change(style) {
 const result=await fetch('/change/'+style,{method:'POST'});
 if(!result.ok)throw Error(await result.text());
 const state=await result.json();
 await expect(state.topInset);
}
async function check() {
 if(window.webkit?.messageHandlers?.omnigoTitleBar)throw Error('exposed native drag handler');
 if(!(initial>0 && read('inset-left')>40 && read('controls-bottom')>0))throw Error('missing initial inset '+initial);
 if(location.search==='?reload'){
  if(Math.abs(initialLeft-18)>1)throw Error('stale initial metrics on reload '+initialLeft);
  await change('default');
  if(read('inset-left')!==0 || read('controls-bottom')!==0 || read('controls-left')!==0)throw Error('default chrome still inset');
  return 'ok';
 }
 const title=document.querySelector('header');
 if(!title.dispatchEvent(new MouseEvent('mousedown',{bubbles:true,cancelable:true,clientX:300,clientY:12,detail:1})))throw Error('synthetic drag accepted');
 await change('hidden');
 await change('hiddenInset');
 if(Math.abs(read('controls-left')-18)>1 || read('height')<=initial)throw Error('traffic light metrics '+read('controls-left')+', '+read('height'));
 location.replace('/?reload');
}
addEventListener('load',()=>check().catch(String).then(msg=>{if(msg)fetch('/done',{method:'POST',body:msg})}));
</script>
<header data-omnigo-drag>Title bar <button data-omnigo-no-drag>Button</button></header>`

func checkTitleBar() error {
	if runtime.GOOS != "darwin" {
		return errors.New("title bar probe requires macOS")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var controller atomic.Pointer[host.Controller]
	result := make(chan string, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, titlePage)
	})
	mux.HandleFunc("POST /change/{style}", func(w http.ResponseWriter, r *http.Request) {
		c := controller.Load()
		if c == nil {
			http.Error(w, "host unavailable", 503)
			return
		}
		request := host.TitleBarRequest{Style: omniwindow.TitleBarStyle(r.PathValue("style"))}
		if request.Style == omniwindow.TitleBarHiddenInset {
			request.TrafficLightPosition = &omniwindow.Point{X: 18, Y: 19}
		}
		state, err := c.SetTitleBar(r.Context(), request)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		json.NewEncoder(w).Encode(state)
	})
	mux.HandleFunc("POST /done", func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(io.LimitReader(r.Body, 2048))
		select {
		case result <- string(data):
			cancel()
		default:
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	err := host.Run(ctx, host.Options{
		Window:  omniwindow.WindowOptions{Title: "Title bar check", URL: server.URL, Width: 640, Height: 480, TitleBarStyle: omniwindow.TitleBarHiddenInset, WebTitleBarDrag: true},
		OnReady: func(c *host.Controller) { controller.Store(c) },
	})
	if err != nil {
		return err
	}
	select {
	case msg := <-result:
		if msg != "ok" {
			return errors.New(msg)
		}
	default:
		return fmt.Errorf("missing title bar probe result: %v", ctx.Err())
	}
	fmt.Println("PASS: WKWebView initial and live insets, traffic lights, reload, isolated handler and synthetic click rejection")
	return nil
}
