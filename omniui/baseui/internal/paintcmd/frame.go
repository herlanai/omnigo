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
	Shader
	Glass
	Reflection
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

// StaticRun is an immutable identity for commands [First,Limit) and the
// atlas bytes they refer to. A new identity is required on any change.
type StaticRun struct{ First, Limit int }

type Frame struct {
	// Backdrop uses the preceding SaveBackdrop result as the initial color
	// of this pass. SaveBackdrop retains pixels on the device for one pass.
	Backdrop, SaveBackdrop bool
	Static                 *StaticRun
	Final                  bool // final submission, never a Snapshot or CPU barrier
	Background             color.RGBA
	Commands               []Command
	// Packed premultiplied RGBA bytes for images, one alpha byte per glyph sample.
	Atlas []byte
}
