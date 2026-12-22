//go:build (windows || (linux && !android) || (darwin && !ios)) && (amd64 || arm64)

package host

import (
	"strconv"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func benchmarkDesktopSurface(b *testing.B) *ui.Surface {
	s, err := ui.NewSurface(640, 480, ui.NewTheme(false))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { s.Close() })
	rows := make([]*ui.Element, 256)
	for i := range rows {
		rows[i] = ui.Button("row"+strconv.Itoa(i), "Open", func() {})
	}
	if err := s.Mount(ui.Column("root", rows...)); err != nil {
		b.Fatal(err)
	}
	return s
}

func BenchmarkDesktopAccessFullSnapshot(b *testing.B) {
	s := benchmarkDesktopSurface(b)
	var snapshot []ui.Accessibility
	b.ReportAllocs()
	for b.Loop() {
		snapshot = s.AppendAccessibility(snapshot[:0])
	}
}

func BenchmarkDesktopAccessStableRevision(b *testing.B) {
	s := benchmarkDesktopSurface(b)
	a := newDesktopAccess(&softwareWindow{surface: s, content: ContentWindowOptions{Width: 640, Height: 480}})
	a.snapshot()
	if s.AccessibilityRevision() == 0 {
		b.Fatal("fixture requires a stable revision")
	}
	b.ReportAllocs()
	for b.Loop() {
		a.snapshot()
	}
}

func BenchmarkDesktopAnimationFrame(b *testing.B) {
	s := benchmarkDesktopSurface(b)
	w := softwareWindow{surface: s, start: time.Now(), content: ContentWindowOptions{AnimationFrame: func(*ui.Surface) error { return nil }}}
	b.ReportAllocs()
	for b.Loop() {
		w.animationTick = true
		if err := w.mount(); err != nil {
			b.Fatal(err)
		}
	}
}
