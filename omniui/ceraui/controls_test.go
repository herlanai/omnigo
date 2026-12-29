package ceraui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func controlSurface(t *testing.T, theme Theme) *ui.Surface {
	t.Helper()
	s, err := ui.NewSurface(600, 670, theme.Base())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}
func showControls(t *testing.T, s *ui.Surface, controls ...*ui.Element) {
	t.Helper()
	if err := s.Mount(ui.Column("root", controls...).Padding(28).Gap(16)); err != nil {
		t.Fatal(err)
	}
}
func controlBounds(t *testing.T, s *ui.Surface, id string) ui.Rect {
	t.Helper()
	r, ok := s.Bounds(id)
	if !ok || r.W <= 0 || r.H <= 0 {
		t.Fatal("missing bounds", id, r)
	}
	return r
}
func pointer(t *testing.T, s *ui.Surface, id, kind string, dx float64) {
	t.Helper()
	r := controlBounds(t, s, id)
	if err := s.Pointer(ui.PointerEvent{Kind: kind, X: r.X + r.W/2 + dx, Y: r.Y + r.H/2}); err != nil {
		t.Fatal(err)
	}
}
func pressControl(t *testing.T, s *ui.Surface, id string) {
	t.Helper()
	pointer(t, s, id, "down", 0)
	pointer(t, s, id, "up", 0)
}
func TestCeramicMaterialsAndRating(t *testing.T) {
	for _, dark := range []bool{false, true} {
		seen := map[color.NRGBA]bool{}
		for _, glaze := range []Glaze{Ivory, Celadon, Mist, Rose, Lilac} {
			theme := CeraProvider(dark, glaze, Raised)
			colors := theme.Palette()
			if seen[colors.Porcelain] || theme.Base().Background != colors.Page {
				t.Fatal("invalid glaze", glaze)
			}
			seen[colors.Porcelain] = true
			s := controlSurface(t, theme)
			depth := []*ui.Element{}
			for _, f := range []Finish{Raised, Inset, Flat} {
				local := theme
				local.Finish = f
				depth = append(depth, local.Surface(string(f)).Width(160).Height(96))
			}
			showControls(t, s, ui.Row("panels", depth...).Gap(18), ui.Row("rating-row", theme.Rating("score", "Score", 4, 5, nil)))
			for _, scale := range []float64{1, 1.25, 2} {
				img, err := s.RenderScaled(scale, nil)
				if err != nil {
					t.Fatal(err)
				}
				sample := func(id string, v float64) color.NRGBA {
					r := controlBounds(t, s, id)
					return color.NRGBAModel.Convert(img.At(int((r.X+r.W*.5)*scale), int((r.Y+r.H*v)*scale))).(color.NRGBA)
				}
				if sample("flat", .5) != colors.Page || sample("raised", .1).R <= sample("raised", .9).R || sample("inset", .1).R >= sample("inset", .9).R {
					t.Fatalf("invalid gradient %v %.2f", theme, scale)
				}
				if sample("score/4", .5) != colors.Accent || sample("score/5", .5) == colors.Accent {
					t.Fatalf("missing rating fill %v %.2f", theme, scale)
				}
			}
		}
	}
}

func TestCeraChoicesAndFocus(t *testing.T) {
	theme := Theme{}
	s := controlSurface(t, theme)
	items := []Choice{{Value: "a", Label: "One"}, {Value: "b", Label: "Two", Disabled: true}, {Value: "c", Label: "Three"}}
	current := "a"
	calls := 0
	build := func() {
		showControls(t, s, theme.SegmentedControl("m", items, current, func(v string) { current = v; calls++ }).Width(276),
			theme.Button("save", "Save", func() { calls++ }, ButtonOptions{Loading: true}), theme.Toggle("locked", "Read only", false, func(bool) { calls++ }).ReadOnly(true))
	}
	build()
	if !s.Focus("m/a") {
		t.Fatal("initial focus")
	}
	if err := s.Key(ui.KeyEvent{Key: "Right"}); err != nil {
		t.Fatal(err)
	}
	build()
	if current != "c" || calls != 1 || s.Focused() != "m/c" {
		t.Fatal("did not skip disabled item", current, s.Focused())
	}
	if err := s.Advance(time.Second); err != nil {
		t.Fatal(err)
	}
	pressControl(t, s, "m/b")
	pressControl(t, s, "locked")
	pressControl(t, s, "save")
	if calls != 1 {
		t.Fatal("inactive control invoked callback")
	}
	pressControl(t, s, "m/a")
	if calls != 2 || current != "a" {
		t.Fatal("pointer activation failed")
	}
}

