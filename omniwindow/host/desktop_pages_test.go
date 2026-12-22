//go:build (windows || (linux && !android) || (darwin && !ios)) && (amd64 || arm64)

package host

import (
	"errors"
	"image"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniwindow/nativewindow"
)

type testPageDriver struct {
	p                                   *desktopPage
	opened, closed, placements, focused int
	frame                               image.Rectangle
	parts                               []image.Rectangle
	loaded                              string
	zoomed                              float64
	id                                  uint64
}

func (d *testPageDriver) open() error    { d.opened++; return nil }
func (d *testPageDriver) close()         { d.closed++ }
func (d *testPageDriver) zoom(v float64) { d.zoomed = v }
func (d *testPageDriver) place(r image.Rectangle, v []image.Rectangle) error {
	d.placements++
	d.frame, d.parts = r, v
	return nil
}
func (d *testPageDriver) command(op string) {
	if op == "focus" {
		d.focused++
	}
}
func (d *testPageDriver) evaluate(_ string, id uint64) error { d.id = id; return nil }
func (d *testPageDriver) load(text string, _ bool) error     { d.loaded = text; return nil }
func (d *testPageDriver) navigation() PageNavigation         { return PageNavigation{} }

func TestDesktopPageLifecycle(t *testing.T) {
	window, err := nativewindow.New(nativewindow.Options{})
	if err != nil {
		t.Fatal(err)
	}
	w := &softwareWindow{native: window, dpi: 120}
	if _, err := w.addPage(WebViewOptions{}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("missing backend: %v", err)
	}
	d := &testPageDriver{}
	w.pageDriver = func(p *desktopPage) desktopPageDriver { d.p = p; return d }
	for _, address := range []string{"file:///tmp/secret", "https://a:b@example.com", "/relative", "data:text/html,test", "javascript:alert(1)"} {
		if _, err := w.addPage(WebViewOptions{URL: address}); err == nil {
			t.Fatalf("accepted invalid URL %q", address)
		}
	}
	var state *ui.WebViewState
	var ready WebPage
	page, err := w.addPage(WebViewOptions{HTML: "inline", OnStateReady: func(s *ui.WebViewState) { state = s }, OnReady: func(p WebPage) { ready = p }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(page.Destroy)
	if ready != nil || d.opened != 1 || state == nil || state != page.State() {
		t.Fatal("unexpected asynchronous readiness order")
	}
	if err := page.LoadURL("https://example.com"); err != nil {
		t.Fatal(err)
	}
	page.SetZoom(1.25)
	page.SetZoom(4)
	if err := d.p.nativeReady(); err != nil {
		t.Fatal(err)
	}
	if ready != page || d.loaded != "https://example.com" || d.zoomed != 1.25 {
		t.Fatal("pre-ready navigation or zoom lost")
	}
	r := ui.Rect{X: 4, Y: 8, W: 80, H: 64}
	holes := []ui.Rect{{X: 4, Y: 8, W: 20, H: 64}}
	d.p.PlaceWithOverlays(r, r, true, holes)
	d.p.PlaceWithOverlays(r, r, true, holes)
	if d.placements != 1 || d.frame != image.Rect(5, 10, 105, 90) || len(d.parts) != 1 || d.parts[0] != image.Rect(25, 0, 100, 80) {
		t.Fatalf("incorrect child placement %+v", d)
	}
	page.Focus()
	holes[0] = r
	d.p.PlaceWithOverlays(r, r, true, holes)
	d.p.PlaceWithOverlays(r, r, true, holes)
	page.Focus()
	if d.placements != 2 || len(d.parts) != 0 || d.focused != 1 {
		t.Fatal("hidden page accepts focus or repeats placement")
	}
	calls, rejected := 0, 0
	page.Evaluate("one", func(v any, err error) {
		calls++
		if v != "one" || err != nil {
			t.Errorf("result %v %v", v, err)
		}
	})
	d.p.result(d.id, "\"one\"", nil)
	d.p.result(d.id, "\"late\"", nil)
	reject := func(v any, err error) {
		rejected++
		if err == nil || v != nil {
			t.Error("expected canceled evaluation")
		}
	}
	for i := 0; i < 129; i++ {
		page.Evaluate("two", reject)
	}
	if rejected != 1 || len(d.p.pending) != 128 {
		t.Fatal("pending call cap exceeded")
	}
	page.Destroy()
	page.Destroy()
	d.p.result(d.id, "\"late\"", nil)
	if len(w.pages) != 0 || d.closed != 1 || calls != 1 || rejected != 129 || len(d.p.pending) != 0 {
		t.Fatal("duplicate or missing callback on close")
	}
	if err := page.LoadURL("https://example.com"); err == nil {
		t.Fatal("closed controller still usable")
	}
}

func TestDesktopPageFailedCreationCleansUp(t *testing.T) {
	window, err := nativewindow.New(nativewindow.Options{})
	if err != nil {
		t.Fatal(err)
	}
	d := &testPageDriver{}
	w := &softwareWindow{native: window, pageDriver: func(p *desktopPage) desktopPageDriver { d.p = p; return d }}
	page, err := w.addPage(WebViewOptions{OnStateReady: func(*ui.WebViewState) { panic("broken app callback") }})
	if err == nil || page != nil || d.opened != 0 || d.closed != 1 || len(w.pages) != 0 {
		t.Fatal("partial creation leaked page")
	}
}
