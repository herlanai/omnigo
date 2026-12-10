//go:build darwin && (arm64 || amd64)

package host

import (
	"fmt"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"path/filepath"
	"sync"
)

type previewRect struct{ X, Y, W, H float64 }

var quickLook struct {
	once     sync.Once
	err      error
	initView func(objc.ID, objc.SEL, previewRect, int) objc.ID
	setFrame func(objc.ID, objc.SEL, previewRect)
}

func initQuickLook() error {
	quickLook.once.Do(func() {
		_, quickLook.err = purego.Dlopen("/System/Library/Frameworks/Quartz.framework/Frameworks/QuickLookUI.framework/QuickLookUI", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if quickLook.err != nil {
			return
		}
		h, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			quickLook.err = err
			return
		}
		purego.RegisterLibFunc(&quickLook.initView, h, "objc_msgSend")
		purego.RegisterLibFunc(&quickLook.setFrame, h, "objc_msgSend")
		if objc.GetClass("QLPreviewView") == 0 {
			quickLook.err = fmt.Errorf("系统 Quick Look 预览不可用")
		}
	})
	return quickLook.err
}

// DocumentPreview owns a native Quick Look view. All methods require the UI thread.
type DocumentPreview struct {
	view, host objc.ID
	bounds     ui.Rect
	visible    bool
}

func NewDocumentPreview(window uintptr, path string) (*DocumentPreview, error) {
	if !OnUIThread() {
		return nil, fmt.Errorf("host: preview requires UI thread")
	}
	if window == 0 {
		return nil, fmt.Errorf("host: preview needs a live window")
	}
	if err := initQuickLook(); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	parent := objc.ID(window).Send(sel("contentView"))
	allocated := objc.ID(objc.GetClass("QLPreviewView")).Send(sel("alloc"))
	view := quickLook.initView(allocated, sel("initWithFrame:style:"), previewRect{0, 0, 1, 1}, 0)
	if view == 0 {
		return nil, fmt.Errorf("host: cannot create Quick Look view")
	}
	view.Send(sel("setHidden:"), true)
	view.Send(sel("setAutostarts:"), false)
	parent.Send(sel("addSubview:"), view)
	url := objc.ID(objc.GetClass("NSURL")).Send(sel("fileURLWithPath:"), stringID(abs))
	view.Send(sel("setPreviewItem:"), url)
	return &DocumentPreview{view: view, host: parent}, nil
}
func (p *DocumentPreview) Place(r ui.Rect) {
	if p.view == 0 {
		return
	}
	y := r.Y
	if p.host.Send(sel("isFlipped")) == 0 {
		y = objc.Send[rect](p.host, sel("bounds")).S.H - y - r.H
	}
	quickLook.setFrame(p.view, sel("setFrame:"), previewRect{r.X, y, r.W, r.H})
	p.bounds = r
	p.view.Send(sel("setHidden:"), false)
	p.visible = true
}
func (p *DocumentPreview) Hide() {
	if p.view != 0 {
		p.view.Send(sel("setHidden:"), true)
		p.visible = false
	}
}
func (p *DocumentPreview) Visible() bool { return p.visible && p.view != 0 }
func (p *DocumentPreview) Close() {
	if p.view != 0 {
		p.view.Send(sel("close"))
		p.view.Send(sel("removeFromSuperview"))
		p.view.Send(sel("release"))
		p.view = 0
		p.visible = false
	}
}
