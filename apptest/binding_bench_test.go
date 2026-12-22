//go:build !ios && !android

package apptest_test

import (
	"fmt"
	"image"
	"testing"

	"github.com/herlanai/omnigo"
	"github.com/herlanai/omnigo/apptest"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/state"
)

// Refresh one visible label in a nonvirtualized, 3,000-row scrolling document.
// Timing includes state changes and layout, without pixel rendering/presentation.
func BenchmarkLabelRefresh3000(b *testing.B) {
	benchmarkLabelRefresh3000(b, false)
}

// Includes the CPU rendering of a full 800 x 600 opaque frame into a stable
// buffer. The OS compositor and display are outside the measurement.
func BenchmarkLabelFrame3000(b *testing.B) {
	benchmarkLabelRefresh3000(b, true)
}

func benchmarkLabelRefresh3000(b *testing.B, paint bool) {
	const count = 3000
	for _, mode := range []string{"Rebuild", "Bindings"} {
		b.Run(mode, func(b *testing.B) {
			var builds int
			labels := make([]*state.Signal[string], count)
			keys := make([]string, count)
			w, err := apptest.Open(b.Context(), false, func(env omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
				var scope *state.Scope
				if mode == "Rebuild" {
					scope = &state.Scope{Invalidate: env.Invalidate}
				}
				for i := range labels {
					keys[i] = fmt.Sprint(i)
					labels[i] = state.New(scope, "Row "+keys[i])
				}
				query, scroll := ui.NewTextBuffer(""), new(ui.ScrollState)
				return omnigo.ContentWindowOptions{Title: "Labels", Width: 800, Height: 600, RetainOnBindingChange: mode == "Bindings", View: func() *ui.Element {
					rows := make([]*ui.Element, count)
					for i, key := range keys {
						builds++
						text := ui.Text("t"+key, labels[i].Get()).Grow(1)
						if mode == "Bindings" {
							text.BindText(labels[i])
						}
						rows[i] = ui.Row("r"+key, text, ui.Button("b"+key, "Open", func() {})).Gap(8).Padding(4).Height(44)
					}
					return ui.Column("root", ui.Input("search", "Search", query), ui.ScrollArea("list", scroll, rows...).Gap(0).Height(550))
				}}, nil
			})
			if err != nil {
				b.Fatal(err)
			}
			defer w.Close()
			r, ok := w.Surface.Bounds("t3")
			if !ok || r.Y < 0 || r.Y+r.H > 600 || r.H <= 0 {
				b.Fatal("missing label", r)
			}
			builds = 0
			var pixels *image.RGBA
			if paint {
				pixels = image.NewRGBA(image.Rect(0, 0, 800, 600))
				if err := w.Surface.RenderScaledInto(pixels, 1, nil); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportAllocs()
			b.ResetTimer()
			var want string
			for i := 0; i < b.N; i++ {
				want = []string{"Updated A", "Updated B"}[i%2]
				labels[3].Set(want)
				if err := w.Render(); err != nil {
					b.Fatal(err)
				}
				if paint {
					if err := w.Surface.RenderScaledInto(pixels, 1, nil); err != nil {
						b.Fatal(err)
					}
				}
			}
			b.StopTimer()
			b.ReportMetric(float64(builds)/float64(b.N), "rows-built/op")
			for _, a := range w.Surface.Accessibility() {
				if a.ID == "t3" && a.Value == want && a.Bounds == r {
					return
				}
			}
			b.Fatal("stale text or bounds")
		})
	}
}
