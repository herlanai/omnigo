package baseui

import (
	"image"
	"image/color"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/herlanai/omnigo/omniui/baseui/internal/paintcmd"
)

func TestRetainedRichPaint(t *testing.T) {
	s := surface(t)
	var got paintcmd.Frame
	s.SetRenderer(testRenderer(func(_ *image.RGBA, f paintcmd.Frame) error {
		got = f
		got.Commands = slices.Clone(f.Commands)
		got.Atlas = slices.Clone(f.Atlas)
		return nil
	}))
	calls := 0
	var scroll ScrollState
	var body []*Element
	for i := range 12 {
		body = append(body, RichText(string(rune('a'+i)), []TextSpan{{Text: "Hello", Bold: true}, {Text: " 123", Code: true}}, RichTextOptions{}).Height(36))
	}
	root := Column("root", ScrollArea("scroll", &scroll, body...).Height(120), Canvas("hud", "hud", func(p *Painter, r Rect) {
		calls++
		p.Fill(r, color.NRGBA{R: 120, A: 255}, 0)
	}).Height(12).Animate(true))
	mount(t, s, root)
	render := func(scale float64) paintcmd.Frame {
		t.Helper()
		before := calls
		if _, err := s.RenderScaled(scale, nil); err != nil {
			t.Fatal(err)
		}
		if calls != before+1 {
			t.Fatal("dynamic callback lost")
		}
		return got
	}
	verify := func(scale float64) paintcmd.Frame {
		t.Helper()
		warm := render(scale)
		if s.richScratch.limit <= s.richScratch.first || s.richScratch.atlas == 0 {
			t.Fatal("no rich commands retained", s.richScratch)
		}
		if err := s.Advance(s.now + time.Millisecond); err != nil {
			t.Fatal(err)
		}
		hit := render(scale)
		s.richScratch = richPaintRun{}
		cold := render(scale)
		if warm.Static == nil || hit.Static != warm.Static || cold.Static == hit.Static {
			t.Fatal("expected stable run identity until invalidation")
		}
		if !reflect.DeepEqual(hit, cold) || !reflect.DeepEqual(warm, cold) {
			t.Fatal("cache altered commands or glyph bytes")
		}
		return hit
	}
	first := verify(1)
	if err := s.ScrollTo("scroll", 0, 43); err != nil {
		t.Fatal(err)
	}
	scrolled := verify(1)
	if reflect.DeepEqual(first, scrolled) {
		t.Fatal("stale scroll")
	}
	scaled := verify(2)
	if reflect.DeepEqual(scrolled, scaled) {
		t.Fatal("stale scale")
	}
	if err := s.SetTheme(NewTheme(true)); err != nil {
		t.Fatal(err)
	}
	if reflect.DeepEqual(scaled, verify(2)) {
		t.Fatal("stale theme")
	}
	// A readback after replay consumes the command scratch. The following
	// frame must rebuild it, even if geometry and colors did not change.
	var snap bool
	mount(t, s, Column("doc", body[0], Canvas("reader", "reader", func(p *Painter, _ Rect) {
		calls++
		if snap {
			p.Snapshot(Rect{W: 1, H: 1})
		}
	}).Height(12)))
	before := render(1)
	snap = true
	render(1)
	if s.richScratch.identity != nil {
		t.Fatal("readback left stale scratch")
	}
	snap = false
	if after := render(1); after.Static == before.Static || !reflect.DeepEqual(before, after) {
		t.Fatal("readback invalidation")
	}
	// No user callback may be treated as immutable, even on a rich builder.
	custom := 0
	for _, el := range body {
		el.PaintSurface(func(*Painter, Rect) { custom++ })
	}
	mount(t, s, root)
	render(2)
	render(2)
	if custom != 2*len(body) {
		t.Fatalf("custom calls %d", custom)
	}
}

// Isolate command preparation. Both paths reuse warmed layout, fonts,
// glyphs and scratch storage. The renderer does no GPU work.
func BenchmarkRichPaint(b *testing.B) {
	for _, mode := range []string{"regenerate", "replay"} {
		b.Run(mode, func(b *testing.B) {
			s, err := NewSurface(960, 600, NewTheme(false))
			if err != nil {
				b.Fatal(err)
			}
			defer s.Close()
			s.SetRenderer(testRenderer(func(_ *image.RGBA, f paintcmd.Frame) error {
				if f.Static == nil || len(f.Atlas) == 0 {
					b.Fatal("missing text")
				}
				return nil
			}))
			var body []*Element
			for i := range 256 {
				body = append(body, RichText("h"+strconv.Itoa(i), []TextSpan{{Text: "Rendering", Bold: true}}, RichTextOptions{Size: 20}),
					RichText("p"+strconv.Itoa(i), []TextSpan{{Text: "A "}, {Text: "paragraph", Bold: true}, {Text: " with code and an inline "}, {Text: "value", Code: true}, {Text: "."}}, RichTextOptions{}))
			}
			if err := s.Mount(ScrollArea("doc", &ScrollState{}, body...).Height(580)); err != nil {
				b.Fatal(err)
			}
			img := image.NewRGBA(image.Rect(0, 0, 1920, 1200))
			if err := s.RenderScaledInto(img, 2, nil); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if mode == "regenerate" {
					s.richScratch = richPaintRun{}
				}
				if err := s.RenderScaledInto(img, 2, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
