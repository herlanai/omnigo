package typeset

import (
	"errors"
	"image"
	"math"
	"slices"
	"unicode/utf8"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/shaping"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

var _ ui.EditorShaper = (*Shaper)(nil)

// SetEditorStyle supplies an alternate font family for a combination of
// bold, italic and code. Strike is painted by the editor. Configure styles
// before installing the shaper. Unconfigured variants use control fonts.
func (s *Shaper) SetEditorStyle(style ui.TextFormat, variant *Shaper) {
	style.Strike = false
	if s.editorStyles == nil {
		s.editorStyles = map[ui.TextFormat]*Shaper{}
	}
	s.editorStyles[style] = variant
}

var errEditorRun = errors.New("typeset: unsupported editor run")

// ShapeEditorRun implements ui.EditorShaper. The owner has resolved the
// embedding direction. Split by script and face but retain that direction
// even for neutral text inside a marked fragment. Geometry and pixels come
// from the same HarfBuzz outputs, including joining and kerning.
func (s *Shaper) ShapeEditorRun(text string, size float64, rtl bool, style ui.TextFormat) (ui.EditorShape, error) {
	style.Strike = false
	if s != nil && style != (ui.TextFormat{}) {
		s = s.editorStyles[style]
	}
	if s == nil || len(s.faces) == 0 || len(text) == 0 || len(text) > 64<<10 || !utf8.ValidString(text) || !(size >= 1 && size <= 256) {
		return ui.EditorShape{}, errEditorRun
	}
	const scale = 2
	pixels := fixed.Int26_6(math.Round(size * scale * 64))
	dir := di.DirectionLTR
	if rtl {
		dir = di.DirectionRTL
	}
	chars := []rune(text)
	in := shaping.Input{Text: chars, RunEnd: len(chars), Size: pixels, Direction: dir}
	parts := s.split.Split(in, s.faces)
	runs := make([]shaping.Output, 0, len(parts))
	advance := make([]float64, len(chars))
	up, down := 0, 0
	var width fixed.Int26_6
	for _, part := range parts {
		if part.RunEnd <= part.RunStart {
			continue
		}
		if part.Face == nil {
			part.Face = s.faces[0]
		}
		part.Direction = dir
		run := s.hb.Shape(part)
		up = max(up, run.LineBounds.Ascent.Ceil(), run.GlyphBounds.Ascent.Ceil())
		down = max(down, (-run.LineBounds.Descent).Ceil(), (-run.GlyphBounds.Descent).Ceil())
		for _, g := range run.Glyphs {
			a, n := g.TextIndex(), g.RunesCount()
			if g.GlyphID == 0 || a < 0 || n <= 0 || a+n > len(advance) {
				return ui.EditorShape{}, errEditorRun
			}
			// Spread a ligature's advance over its logical characters. BaseUI
			// recombines these into Unicode grapheme intervals for caret stops.
			step := float64(g.Advance) / (64 * scale * float64(n))
			for i := a; i < a+n; i++ {
				advance[i] += step
			}
			width += g.Advance
			if width.Ceil() > 16384 {
				return ui.EditorShape{}, errEditorRun
			}
		}
		runs = append(runs, run)
	}
	if rtl {
		slices.Reverse(runs)
	}
	w, h := width.Ceil(), up+down
	if w < 1 || h < 1 || h > 2048 || int64(w)*int64(h) > 2000000 {
		return ui.EditorShape{}, errEditorRun
	}
	mask := image.NewAlpha(image.Rect(0, 0, w, h))
	z := vector.NewRasterizer(w, h)
	x := fixed.Int26_6(0)
	for _, run := range runs {
		ratio := float32(pixels) / 64 / float32(run.Face.Upem())
		for _, g := range run.Glyphs {
			outline, ok := run.Face.GlyphDataOutline(g.GlyphID)
			if !ok {
				return ui.EditorShape{}, errEditorRun
			}
			addOutline(z, outline, ratio, float32(x+g.XOffset)/64, float32(up)-float32(g.YOffset)/64)
			x += g.Advance
		}
	}
	z.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	return ui.EditorShape{Advances: advance, Mask: mask, Baseline: float64(up) / scale, Scale: scale}, nil
}
