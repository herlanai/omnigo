package baseui

import (
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// Repeated lines and glyph pairs share exact font metrics during a document
// width pass. This is especially important for native fonts: a large document
// must not cross the platform font boundary for each occurrence of a glyph.
type codeMeasureFace struct {
	font.Face
	advances      [128]fixed.Int26_6
	advancesSeen  [128]bool
	kerns         [128][128]fixed.Int26_6
	kernsSeen     [128][128]bool
	otherAdvances map[rune]fixed.Int26_6
	otherKerns    map[[2]rune]fixed.Int26_6
}

func (f *codeMeasureFace) GlyphAdvance(r rune) (fixed.Int26_6, bool) {
	if r >= 0 && r < 128 {
		if !f.advancesSeen[r] {
			f.advances[r], _ = f.Face.GlyphAdvance(r)
			f.advancesSeen[r] = true
		}
		return f.advances[r], true
	}
	if a, ok := f.otherAdvances[r]; ok {
		return a, true
	}
	a, ok := f.Face.GlyphAdvance(r)
	if f.otherAdvances == nil {
		f.otherAdvances = map[rune]fixed.Int26_6{}
	}
	f.otherAdvances[r] = a
	return a, ok
}
func (f *codeMeasureFace) Kern(a, b rune) fixed.Int26_6 {
	if a >= 0 && a < 128 && b >= 0 && b < 128 {
		if !f.kernsSeen[a][b] {
			f.kerns[a][b] = f.Face.Kern(a, b)
			f.kernsSeen[a][b] = true
		}
		return f.kerns[a][b]
	}
	key := [2]rune{a, b}
	if v, ok := f.otherKerns[key]; ok {
		return v
	}
	v := f.Face.Kern(a, b)
	if f.otherKerns == nil {
		f.otherKerns = map[[2]rune]fixed.Int26_6{}
	}
	f.otherKerns[key] = v
	return v
}

// measureString keeps the common ASCII path in one loop, avoiding interface
// calls per character while preserving the font's exact advances and kerning.
func (f *codeMeasureFace) measureString(text string) (width fixed.Int26_6) {
	previous := rune(-1)
	for _, r := range text {
		if r < 128 {
			if !f.advancesSeen[r] {
				f.advances[r], _ = f.Face.GlyphAdvance(r)
				f.advancesSeen[r] = true
			}
			if previous >= 0 && previous < 128 {
				if !f.kernsSeen[previous][r] {
					f.kerns[previous][r] = f.Face.Kern(previous, r)
					f.kernsSeen[previous][r] = true
				}
				width += f.kerns[previous][r]
			} else if previous >= 0 {
				width += f.Kern(previous, r)
			}
			width += f.advances[r]
		} else {
			if previous >= 0 {
				width += f.Kern(previous, r)
			}
			advance, _ := f.GlyphAdvance(r)
			width += advance
		}
		previous = r
	}
	return width
}
