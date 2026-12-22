//go:build darwin && (arm64 || amd64)

package host

import (
	"slices"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	ui "github.com/herlanai/omnigo/omniui/baseui"
)

type pagePlacement struct {
	bounds, clip ui.Rect
	parentHeight float64
	interactive  bool
	holes        []ui.Rect
}

// Accessed on the AppKit thread, including hit testing.
var pageContainers = map[objc.ID]*embeddedWeb{}
var newClipPath func() uintptr
var addClipRect func(uintptr, uintptr, rect)
var releaseClipPath func(uintptr)

var pageContainerClass = sync.OnceValues(func() (objc.Class, error) {
	for name, fn := range map[string]any{"CGPathCreateMutable": &newClipPath, "CGPathAddRect": &addClipRect, "CGPathRelease": &releaseClipPath} {
		addr, err := purego.Dlsym(purego.RTLD_DEFAULT, name)
		if err != nil {
			return 0, err
		}
		purego.RegisterFunc(fn, addr)
	}
	return objc.RegisterClass("OmniGoWebContainer", objc.GetClass("NSView"), nil, nil, []objc.MethodDef{{Cmd: sel("hitTest:"), Fn: func(id objc.ID, cmd objc.SEL, p point) objc.ID {
		w := pageContainers[id]
		if w == nil || !w.placement.interactive {
			return 0
		}
		for _, r := range w.placement.holes {
			if r.Contains(p.X, w.placement.parentHeight-p.Y) {
				return 0
			}
		}
		return id.SendSuper(cmd, p)
	}}})
})

func (w *embeddedWeb) yieldFocus() {
	window := w.parent.Send(sel("window"))
	first := window.Send(sel("firstResponder"))
	if first != 0 && objc.Send[bool](first, sel("isKindOfClass:"), objc.GetClass("NSView")) && objc.Send[bool](first, sel("isDescendantOf:"), w.web) {
		window.Send(sel("makeFirstResponder:"), w.parent)
	}
}
func (w *embeddedWeb) PlaceWithOverlays(bounds, clip ui.Rect, interactive bool, holes []ui.Rect) {
	if w.closed {
		return
	}
	height := objc.Send[rect](w.parent, sel("bounds")).S.H
	old := w.placement
	if old.bounds == bounds && old.clip == clip && old.parentHeight == height && old.interactive == interactive && slices.Equal(old.holes, holes) {
		return
	}
	if !interactive {
		w.yieldFocus()
	}
	w.placement = pagePlacement{bounds, clip, height, interactive, slices.Clone(holes)}
	w.container.Send(sel("setFrame:"), rect{P: point{X: clip.X, Y: height - clip.Y - clip.H}, S: size{W: clip.W, H: clip.H}})
	w.web.Send(sel("setFrame:"), rect{P: point{X: bounds.X - clip.X, Y: clip.Y + clip.H - bounds.Y - bounds.H}, S: size{W: bounds.W, H: bounds.H}})
	layer := w.container.Send(sel("layer"))
	var mask objc.ID
	if len(holes) != 0 {
		visible := visiblePageRects(clip, holes)
		if len(visible) == 0 {
			w.Place(bounds, clip, false, false)
			return
		}
		path := newClipPath()
		if path == 0 {
			w.Place(bounds, clip, false, false)
			return
		}
		defer releaseClipPath(path)
		for _, r := range visible {
			addClipRect(path, 0, rect{P: point{X: r.X - clip.X, Y: clip.Y + clip.H - r.Y - r.H}, S: size{W: r.W, H: r.H}})
		}
		mask = objc.ID(objc.GetClass("CAShapeLayer")).Send(sel("layer"))
		if mask == 0 {
			w.Place(bounds, clip, false, false)
			return
		}
		mask.Send(sel("setFrame:"), rect{S: size{W: clip.W, H: clip.H}})
		mask.Send(sel("setPath:"), path)
	}
	layer.Send(sel("setMask:"), mask)
	w.container.Send(sel("setHidden:"), false)
}