func TestSwitchDragAcrossRemountAndCancel(t *testing.T) {
	theme := Theme{}
	s := controlSurface(t, theme)
	on := false
	calls := 0
	show := func() { showControls(t, s, theme.Switch("toggle", "", on, func(v bool) { on = v; calls++ })) }
	show()
	if r := controlBounds(t, s, "toggle"); r.W != 44 || r.H != 25 {
		t.Fatal(r)
	}
	pointer(t, s, "toggle", "down", -10)
	show()
	pointer(t, s, "toggle", "move", 26)
	show()
	pointer(t, s, "toggle", "cancel", 26)
	if on || calls != 0 {
		t.Fatal("cancel committed")
	}
	pointer(t, s, "toggle", "down", -10)
	pointer(t, s, "toggle", "move", 10)
	pointer(t, s, "toggle", "move", -8)
	pointer(t, s, "toggle", "up", -8)
	if on || calls != 0 {
		t.Fatal("drag back committed")
	}
	pointer(t, s, "toggle", "down", -10)
	pointer(t, s, "toggle", "move", 26)
	show()
	pointer(t, s, "toggle", "up", 26)
	if !on || calls != 1 {
		t.Fatal("drag outside did not commit")
	}
	show()
	pressControl(t, s, "toggle")
	if on || calls != 2 {
		t.Fatal("click after drag failed")
	}
}

func TestDockActionAndKeyboard(t *testing.T) {
	theme := Theme{}
	s := controlSurface(t, theme)
	current := "a"
	adds := 0
	items := []ActionDockItem{{Value: "a", Label: "First"}, {Value: "b", Label: "Second", Badge: 105}, {Value: "c", Label: "Third"}}
	build := func() {
		showControls(t, s, theme.ActionDock("dock", items, ActionDockOptions{Value: current, OnChange: func(v string) { current = v }, OnAction: func() { adds++ }}))
	}
	build()
	pressControl(t, s, "dock/action")
	if adds != 1 || current != "a" {
		t.Fatal(adds, current)
	}
	if !s.Focus("dock/item/a") {
		t.Fatal("focus")
	}
	_ = s.Key(ui.KeyEvent{Key: "Right"})
	build()
	if current != "a" || s.Focused() != "dock/item/b" {
		t.Fatal("focus changed selection")
	}
	_ = s.Key(ui.KeyEvent{Key: "Enter"})
	if current != "b" {
		t.Fatal("activation failed")
	}
}

func TestUploadLifecycleAndStaleRequests(t *testing.T) {
	var state UploadState
	var req *UploadRequest
	started, completed, failed, browsed := 0, 0, 0, 0
	o := UploadOptions{MaxBytes: 1200, OnUpload: func(_ UploadFile, r *UploadRequest) { req = r; started++ }, OnComplete: func(UploadFile) { completed++ }, OnError: func(error) { failed++ }, OnBrowse: func() { browsed++ }}
	file := UploadFile{Name: "test.MOV", Size: 1200, Type: "video/quicktime"}
	for _, invalid := range [][]UploadFile{{file, file}, {{Name: "x.mp4"}}, {{Name: "x.mp4", Size: 1201}}, {{Name: "x.png", Size: 1}}, {{Name: "x.mov", Type: "text/plain", Size: 12}}} {
		if state.Select(o, invalid...) || state.Issue(o) == "" {
			t.Fatal("accepted invalid selection", invalid)
		}
	}
	state.Start(o)
	if !state.Select(o, file) || browsed != 1 {
		t.Fatal("browse and select")
	}
	state.Start(o)
	state.Start(o)
	if !state.Busy() || started != 1 || state.Select(o, file) {
		t.Fatal("did not lock busy state")
	}
	req.Progress(42, 3)
	req.Progress(math.NaN(), 0)
	if state.Progress() != 42 {
		t.Fatal("invalid progress")
	}
	old := req
	state.Clear(o)
	if old.Context.Err() == nil {
		t.Fatal("upload not cancelled")
	}
	state.Select(o, file)
	state.Start(o)
	old.Progress(90, 1)
	old.Finish(nil)
	if state.Progress() != 0 || !state.Busy() || completed != 0 {
		t.Fatal("stale completion")
	}
	req.Finish(errors.New("network"))
	if state.Issue(o) == "" || failed != 1 || state.Busy() {
		t.Fatal("failure must allow retry")
	}
	state.Start(o)
	req.Progress(120, 0)
	req.Finish(nil)
	req.Finish(nil)
	if completed != 1 || !state.Done() || state.Progress() != 100 {
		t.Fatal("completion")
	}
	state.Start(o)
	if _, ok := state.File(); ok {
		t.Fatal("done reset")
	}
}

