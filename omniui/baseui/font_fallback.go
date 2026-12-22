package baseui

import (
	"image"
	"os"
	"runtime"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// System fonts remain on the user's machine; no OS font is redistributed.
// Parse lazily, so Latin-only applications do not load large CJK font files.
var systemFallbackFont = sync.OnceValue(func() *opentype.Font {
	var paths []string
	switch runtime.GOOS {
	case "darwin":
		paths = []string{"/System/Library/Fonts/Supplemental/Arial Unicode.ttf", "/System/Library/Fonts/Hiragino Sans GB.ttc"}
	case "windows":
		root := os.Getenv("WINDIR")
		if root == "" {
			root = `C:\Windows`
		}
		paths = []string{root + `\Fonts\msyh.ttc`, root + `\Fonts\mingliu.ttc`}
	case "linux":
		paths = []string{"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc", "/usr/share/fonts/truetype/noto/NotoSansCJK-Regular.ttc", "/usr/share/fonts/google-noto-cjk/NotoSansCJK-Regular.ttc"}
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if f, err := opentype.Parse(data); err == nil {
			return f
		}
		if c, err := opentype.ParseCollection(data); err == nil {
			if f, err := c.Font(0); err == nil {
				return f
			}
		}
	}
	return nil
})

type rasterKey struct {
	ch   rune
	x, y uint8
}
type rasterGlyph struct {
	relative image.Rectangle
	mask     *image.Alpha
	advance  fixed.Int26_6
	ok       bool
}

type fallbackFace struct {
	glyphs      map[rasterKey]rasterGlyph
	maskBytes   int
	kerns       map[[2]rune]fixed.Int26_6
	primary     font.Face
	fallback    font.Face
	size        float64
	initialized bool
}

var platformFallback func(float64) font.Face

func withSystemFallback(primary font.Face, size float64) font.Face {
	return &fallbackFace{primary: primary, size: size}
}
func (f *fallbackFace) face(r rune) font.Face {
	if _, ok := f.primary.GlyphAdvance(r); ok {
		return f.primary
	}
	if !f.initialized {
		f.initialized = true
		if platformFallback != nil {
			f.fallback = platformFallback(f.size)
		} else if parsed := systemFallbackFont(); parsed != nil {
			f.fallback, _ = opentype.NewFace(parsed, &opentype.FaceOptions{Size: f.size, DPI: 72, Hinting: font.HintingNone})
		}
	}
	if f.fallback != nil {
		if _, ok := f.fallback.GlyphAdvance(r); ok {
			return f.fallback
		}
	}
	return f.primary
}
func (f *fallbackFace) Glyph(dot fixed.Point26_6, r rune) (image.Rectangle, image.Image, image.Point, fixed.Int26_6, bool) {
	// The rasterizer reuses its mask on the next call. Store owned coverage
	// relative to the integer origin, preserving both subpixel coordinates.
	origin := image.Pt(dot.X.Floor(), dot.Y.Floor())
	key := rasterKey{r, uint8(dot.X & 63), uint8(dot.Y & 63)}
	if hit, found := f.glyphs[key]; found {
		return hit.relative.Add(origin), hit.mask, image.Point{}, hit.advance, hit.ok
	}
	rect, mask, at, advance, ok := f.face(r).Glyph(dot, r)
	alpha, isAlpha := mask.(*image.Alpha)
	w, h := rect.Dx(), rect.Dy()
	if !isAlpha || w*h > 64<<10 || !(image.Rectangle{Min: at, Max: at.Add(rect.Size())}).In(alpha.Rect) {
		return rect, mask, at, advance, ok
	}
	if f.glyphs == nil {
		f.glyphs = make(map[rasterKey]rasterGlyph)
	}
	if len(f.glyphs) >= 2048 || f.maskBytes+w*h > 1<<20 {
		clear(f.glyphs)
		f.maskBytes = 0
	}
	owned := image.NewAlpha(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		start := alpha.PixOffset(at.X, at.Y+y)
		copy(owned.Pix[y*w:(y+1)*w], alpha.Pix[start:start+w])
	}
	f.maskBytes += len(owned.Pix)
	f.glyphs[key] = rasterGlyph{rect.Sub(origin), owned, advance, ok}
	return rect, owned, image.Point{}, advance, ok
}
func (f *fallbackFace) GlyphBounds(r rune) (fixed.Rectangle26_6, fixed.Int26_6, bool) {
	return f.face(r).GlyphBounds(r)
}
func (f *fallbackFace) GlyphAdvance(r rune) (fixed.Int26_6, bool) { return f.face(r).GlyphAdvance(r) }
func (f *fallbackFace) Kern(a, b rune) fixed.Int26_6 {
	key := [2]rune{a, b}
	if v, ok := f.kerns[key]; ok {
		return v
	}
	first, second := f.face(a), f.face(b)
	if first != second {
		return 0
	}
	v := first.Kern(a, b)
	if f.kerns == nil {
		f.kerns = make(map[[2]rune]fixed.Int26_6)
	}
	if len(f.kerns) >= 2048 {
		clear(f.kerns)
	}
	f.kerns[key] = v
	return v
}
func (f *fallbackFace) Metrics() font.Metrics { return f.primary.Metrics() }
func (f *fallbackFace) Close() error {
	f.glyphs, f.kerns, f.maskBytes = nil, nil, 0
	err := f.primary.Close()
	if f.fallback != nil {
		if e := f.fallback.Close(); err == nil {
			err = e
		}
	}
	return err
}
