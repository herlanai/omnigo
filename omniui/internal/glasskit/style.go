// Package glasskit shares the interaction state of the two glass control
// families. Their constructors provide their own materials and components.
package glasskit

import (
	"image/color"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// Style is bound once per family and is never mutated during painting.
// Actions and fields supply a continuous transition progress from 0 to 1.
type Style struct {
	Button func(string, string, func()) *ui.Element
	Input  func(string, string, *ui.TextBuffer) *ui.Element
	Toggle func(string, string, bool, func(bool)) *ui.Element
	Card   func(string, ...*ui.Element) *ui.Element

	Control       ui.SurfacePainter
	Action, Field func(*ui.Painter, ui.SurfaceAppearance, float64)
	Track, Thumb  func(*ui.Painter, ui.SurfaceAppearance)
	Reel, Stack   func(*ui.Painter, ui.Rect)
	Wave          [4]color.NRGBA
}

func tint(c color.NRGBA, alpha uint8) color.NRGBA {
	c.A = alpha
	return c
}
