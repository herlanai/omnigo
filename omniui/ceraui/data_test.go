package ceraui

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"slices"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

type dataScene struct {
	*ui.Surface
	t *testing.T
}

func dataTest(t *testing.T, theme Theme) dataScene {
	t.Helper()
	base := theme.Base()
	base.ReduceMotion = true
	s, err := ui.NewSurface(560, 460, base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return dataScene{s, t}
}
func (s dataScene) check(err error) {
	s.t.Helper()
	if err != nil {
		s.t.Fatal(err)
	}
}
func (s dataScene) mount(e ...*ui.Element) {
	s.t.Helper()
	s.check(s.Mount(ui.Column("root", e...).Padding(20)))
}
func (s dataScene) render() *image.RGBA {
	s.t.Helper()
	img, err := s.Render()
	s.check(err)
	return img
}
func (s dataScene) box(id string) ui.Rect {
	s.t.Helper()
	b, ok := s.Bounds(id)
	if !ok {
		s.t.Fatalf("missing geometry for %s", id)
	}
	return b
}
func (s dataScene) point(id, kind string, x, y float64) {
	s.t.Helper()
	b := s.box(id)
	s.check(s.Pointer(ui.PointerEvent{Kind: kind, X: b.X + x*b.W, Y: b.Y + y*b.H}))
}
func (s dataScene) click(id string) {
	s.t.Helper()
	s.point(id, "down", .5, .5)
	s.point(id, "up", .5, .5)
}
func (s dataScene) key(k string) { s.t.Helper(); s.check(s.Key(ui.KeyEvent{Key: k})) }

func TestCeraChartInspectionAndLegend(t *testing.T) {
	theme := Theme{Glaze: Celadon}
	s := dataTest(t, theme)
	state := &ChartState{}
	names := []string{"Mon", "Tue", "Wed"}
	data := []ChartSeries{{Label: "A", Values: []float64{2, 5, 1}}, {Label: "B", Values: []float64{3, -1, 1}}}
	view := func() *ui.Element {
		return theme.AreaChart("plot", state, names, data, ChartOptions{Title: "Visitors"})
	}
	s.mount(view())
	original := s.render()
	names[0] = "Changed"
	data[0].Values[0] = 9
	if !bytes.Equal(original.Pix, s.render().Pix) {
		t.Fatal("mounted series retained caller slices")
	}
	s.point("plot/plot", "move", .95, .3)
	if state.Cursor != 3 {
		t.Fatalf("pointer %d", state.Cursor)
	}
	if bytes.Equal(original.Pix, s.render().Pix) {
		t.Fatal("cursor did not draw a detail panel")
	}
	s.check(s.Pointer(ui.PointerEvent{Kind: "leave"}))
	if state.Cursor != 0 {
		t.Fatal("leave must clear inspection")
	}
	s.Focus("plot/plot")
	s.key("End")
	s.key("Left")
	if state.Cursor != 2 {
		t.Fatal(state.Cursor)
	}
	s.mount(view())
	node, ok := s.AccessibilityByID("plot/plot")
	if !ok || node.Value != "2" || node.Maximum != 3 || node.Description != "Tue, A 5, B -1" {
		t.Fatalf("inspection is not accessible: %+v", node)
	}
	s.key("Escape")
	if state.Cursor != 0 {
		t.Fatal("escape")
	}
	s.click("plot/legend/0")
	s.mount(view())
	s.click("plot/legend/1")
	if !state.Hidden[0] || state.Hidden[1] {
		t.Fatal("last visible series toggled")
	}
	s.mount(view().ReadOnly(true))
	s.point("plot/plot", "move", .7, .2)
	s.click("plot/legend/0")
	if state.Cursor != 0 || !state.Hidden[0] {
		t.Fatal("read-only chart changed")
	}
	s.mount(theme.RadarChart("plot", state, names[:2], data, ChartOptions{}))
	if s.Focus("plot/plot") {
		t.Fatal("empty plot accepted focus")
	}
}

func TestCeraChartBoundsAndThemes(t *testing.T) {
	for _, theme := range []Theme{{}, {Dark: true, Glaze: Mist}} {
		s := dataTest(t, theme)
		o := ChartOptions{Title: "Extreme", Height: 128, Stacked: true}
		names := []string{"A", "B", "C"}
		data := []ChartSeries{{Values: []float64{math.Inf(1), -math.MaxFloat64, math.MaxFloat64}}, {Values: []float64{math.NaN(), -.2}}}
		rows := []ChartSlice{{Label: "A", Value: 20}, {Label: "B", Value: 80}}
		state := &ChartState{}
		for _, view := range []*ui.Element{
			theme.LineChart("id", state, names, data, o),
			theme.BarChart("id", state, names, data, o),
			theme.RadarChart("id", state, names, data, o),
			theme.RadialChart("id", state, rows, o),
			theme.PieChart("id", state, rows, o),
			theme.Sparkline("id", state, data[0].Values, names, o),
		} {
			s.mount(view.Width(255))
			img, err := s.RenderScaled(1.25, nil)
			s.check(err)
			if img.Bounds().Dx() != 700 {
				t.Fatal("invalid scale")
			}
			s.click("id/plot")
			if state.Cursor <= 0 {
				t.Fatal("plot failed hit test")
			}
			s.render()
			s.key("Escape")
		}
	}
}

func TestCeraDialDragCancellationAndLevelGrid(t *testing.T) {
	theme := Theme{}
	s := dataTest(t, theme)
	state := &ScaleState{Value: 40}
	o := ScaleOptions{Step: 10, Max: 99}
	view := func() *ui.Element { return theme.Dial("dial", "Volume", state, o) }
	s.mount(view())
	s.point("dial", "down", .5, .5)
	s.point("dial", "move", .5, .15)
	if state.Value != 70 {
		t.Fatal(state.Value)
	}
	s.mount(view())
	s.point("dial", "cancel", .5, .5)
	if state.Value != 40 {
		t.Fatalf("drag cancel %g", state.Value)
	}
	s.point("dial", "down", .9, .5)
	s.point("dial", "up", .9, .5)
	if state.Value != 80 {
		t.Fatalf("absolute drag %g", state.Value)
	}
	s.mount(view())
	s.key("End")
	if state.Value != 90 {
		t.Fatalf("off-grid maximum %g", state.Value)
	}
	s.mount(view().Disabled(true))
	s.click("dial")
	if state.Value != 90 {
		t.Fatal("disabled dial changed")
	}
	state.Value = .3
	level := func() *ui.Element {
		return theme.LevelSlider("level", "Level", state, ScaleOptions{Min: 0, Max: 1, Step: .1})
	}
	s.mount(level())
	s.click("level/increase")
	if state.Value != .4 {
		t.Fatalf("rounding error %0.17g", state.Value)
	}
	s.mount(level().ReadOnly(true))
	s.click("level/increase")
	if state.Value != .4 {
		t.Fatal("read-only increment")
	}
}

func TestCeraTimePickerAndCountdownDeadlines(t *testing.T) {
	theme := Theme{}
	s := dataTest(t, theme)
	pick := &TimePickerState{Value: "23:59"}
	view := func() *ui.Element { return theme.TimePicker("time", "Clock", pick, nil) }
	s.mount(view())
	s.click("time/hour/up")
	if pick.Value != "00:59" {
		t.Fatal(pick.Value)
	}
	s.mount(view())
	s.Focus("time/minute")
	s.key("Up")
	if pick.Value != "00:00" {
		t.Fatal(pick.Value)
	}
	s.mount(view())
	s.check(s.TextInput("4"))
	s.mount(view())
	s.check(s.TextInput("2"))
	if pick.Value != "00:42" {
		t.Fatal(pick.Value)
	}
	s.check(s.Paste("66"))
	if pick.Value != "00:42" {
		t.Fatal("invalid minute")
	}
	done := 0
	c := &CountdownState{Seconds: 4, OnComplete: func() { done++ }}
	timer := func() *ui.Element { return theme.Countdown("timer", "Countdown", c) }
	s.mount(timer())
	s.check(s.Advance(50 * time.Second))
	s.click("timer/play")
	if wait, ok := s.NextWakeup(); !ok || wait != time.Second {
		t.Fatalf("deadline %v %v", wait, ok)
	}
	s.check(s.Advance(51250 * time.Millisecond))
	if c.Remaining() != 2750*time.Millisecond {
		t.Fatal(c.Remaining())
	}
	s.mount(timer())
	s.click("timer/play")
	s.check(s.Advance(70 * time.Second))
	if c.Remaining() != 2750*time.Millisecond || c.Running() {
		t.Fatal("pause drift")
	}
	s.mount(timer())
	s.click("timer/play")
	if delay, _ := s.NextWakeup(); delay != 750*time.Millisecond {
		t.Fatal(delay)
	}
	s.check(s.Advance(74 * time.Second))
	s.check(s.Advance(77 * time.Second))
	if c.Running() || c.Remaining() != 0 || done != 1 {
		t.Fatalf("timer ended %v %d", c, done)
	}
	s.mount(timer())
	s.click("timer/play")
	s.mount(ui.Text("idle", "Idle"))
	if c.Running() {
		t.Fatal("unmounted countdown active")
	}
	if _, ok := s.NextWakeup(); ok {
		t.Fatal("unmounted countdown requested a timer")
	}
}

func TestCeraTreeKeyboardAndSplitter(t *testing.T) {
	theme := Theme{}
	s := dataTest(t, theme)
	tree := &TreeState{Value: "root"}
	view := func() *ui.Element {
		return theme.Tree("archive", "Files", tree, []TreeItem{
			{ID: "root", Label: "Folder", Children: []TreeItem{{ID: "clip", Label: "Clip"}}},
			{ID: "audio", Label: "Audio"},
		})
	}
	s.mount(view())
	s.key("Tab")
	if s.Focused() != "archive/item/root" {
		t.Fatal(s.Focused())
	}
	s.key("Right")
	s.mount(view())
	s.key("Right")
	s.mount(view())
	if s.Focused() != "archive/item/clip" {
		t.Fatalf("child focus %q", s.Focused())
	}
	s.key("Space")
	if tree.Value != "clip" || !tree.Expanded["root"] {
		t.Fatal(tree)
	}
	s.key("Left")
	s.mount(view())
	s.key("Left")
	s.mount(view())
	if _, ok := s.Bounds("archive/item/clip"); ok {
		t.Fatal("collapsed child mounted")
	}
	s.key("a")
	s.mount(view())
	if s.Focused() != "archive/item/audio" {
		t.Fatalf("typeahead %s", s.Focused())
	}
	split := &SplitterState{Default: 45, Min: 25, Max: 75}
	panes := func() *ui.Element {
		return theme.Splitter("split", "Resize", split, ui.Text("a", "A"), ui.Text("b", "B"))
	}
	s.mount(panes())
	s.render()
	s.point("split/divider", "down", .5, .5)
	s.point("split/divider", "move", 15, .5)
	if split.Value != 75 {
		t.Fatal(split.Value)
	}
	s.mount(panes())
	s.point("split/divider", "cancel", .5, .5)
	if split.Value != 45 {
		t.Fatal("cancel did not restore initial split")
	}
	s.key("Home")
	s.check(s.Key(ui.KeyEvent{Key: "Right", Shift: true}))
	if split.Value != 35 {
		t.Fatal(split.Value)
	}
	s.key("Enter")
	if split.Value != 45 {
		t.Fatal("reset")
	}
}

func TestCeraDataTableStableNumericOrdering(t *testing.T) {
	theme := Theme{}
	s := dataTest(t, theme)
	data := []map[string]string{{"name": "p11", "count": "10"}, {"name": "p2", "count": "2"}, {"name": "p1", "count": "2"}}
	state := &DataTableState{}
	view := func() *ui.Element {
		return theme.DataTable("stats", "Stats", state, []DataColumn{{Key: "name", Label: "Name"}, {Key: "count", Label: "Count", Numeric: true}}, data)
	}
	first := func() string {
		item, _ := s.AccessibilityByID("stats/row/0/0/value")
		return item.Value
	}
	s.mount(view())
	s.click("stats/head/1")
	s.mount(view())
	if first() != "p2" {
		t.Fatalf("numeric stable %s", first())
	}
	s.click("stats/head/1")
	s.mount(view())
	if first() != "p11" {
		t.Fatal("descending")
	}
	s.click("stats/head/0")
	s.mount(view())
	if first() != "p1" || data[0]["name"] != "p11" {
		t.Fatal("source mutated or natural ordering lost")
	}
}

func TestCeraMediaPlaybackSeekRateAndPCM(t *testing.T) {
	theme := Theme{}
	s := dataTest(t, theme)
	m := &MediaState{}
	src := make([]float32, 8000*2*12)
	for i := range src {
		src[i] = .5
	}
	pcm := m.StereoPCM(src, 8000)
	clear(src)
	out := make([]float32, 256)
	silent := func() bool { pcm(out); return !slices.ContainsFunc(out, func(v float32) bool { return v != 0 }) }
	view := func() *ui.Element {
		return theme.AudioPlayer("audio", m, AudioOptions{Title: "Test", Waveform: []float64{0, .5, 1}})
	}
	s.mount(view())
	s.check(s.Advance(0))
	if !silent() {
		t.Fatal("played without activation")
	}
	s.click("audio/play")
	if silent() || out[0] != .5 {
		t.Fatal("lost sample ownership")
	}
	s.check(s.Advance(time.Second))
	if m.Position != time.Second {
		t.Fatal(m.Position)
	}
	s.mount(view())
	s.click("audio/mute")
	if !silent() {
		t.Fatal("mute")
	}
	s.mount(view())
	s.click("audio/speed")
	s.mount(view())
	s.click("audio/rate/4")
	if m.Speed != 2 || m.choosing {
		t.Fatal("speed selection")
	}
	s.mount(view())
	s.check(s.Advance(2 * time.Second))
	if m.Position != 3*time.Second {
		t.Fatal(m.Position)
	}
	s.Focus("audio/seek")
	s.key("Right")
	if m.Position != 8*time.Second {
		t.Fatal("seek key")
	}
	s.click("audio/repeat")
	s.check(s.Advance(5 * time.Second))
	if m.Position != 2*time.Second {
		t.Fatal("loop", m.Position)
	}
	s.mount(view())
	s.click("audio/mute")
	if silent() {
		t.Fatal("unmute")
	}
	s.mount(ui.Text("gone", "Closed"))
	if !silent() || m.Playing {
		t.Fatal("unmounted output still active")
	}
}

func TestCeraVideoRenderingAndCompletion(t *testing.T) {
	theme := Theme{}
	s := dataTest(t, theme)
	done := 0
	m := &MediaState{Duration: 2 * time.Second, OnEnded: func() { done++ }}
	red, blue := image.NewRGBA(image.Rect(0, 0, 16, 9)), image.NewRGBA(image.Rect(0, 0, 16, 9))
	for y := range 9 {
		for x := range 16 {
			red.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
			blue.SetRGBA(x, y, color.RGBA{B: 255, A: 255})
		}
	}
	view := func() *ui.Element {
		return theme.VideoPlayer("video", m, VideoOptions{Title: "Test", FrameAt: func(at time.Duration) image.Image {
			if at < time.Second {
				return red
			}
			return blue
		}})
	}
	s.mount(view())
	s.click("video/play")
	s.mount(view())
	before := s.render().RGBAAt(100, 100)
	s.check(s.Advance(time.Second))
	after := s.render().RGBAAt(100, 100)
	if before.R != 255 || after.B != 255 {
		t.Fatal(before, after)
	}
	s.check(s.Advance(2 * time.Second))
	s.check(s.Advance(3 * time.Second))
	if m.Playing || done != 1 {
		t.Fatal("end")
	}
}
