package main

import (
	"image"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func newSurface(b *testing.B) *ui.Surface {
	s, err := ui.NewSurface(frameW, frameH, ui.NewTheme(false))
	check(err)
	b.Cleanup(func() { check(s.Close()) })
	return s
}
func snapshot(s *ui.Surface) *image.RGBA {
	img, err := s.Render()
	check(err)
	return img
}
func listView(b *testing.B, jump bool) render {
	s := newSurface(b)
	st := &ui.VirtualListState{}
	// Earlier OmniGo releases only support remounting custom rows on scroll.
	if list, ok := any(s).(interface{ ScrollVirtualList(string, float64) error }); ok {
		check(s.Mount(makeList(st)))
		return func(n int) *image.RGBA {
			check(list.ScrollVirtualList("list", float64(scrollPosition(n, jump))))
			return snapshot(s)
		}
	}
	return func(n int) *image.RGBA {
		st.Scroll.Y = float64(scrollPosition(n, jump))
		check(s.Mount(makeList(st)))
		return snapshot(s)
	}
}
func gridView(b *testing.B, sparse bool) render {
	s := newSurface(b)
	tree, change := makeGrid(sparse)
	check(s.Mount(tree))
	return func(n int) *image.RGBA {
		change(n)
		check(s.FlushBindings())
		return snapshot(s)
	}
}
func wrapView(b *testing.B) render {
	s := newSurface(b)
	check(s.Mount(makeDocument()))
	return func(n int) *image.RGBA {
		check(s.Resize(width(n), frameH))
		return snapshot(s)
	}
}
