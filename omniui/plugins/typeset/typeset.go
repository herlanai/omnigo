// Package typeset shapes application-supplied OpenType fonts into static
// paragraphs for Go layouts. Keep a Shaper on one UI or worker goroutine.
// Finished paragraphs own their pixels and can be reused across mounts.
package typeset

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

type Options struct {
	// Width and Size are in logical pixels. Scale defaults to 1.
	Width       int
	Size, Scale float64
	Color       color.NRGBA
	Language    string
	RTL         bool
}
type Shaper struct {
	faces        fontList
	split        shaping.Segmenter
	hb           shaping.HarfbuzzShaper
	editorStyles map[ui.TextFormat]*Shaper
}
type fontList []*font.Face

func (f fontList) ResolveFace(r rune) *font.Face {
	for _, v := range f {
		if _, ok := v.NominalGlyph(r); ok {
			return v
		}
	}
	return f[0]
}

// New parses a primary font and optional fallbacks. Pass trusted, immutable
// TTF/OTF data (not a collection). Font bytes are retained by the parser.
func New(fonts ...[]byte) (*Shaper, error) {
	if len(fonts) == 0 {
		return nil, errors.New("typeset: missing font")
	}
	s := &Shaper{}
	for i, data := range fonts {
		f, err := font.ParseTTF(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("typeset: font %d: %w", i, err)
		}
		s.faces = append(s.faces, f)
	}
	return s, nil
}

type Cluster struct {
	Start, End int // logical rune range, exclusive end
	Bounds     ui.Rect
	RTL        bool
}
type Paragraph struct {
	Text                 string
	Width, Height        float64
	Lines, MissingGlyphs int
	Clusters             []Cluster // in visual order
	Bitmap               *image.RGBA
}

// HitTest returns the nearest shaping-cluster boundary in logical rune offsets.
func (p *Paragraph) HitTest(x, y float64) int {
	if len(p.Clusters) == 0 {
		return 0
	}
	best := math.Inf(1)
	at := 0
	for _, c := range p.Clusters {
		b := c.Bounds
		if y >= b.Y+b.H {
			continue
		}
		if b.Y > y && best < math.Inf(1) {
			break
		}
		left, right := c.Start, c.End
		if c.RTL {
			left, right = right, left
		}
		if d := math.Abs(x - b.X); d < best {
			best, at = d, left
		}
		if d := math.Abs(x - b.X - b.W); d < best {
			best, at = d, right
		}
	}
	if math.IsInf(best, 1) {
		return utf8.RuneCountInString(p.Text)
	}
	return at
}
func (p *Paragraph) Element(id string) *ui.Element {
	return ui.Canvas(id, p.Text, func(painter *ui.Painter, r ui.Rect) {
		painter.Clipped(r).Image(ui.Rect{X: r.X, Y: r.Y, W: p.Width, H: p.Height}, p.Bitmap, 0)
	}).Width(p.Width).Height(p.Height).Role("text")
}

type line struct {
	runs                          shaping.Line
	top, height, baseline, offset int
}