func TestUploadPanelPointerAndCompactGeometry(t *testing.T) {
	theme := Theme{}
	s := controlSurface(t, theme)
	var state UploadState
	var request *UploadRequest
	o := UploadOptions{Width: 320, OnUpload: func(_ UploadFile, r *UploadRequest) { request = r }}
	o.OnBrowse = func() { state.Select(o, UploadFile{Name: "one.mp4", Size: 35000}) }
	show := func() {
		showControls(t, s, theme.UploadPanel("upload", &state, o))
		if _, err := s.Render(); err != nil {
			t.Fatal(err)
		}
	}
	show()
	if controlBounds(t, s, "upload").W != 320 {
		t.Fatal("compact panel")
	}
	pressControl(t, s, "upload/browse")
	show()
	pressControl(t, s, "upload/run")
	show()
	if request == nil || !state.Busy() {
		t.Fatal("no upload")
	}
	request.Progress(32, 3)
	show()
	pressControl(t, s, "upload/tray/remove")
	show()
	if state.Busy() || request.Context.Err() == nil {
		t.Fatal("remove did not cancel")
	}
}

func dialogBackdropScene(t testing.TB, w, h int) *ui.Surface {
	t.Helper()
	theme := Theme{}
	s, err := ui.NewSurface(w, h, theme.Base())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	background := ui.Canvas("behind", "", func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, color.NRGBA{A: 255}, 0)
		r.W = 30
		p.Fill(r, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, 0)
	}).Width(560).Height(600)
	if err := s.Mount(ui.Column("root", background, theme.Dialog("dialog", "Dialog", true, func() {})).Padding(28).Gap(16)); err != nil {
		t.Fatal(err)
	}
	if err := s.Advance(time.Second); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDialogFiltersBackdropBeforePanel(t *testing.T) {
	for _, size := range []image.Point{{600, 670}, {1280, 720}, {3000, 1500}, {4097, 401}, {8193, 401}} {
		t.Run(fmt.Sprintf("%dx%d", size.X, size.Y), func(t *testing.T) {
			im, err := dialogBackdropScene(t, size.X, size.Y).Render()
			if err != nil {
				t.Fatal(err)
			}
			// The sharp edge at x=58 must become a continuous ramp. Check
			// the dimmer, edge softness and far side at all sampling steps.
			left, before, after, right := im.RGBAAt(38, 120).R, im.RGBAAt(57, 120).R, im.RGBAAt(58, 120).R, im.RGBAAt(95, 120).R
			if left != 136 || before <= after || before > 84 || after < 52 || right != 0 {
				t.Fatal(left, before, after, right)
			}
		})
	}
}

func BenchmarkDialogBackdrop(b *testing.B) {
	for _, size := range []image.Point{{1280, 720}, {3000, 1500}} {
		b.Run(fmt.Sprintf("%dx%d", size.X, size.Y), func(b *testing.B) {
			s := dialogBackdropScene(b, size.X, size.Y)
			out := image.NewRGBA(image.Rectangle{Max: size})
			b.ReportAllocs()
			for b.Loop() {
				if err := s.RenderScaledInto(out, 1, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
