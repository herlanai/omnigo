package baseui

import (
	"image/color"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomonobolditalic"
	"golang.org/x/image/font/gofont/gomonoitalic"
	"golang.org/x/image/font/opentype"
)

// StyledText paints text at a baseline without retaining a font or Painter.
func (p *Painter) StyledText(x, y float64, text string, style TextSpan, size float64, c color.NRGBA) {
	if !finite(size) || size < 6 || size > 96 {
		return
	}
	scale := p.scale
	if scale == 0 {
		scale = 1
	}
	face := richFace(richStyle(style), size*scale)
	defer face.Close()
	q := *p
	q.face = face
	q.Text(x, y, text, c)
}
func MonospaceMetrics(size float64) (advance, height, baseline float64) {
	if !finite(size) || size < 6 || size > 96 {
		return 0, 0, 0
	}
	face := richFace(4, size)
	defer face.Close()
	return float64(font.MeasureString(face, "M")) / 64, size * 1.5, float64(face.Metrics().Ascent) / 64
}

// MonospaceFamilyMetrics uses the same configured font and fallback as code
// editors and terminal painting, keeping PTY columns aligned with glyphs.
func MonospaceFamilyMetrics(family string, size float64) (advance, height, baseline float64) {
	if !finite(size) || size < 6 || size > 96 {
		return
	}
	face := terminalFontFace(family, false, false, size)
	defer face.Close()
	return float64(font.MeasureString(face, "M")) / 64, size * 1.5, float64(face.Metrics().Ascent) / 64
}
func terminalFontFace(family string, bold, italic bool, size float64) font.Face {
	weight := 400
	if bold {
		weight = 700
	}
	if italic {
		weight++
	}
	if family == "system-monospace" {
		if f := platformSystemFace(family, weight, size); f != nil {
			return f
		}
	}
	if family != "" {
		styled := family
		if bold && italic {
			styled += " Bold Italic"
		} else if bold {
			styled += " Bold"
		} else if italic {
			styled += " Italic"
		}
		if codeFamily(styled) != nil {
			family = styled
		}
		return codeEditorFace(CodeEditorOptions{FontFamily: family}, size)
	}
	if italic {
		index := 0
		if bold {
			index = 1
		}
		face, err := opentype.NewFace(terminalItalicFonts[index](), &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
		if err == nil {
			return withSystemFallback(face, size)
		}
	}
	return richFace(richStyle(TextSpan{Monospace: true, Bold: bold, Italic: italic}), size)
}

type terminalFaceKey struct {
	family       string
	size         float64
	bold, italic bool
}

// WithMonospaceFont shares one resolved face across a terminal style run. The
// callback may draw separately positioned/clipped cells; it must not retain q.
func (p *Painter) WithMonospaceFont(family string, bold, italic bool, size float64, draw func(q *Painter)) {
	if !finite(size) || size < 6 || size > 96 || draw == nil {
		return
	}
	scale := p.scale
	if scale == 0 {
		scale = 1
	}
	// A surface owns its faces and their bounded raster caches. Leave room
	// for four styles at two scales. Never evict a face while an outer,
	// possibly nested painting callback is using it.
	key := terminalFaceKey{family, size * scale, bold, italic}
	s := p.surface
	var face font.Face
	if s != nil {
		face = s.terminalFaces[key]
	}
	if face == nil {
		face = terminalFontFace(family, bold, italic, key.size)
		if s == nil || s.closed || len(s.terminalFaces) >= 8 {
			defer face.Close()
		} else {
			if s.terminalFaces == nil {
				s.terminalFaces = make(map[terminalFaceKey]font.Face)
			}
			s.terminalFaces[key] = face
		}
	}
	q := *p
	q.face = face
	draw(&q)
}

// MonospaceText uses the same face resolver as terminal grid measurement.
func (p *Painter) MonospaceText(x, y float64, text, family string, bold bool, size float64, c color.NRGBA) {
	p.WithMonospaceFont(family, bold, false, size, func(q *Painter) { q.Text(x, y, text, c) })
}

var terminalItalicFonts = []func() *opentype.Font{
	sync.OnceValue(func() *opentype.Font {
		f, err := opentype.Parse(gomonoitalic.TTF)
		if err != nil {
			panic(err)
		}
		return f
	}),
	sync.OnceValue(func() *opentype.Font {
		f, err := opentype.Parse(gomonobolditalic.TTF)
		if err != nil {
			panic(err)
		}
		return f
	}),
}
