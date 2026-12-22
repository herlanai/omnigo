package mobilekit

import (
	"errors"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

type fakePage struct{ closes, shows, focuses int }

func (p *fakePage) place(_, _ ui.Rect, show bool) {
	if show {
		p.shows++
	}
}
func (p *fakePage) close() { p.closes++ }
func (p *fakePage) focus() { p.focuses++ }
func TestPageLifetime(t *testing.T) {
	saved := createPage
	defer func() { createPage = saved }()
	createPage = nil
	if _, err := NewPage(""); !errors.Is(err, ErrUnsupported) {
		t.Fatal(err)
	}
	created := 0
	var finish func(error)
	var driver fakePage
	createPage = func(_ string, done func(error)) (pageDriver, error) { created++; finish = done; return &driver, nil }
	if _, err := NewPage("bad\x00"); err == nil {
		t.Fatal("bad markup")
	}
	p, err := NewPage("test")
	if err != nil {
		t.Fatal(err)
	}
	rect := ui.Rect{W: 200, H: 100}
	p.Place(rect, rect, true, false)
	if created != 0 {
		t.Fatal("created for noninteractive view")
	}
	p.Place(rect, rect, true, true)
	p.Focus()
	p.Place(rect, rect, false, false)
	p.Place(rect, rect, true, true)
	finish(nil)
	p.Close()
	p.Close()
	p.Focus()
	if err := <-p.Loaded(); err != nil || created != 1 || driver.shows != 2 || driver.focuses != 1 || driver.closes != 1 {
		t.Fatal(err, created, driver)
	}
	p, _ = NewPage("other")
	p.Close()
	if !errors.Is(<-p.Loaded(), ErrClosed) {
		t.Fatal("no close event")
	}
}

func TestDeviceServices(t *testing.T) {
	old := share
	defer func() { share = old }()
	var sent string
	share = func(s string) error { sent = s; return nil }
	for _, bad := range []string{"", "invalid\x00text", "\xff"} {
		if ShareText(bad) == nil || sent != "" {
			t.Fatal("invalid request forwarded")
		}
	}
	if err := ShareText("测试 😀"); err != nil || sent != "测试 😀" {
		t.Fatal(sent, err)
	}
	if p := unpackPower(101 | 256 | 512); p.Level != 100 || !p.Charging || !p.LowPower {
		t.Fatal(p)
	}
	if unpackPower(0).Level != -1 {
		t.Fatal("unknown capacity reported as empty")
	}
}
