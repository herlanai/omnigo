//go:build darwin && (arm64 || amd64)

package host

import (
	"context"
	"fmt"
	"github.com/ebitengine/purego/objc"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"math"
	"time"
)

// CheckInitialWindowButtons checks initial and child windows before any repaint.
func CheckInitialWindowButtons() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	result := make(chan error, 1)
	closed := 0
	err := Run(ctx, Options{InitialWindow: "initial-controls", CreateWindow: func(id string, dark bool, svc WindowServices) (ContentWindowOptions, error) {
		return ContentWindowOptions{Title: id, Width: 640, Height: 420, TitleBarHidden: func() bool { return true }, WindowButtons: &WindowButtonLayout{Left: 12, Top: 11}, View: func() *ui.Element { return ui.Column("empty") }, CanClose: func() bool { closed++; return false }}, nil
	}, OnReady: func(h *Controller) {
		go func() {
			defer cancel()
			result <- h.callUI(ctx, func() error {
				check := func(w *window, stage string) error {
					bounds := objc.Send[rect](w.view, sel("bounds"))
					for i := range 3 {
						b := w.native.Send(sel("standardWindowButton:"), uint64(i))
						r := objc.Send[rect](b, sel("frame"))
						if b.Send(sel("superview")) != w.view || b.Send(sel("isHidden")) != 0 || math.Abs(r.P.X-(12+float64(i)*22)) > .5 || math.Abs(bounds.S.H-r.P.Y-r.S.H-11) > .5 {
							return fmt.Errorf("%s button%d frame=%+v bounds=%+v parent=%x view=%x", stage, i, r, bounds, b.Send(sel("superview")), w.view)
						}
					}
					return nil
				}
				w := byName["initial-controls/false"]
				if e := check(w, "initial before repaint"); e != nil {
					return e
				}
				if e := h.open("child-controls", false); e != nil {
					return e
				}
				child := byName["child-controls/false"]
				if e := check(child, "child before repaint"); e != nil {
					return e
				}
				// Simulate the titlebar restoring its own coordinates *after*
				// canvas layout. A native update must correct this even when
				// neither the surface nor the window dimensions change.
				for i := range 3 {
					button := child.native.Send(sel("standardWindowButton:"), uint64(i))
					button.Send(sel("setFrameOrigin:"), point{X: 9 + float64(i)*20, Y: 6})
				}
				child.native.Send(sel("update"))
				if e := check(child, "child after native update"); e != nil {
					return e
				}
				if e := check(w, "parent after child update"); e != nil {
					return e
				}
				child.native.Send(sel("setContentSize:"), size{W: 800, H: 500})
				if e := check(child, "child resize"); e != nil {
					return e
				}
				button := child.native.Send(sel("standardWindowButton:"), uint64(0))
				r := objc.Send[rect](button, sel("frame"))
				p := point{X: r.P.X + r.S.W/2, Y: r.P.Y + r.S.H/2}
				// A native hit test must route to the actual system close control.
				hit := child.view.Send(sel("hitTest:"), p)
				if hit != button {
					return fmt.Errorf("close control is not hittable: %x != %x", hit, button)
				}
				button.Send(sel("performClick:"), objc.ID(0))
				if closed != 1 {
					return fmt.Errorf("native close action count=%d", closed)
				}
				return check(w, "parent after child close action")
			})
		}()
	}})
	if err != nil {
		return err
	}
	select {
	case e := <-result:
		return e
	default:
		return fmt.Errorf("probe timeout")
	}
}