// Layout performs bidi segmentation, OpenType substitution and positioning,
// then line wrapping. Only outline glyphs are painted. MissingGlyphs counts
// missing code points and unsupported bitmap/color-only glyphs.
func (s *Shaper) Layout(text string, o Options) (*Paragraph, error) {
	if o.Scale == 0 {
		o.Scale = 1
	}
	if s == nil || len(s.faces) == 0 || !utf8.ValidString(text) || len(text) > 256<<10 || o.Width < 1 || o.Width > 8192 || !(o.Size >= 1 && o.Size <= 512) || !(o.Scale >= 0.5 && o.Scale <= 4) {
		return nil, errors.New("typeset: invalid input or dimensions")
	}
	size := fixed.Int26_6(math.Round(64 * o.Size * o.Scale))
	w := int(math.Ceil(float64(o.Width) * o.Scale))
	if w > 16384 {
		return nil, errors.New("typeset: width exceeds budget")
	}
	dir := di.DirectionLTR
	if o.RTL {
		dir = di.DirectionRTL
	}
	var lines []line
	height, offset := 0, 0
	for raw := range strings.SplitSeq(text, "\n") {
		para := []rune(strings.TrimSuffix(raw, "\r"))
		if len(para) > 32768 {
			return nil, errors.New("typeset: paragraph exceeds 32768 runes")
		}
		in := shaping.Input{Text: para, RunEnd: len(para), Size: size, Language: language.NewLanguage(o.Language), Direction: dir}
		var runs []shaping.Output
		for _, part := range s.split.Split(in, s.faces) {
			if part.RunStart == part.RunEnd {
				continue
			}
			if part.Face == nil {
				part.Face = s.faces[0]
			}
			runs = append(runs, s.hb.Shape(part))
		}
		var wrap shaping.LineWrapper
		wrapped, _ := wrap.WrapParagraph(shaping.WrapConfig{Direction: dir}, w, para, shaping.NewSliceIterator(runs))
		if len(wrapped) == 0 {
			wrapped = []shaping.Line{nil}
		}
		for _, row := range wrapped {
			row = append(shaping.Line(nil), row...)
			sort.SliceStable(row, func(i, j int) bool { return row[i].VisualIndex < row[j].VisualIndex })
			up, down, gap := 0, 0, 0
			for _, run := range row {
				up = max(up, run.LineBounds.Ascent.Ceil(), run.GlyphBounds.Ascent.Ceil())
				down = max(down, (-run.LineBounds.Descent).Ceil(), (-run.GlyphBounds.Descent).Ceil())
				gap = max(gap, run.LineBounds.Gap.Ceil())
			}
			h := max(up+down+gap, size.Ceil())
			lines = append(lines, line{row, height, h, height + up, offset})
			height += h
			if height > 16384 || int64(height)*int64(w) > 8000000 {
				return nil, errors.New("typeset: bitmap exceeds budget")
			}
		}
		offset += utf8.RuneCountInString(raw) + 1
	}
	p := &Paragraph{Text: text, Width: float64(o.Width), Height: float64(height) / o.Scale, Lines: len(lines), Bitmap: image.NewRGBA(image.Rect(0, 0, w, height))}
	var z vector.Rasterizer
	ink := image.NewUniform(o.Color)
	for _, l := range lines {
		z.Reset(w, l.height)
		x := fixed.Int26_6(0)
		if o.RTL {
			x = fixed.I(w)
			for _, run := range l.runs {
				x -= run.Advance
			}
		}
		for _, run := range l.runs {
			scale := float32(size) / 64 / float32(run.Face.Upem())
			for _, g := range run.Glyphs {
				start := l.offset + g.TextIndex()
				b := ui.Rect{X: float64(x) / 64 / o.Scale, Y: float64(l.top) / o.Scale, W: float64(g.Advance) / 64 / o.Scale, H: float64(l.height) / o.Scale}
				if n := len(p.Clusters); n > 0 && p.Clusters[n-1].Start == start && p.Clusters[n-1].Bounds.Y == b.Y {
					p.Clusters[n-1].Bounds.W += b.W
				} else {
					p.Clusters = append(p.Clusters, Cluster{start, start + g.RunesCount(), b, run.Direction == di.DirectionRTL})
				}
				outline, ok := run.Face.GlyphDataOutline(g.GlyphID)
				if !ok || g.GlyphID == 0 {
					p.MissingGlyphs++
				}
				if ok {
					addOutline(&z, outline, scale, float32(x+g.XOffset)/64, float32(l.baseline-l.top)-float32(g.YOffset)/64)
				}
				x += g.Advance
			}
		}
		z.Draw(p.Bitmap, image.Rect(0, l.top, w, l.top+l.height), ink, image.Point{})
	}
	return p, nil
}

func addOutline(z *vector.Rasterizer, data font.GlyphOutline, scale, x, y float32) {
	open := false
	for _, seg := range data.Segments {
		a, b, c := seg.Args[0], seg.Args[1], seg.Args[2]
		ax, ay := x+a.X*scale, y-a.Y*scale
		switch seg.Op {
		case ot.SegmentOpMoveTo:
			if open {
				z.ClosePath()
			}
			z.MoveTo(ax, ay)
			open = true
		case ot.SegmentOpLineTo:
			z.LineTo(ax, ay)
		case ot.SegmentOpQuadTo:
			z.QuadTo(ax, ay, x+b.X*scale, y-b.Y*scale)
		case ot.SegmentOpCubeTo:
			z.CubeTo(ax, ay, x+b.X*scale, y-b.Y*scale, x+c.X*scale, y-c.Y*scale)
		}
	}
	if open {
		z.ClosePath()
	}
}
