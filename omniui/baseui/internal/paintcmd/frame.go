// Package paintcmd is the private interface between Painter and device backends.
package paintcmd

import (
	"image"
	"image/color"
)

const MaxAtlas = 64_000_000
const MaxCommands = 100_000
const MaxVertices = 250_000

type Kind uint8

const (
	Shape Kind = iota
	Segment
	Shadow
	Bitmap
	Glyph
	MappedBitmap
	Polyline
	Area
	Polygon
)

// All coordinates are physical pixels. Clip is left/top/right/bottom.
// Box is x/y/width/height, except for Segment where it holds both endpoints.
type Command struct {
	Kind                 Kind
	Box, Clip, Radii     [4]float32
	Color                color.NRGBA
	Width, Blur          float32
	Baseline             float32
	Vertices             [][2]float32
	Offset, Stride, Rows int
	Samples              image.Rectangle
}

type Frame struct {
	Background color.RGBA
	Commands   []Command
	// Packed premultiplied RGBA bytes for images, one alpha byte per glyph sample.
	Atlas []byte
}
