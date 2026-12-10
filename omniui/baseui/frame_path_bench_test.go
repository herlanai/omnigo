package baseui

import (
	"fmt"
	"image"
	"testing"
	"time"
)

func benchmarkLargeSurface(b *testing.B) *Surface {
	b.Helper()
	s, err := NewSurface(800, 600, NewTheme(false))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { s.Close() })
	rows := make([]*Element, 2000)
	for i := range rows {
		rows[i] = Text(fmt.Sprint("row", i), "Workspace document: native rendering and scrolling performance").Height(26)
	}
	if err := s.Mount(ScrollArea("scroll", &ScrollState{}, rows...).Height(600)); err != nil {
		b.Fatal(err)
	}
	return s
}
func BenchmarkLargeClippedRender(b *testing.B) {
	s := benchmarkLargeSurface(b)
	dst := image.NewRGBA(image.Rect(0, 0, 800, 600))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if err := s.RenderScaledInto(dst, 1, nil); err != nil {
			b.Fatal(err)
		}
	}
}
func BenchmarkLargeIdleAdvance(b *testing.B) {
	s := benchmarkLargeSurface(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		if err := s.Advance(time.Duration(i)); err != nil {
			b.Fatal(err)
		}
	}
}
func BenchmarkLargeRelayout(b *testing.B) {
	s := benchmarkLargeSurface(b)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		s.relayout()
	}
}
