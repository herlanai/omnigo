package gpu

import (
	"bytes"
	"image"
	"image/color"
	"slices"

	"github.com/herlanai/omnigo/omniui/baseui/internal/paintcmd"
)

// Keep exact values, including the atlas and path data borrowed for one
// submission. A changed command invalidates both its old and new tiles.
type damageHistory struct {
	backdrop   bool
	static     *paintcmd.StaticRun
	bounds     image.Rectangle
	background color.RGBA
	commands   []paintcmd.Command
	tiles      []image.Rectangle
	atlas      []byte
	vertices   [][2]float32
}

func sameCommand(a, b paintcmd.Command, old, current []byte) bool {
	if a.Kind != b.Kind || a.Box != b.Box || a.Clip != b.Clip || a.Radii != b.Radii || a.Color != b.Color || a.Width != b.Width || a.Blur != b.Blur || a.Baseline != b.Baseline || a.Stride != b.Stride || a.Rows != b.Rows || a.Samples != b.Samples || !slices.Equal(a.Vertices, b.Vertices) {
		return false
	}
	n := a.Stride * a.Rows
	switch a.Kind {
	case paintcmd.Glass:
		n = 4 * (a.Samples.Dx() + a.Samples.Dy())
	case paintcmd.Bitmap:
		n *= 4
	case paintcmd.MappedBitmap:
		n = 4 * (n + a.Samples.Dx() + a.Samples.Dy())
	case paintcmd.Glyph:
	default:
		return true
	}
	return bytes.Equal(old[a.Offset:a.Offset+n], current[b.Offset:b.Offset+n])
}

// Called only after pack has validated all ranges. The union is conservative
// for reordered layers and preserves all overlapping commands in dirty tiles.
func (h *damageHistory) update(bounds image.Rectangle, f paintcmd.Frame, tiles []image.Rectangle) image.Rectangle {
	dirty := bounds
	// A backdrop is a new device image. Its upstream command stream is not
	// part of the last pass's history even when the pane itself is unchanged.
	if !f.Backdrop && !h.backdrop && bounds == h.bounds && f.Background == h.background {
		var changed image.Rectangle
		for i := 0; i < max(len(f.Commands), len(h.commands)); i++ {
			if i < len(f.Commands) && i < len(h.commands) && sameCommand(h.commands[i], f.Commands[i], h.atlas, f.Atlas) {
				continue
			}
			if i < len(h.tiles) {
				changed = changed.Union(h.tiles[i])
			}
			if i < len(tiles) {
				changed = changed.Union(tiles[i])
			}
		}
		dirty = image.Rect(changed.Min.X*tileSize, changed.Min.Y*tileSize, changed.Max.X*tileSize, changed.Max.Y*tileSize).Intersect(bounds)
		if dirty.Empty() {
			return dirty
		}
	}
	h.bounds, h.background = bounds, f.Background
	h.backdrop = f.Backdrop
	h.static = f.Static
	h.tiles = append(h.tiles[:0], tiles...)
	h.atlas = append(h.atlas[:0], f.Atlas...)
	clear(h.commands)
	h.commands = append(h.commands[:0], f.Commands...)
	h.vertices = h.vertices[:0]
	for i, c := range h.commands {
		start := len(h.vertices)
		h.vertices = append(h.vertices, c.Vertices...)
		h.commands[i].Vertices = h.vertices[start:]
	}
	return dirty
}
