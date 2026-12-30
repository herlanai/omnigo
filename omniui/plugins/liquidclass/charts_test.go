package liquidclass

import (
	"bytes"
	"math"
	"strings"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func dataSurface(t *testing.T, dark bool) *ui.Surface {
	t.Helper()
	s, err := ui.NewSurface(420, 410, Theme(dark))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func mountData(t *testing.T, s *ui.Surface, e *ui.Element) {
	t.Helper()
	if err := s.Mount(ui.Column("root", e).Padding(10)); err != nil {
		t.Fatal(err)
	}
}

func dataPress(t *testing.T, s *ui.Surface, id string) {
	t.Helper()
	if err := s.AccessibilityAction(id, "press", ""); err != nil {
		t.Fatal(id, err)
	}
}

func dataKey(t *testing.T, s *ui.Surface, id, key string) {
	t.Helper()
	if !s.Focus(id) {
		t.Fatal("not focusable", id)
	}
	if err := s.Key(ui.KeyEvent{Key: key}); err != nil {
		t.Fatal(err)
	}
}

func TestChartSelectionLegendAndSnapshot(t *testing.T) {
	s := dataSurface(t, false)
	var state ChartState
	labels := []string{"Mon", "Tue", "Wed"}
	rows := []ChartSeries{{Label: "A", Values: []float64{100, 20, 140}}, {Label: "B", Values: []float64{10, -35}}}
	changes := 0
	build := func() *ui.Element {
		return AreaChart("traffic", &state, labels, rows, ChartOptions{Title: "Traffic", OnSelect: func(int) { changes++ }})
	}
	mountData(t, s, build())
	before, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	labels[0] = "Changed"
	rows[0].Values[0] = -250
	after, err := s.Render()
	if err != nil || !bytes.Equal(before.Pix, after.Pix) {
		t.Fatal("chart retained caller data", err)
	}
	const plot = "traffic/plot"
	r, _ := s.Bounds(plot)
	pos := ui.PointerEvent{Kind: "move", X: r.X + r.W*.5, Y: r.Y + r.H*.5}
	if err := s.Pointer(pos); err != nil {
		t.Fatal(err)
	}
	if state.Selected() != 1 {
		t.Fatal("pointer category", state.Selected())
	}
	dataKey(t, s, plot, "End")
	if err := s.Pointer(pos); err != nil {
		t.Fatal(err)
	}
	if state.Selected() != 2 || changes != 2 {
		t.Fatal("keyboard selection lost", state.Selected(), changes)
	}
	mountData(t, s, build())
	ax, _ := s.AccessibilityByID(plot)
	if !ax.CanAdjust || !strings.Contains(ax.Description, "Wed") || !strings.Contains(ax.Description, "B   0") {
		t.Fatal(ax)
	}
	if err := s.AccessibilityAction(plot, "decrement", ""); err != nil || state.Selected() != 1 {
		t.Fatal(err, state.Selected())
	}
	dataKey(t, s, plot, "Escape")
	if state.Selected() != -1 {
		t.Fatal("escape left readout open")
	}
	dataPress(t, s, "traffic/legend/0")
	mountData(t, s, build())
	if state.Visible(0) || !state.Visible(1) {
		t.Fatal("legend didn't isolate series")
	}
	if err := s.AccessibilityAction("traffic/legend/1", "press", ""); err == nil {
		t.Fatal("last series could be hidden")
	}
	for _, e := range []*ui.Element{build().ReadOnly(true), build().Disabled(true)} {
		mountData(t, s, e)
		if err := s.AccessibilityAction(plot, "increment", ""); err == nil {
			t.Fatal("adjusted protected chart")
		}
		if err := s.Pointer(ui.PointerEvent{Kind: "move", X: r.X + 10, Y: r.Y + 12}); err != nil {
			t.Fatal(err)
		}
		if state.Selected() != -1 {
			t.Fatal("protected chart was selectable")
		}
	}
}

func TestChartKindsAndExtremes(t *testing.T) {
	for _, dark := range []bool{false, true} {
		s := dataSurface(t, dark)
		labels := []string{"Red", "Green", "Blue"}
		series := []ChartSeries{
			{Label: "One", Values: []float64{-math.MaxFloat64, math.MaxFloat64, math.SmallestNonzeroFloat64}},
			{Label: "Two", Values: []float64{-math.MaxFloat64, math.NaN(), math.Inf(-1)}},
		}
		data := []ChartSlice{{Label: "First", Value: math.MaxFloat64}, {Label: "Second", Value: math.MaxFloat64}}
		for kind := areaPlot; kind <= radialPlot; kind++ {
			var state ChartState
			opts := ChartOptions{Stacked: true, Title: "Test chart", Curve: Step}
			if kind >= piePlot {
				mountData(t, s, chartFrame("a", &state, kind, nil, nil, data, opts))
			} else {
				mountData(t, s, chartFrame("a", &state, kind, labels, series, nil, opts))
			}
			r, _ := s.Bounds("a/plot")
			if err := s.Pointer(ui.PointerEvent{Kind: "down", X: r.X + r.W/2 - 50, Y: r.Y + r.H/2}); err != nil {
				t.Fatal(err)
			}
			if (kind == piePlot || kind == radialPlot) && state.Selected() != 1 {
				t.Fatal(kind, state.Selected())
			}
			if _, err := s.RenderScaled(1.25, nil); err != nil {
				t.Fatal(kind, err)
			}
			if err := s.Pointer(ui.PointerEvent{Kind: "cancel"}); err != nil {
				t.Fatal(err)
			}
			if state.Selected() != -1 {
				t.Fatal("cancel", kind)
			}
		}
		mountData(t, s, PieChart("a", &ChartState{}, []ChartSlice{{Value: -1}}, ChartOptions{EmptyText: "Nothing"}))
		if a, ok := s.AccessibilityByID("a/empty"); !ok || a.Label != "Nothing" {
			t.Fatal("missing empty chart", a)
		}
		mountData(t, s, MetricCard("metric", "Visitors", "80", MetricOptions{Data: []float64{10, 10, 10}}))
		if _, err := s.Render(); err != nil {
			t.Fatal(err)
		}
	}
}
