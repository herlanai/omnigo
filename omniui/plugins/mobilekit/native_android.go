//go:build android && cgo

package mobilekit

import (
	bridge "github.com/herlanai/omnigo/internal/mobilebridge"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"math"
)

func init() {
	power = func() (PowerState, error) { v, err := bridge.Power(); return unpackPower(v), err }
	keepScreen = func(enabled bool) error {
		var value int32
		if enabled {
			value = 1
		}
		return bridge.Dispatch("screen", 0, "", value)
	}
	share = func(text string) error { return bridge.Dispatch("share", 0, text) }
	createPage = func(text string, done func(error)) (pageDriver, error) {
		id := bridge.Listen(func(ev bridge.Event) { done(ev.Err) })
		if err := bridge.Dispatch("create", id, text); err != nil {
			bridge.Forget(id)
			return nil, err
		}
		return &androidPage{id: id}, nil
	}
	feedback = func() error { return bridge.Dispatch("feedback", 0, "") }
	copyText = func(text string) error { return bridge.Dispatch("copy", 0, text) }
}

type androidPage struct {
	id           int64
	bounds, clip ui.Rect
	visible      bool
}

func (p *androidPage) place(b, c ui.Rect, show bool) {
	if p.visible == show && (!show || (p.bounds == b && p.clip == c)) {
		return
	}
	p.visible, p.bounds, p.clip = show, b, c
	if !show {
		_ = bridge.Dispatch("hide", p.id, "")
		return
	}
	unit := func(x float64) int32 { return int32(math.Round(64 * x)) }
	_ = bridge.Dispatch("place", p.id, "", unit(b.X), unit(b.Y), unit(b.W), unit(b.H), unit(c.X-b.X), unit(c.Y-b.Y), unit(c.X+c.W-b.X), unit(c.Y+c.H-b.Y))
}
func (p *androidPage) focus() { _ = bridge.Dispatch("focus", p.id, "") }
func (p *androidPage) close() { bridge.Forget(p.id); _ = bridge.Dispatch("close", p.id, "") }
