package baseui

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/herlanai/omnigo/omniui/baseui/internal/paintcmd"
	"golang.org/x/image/math/fixed"
)

// Renderer is an optional control backend provided by baseui/gpu.
// Frame memory is borrowed only for the duration of the call.
type Renderer interface {
	RenderControls(*image.RGBA, paintcmd.Frame) error
}

// SetRenderer selects the backend for subsequent renders. Pass nil for CPU.
// The caller owns the device and must keep it alive while rendering.
func (s *Surface) SetRenderer(r Renderer) {
	if !s.closed {
		s.renderer = r
		s.richScratch = richPaintRun{}
		if r == nil {
			s.renderScratch = paintcmd.Frame{}
			s.glyphScratch = nil
		}
	}
}

type atlasGlyph struct {
	mask   *image.Alpha
	offset int
}

// A batch belongs to one render call, including all copies of its Painter.
// Reading previous pixels (Snapshot) requires a barrier.
// Preserve the preceding result as the first layer of the next dispatch.
type paintBatch struct {
	rich        richPaintRun
	barrierSeen bool
	snapshots   int
	glyphs      *[256]atlasGlyph
	renderer    Renderer
	dst         *image.RGBA
	frame       paintcmd.Frame
	resume      bool
	vertices    int
	err         error
}

func (b *paintBatch) flush() error {
	if b.err != nil {
		return b.err
	}
	if b.resume && len(b.frame.Commands) == 0 {
		return nil
	}
	// Snapshot and software barriers need readable pixels, even during
	// a direct window pass. Keep the same image header held by all painters.
	if !b.frame.Final && !b.frame.SaveBackdrop && b.dst.Pix == nil {
		b.dst.Pix = make([]byte, b.dst.Stride*b.dst.Rect.Dy())
	}
	if err := b.renderer.RenderControls(b.dst, b.frame); err != nil {
		return err
	}
	if b.glyphs != nil {
		clear(b.glyphs[:])
	}
	b.vertices = 0
	if b.frame.Final && b.rich.limit > b.rich.first {
		// Only built-in RichText commands (no caller-owned pointers) survive.
		clear(b.frame.Commands[:b.rich.first])
		clear(b.frame.Commands[b.rich.limit:])
	} else {
		b.rich = richPaintRun{}
		b.barrierSeen = true
		clear(b.frame.Commands)
	}
	b.frame = paintcmd.Frame{Atlas: b.frame.Atlas[:0], Commands: b.frame.Commands[:0]}
	b.resume = true
	return nil
}
func (b *paintBatch) barrier() {
	if err := b.flush(); err != nil {
		panic(err)
	}
}
func (b *paintBatch) begin() {
	if b.resume {
		b.resume = false
		r := Rect{W: float64(b.dst.Rect.Dx()), H: float64(b.dst.Rect.Dy())}
		b.bitmap(b.dst, r, r, 1, 0, false)
	}
}
func (p *Painter) command(r Rect, radii [4]float64, c color.NRGBA) paintcmd.Command {
	s := p.scale
	op := paintcmd.Command{Box: physicalBox(r, s), Clip: physicalClip(p.clip, s), Color: c}
	for i, v := range radii {
		op.Radii[i] = float32(v * s)
	}
	return op
}
func physicalBox(r Rect, s float64) [4]float32 {
	return [4]float32{float32(r.X * s), float32(r.Y * s), float32(r.W * s), float32(r.H * s)}
}
func physicalClip(r Rect, s float64) [4]float32 {
	return [4]float32{float32(r.X * s), float32(r.Y * s), float32((r.X + r.W) * s), float32((r.Y + r.H) * s)}
}
func (b *paintBatch) add(op paintcmd.Command) {
	b.begin()
	if len(b.frame.Commands) >= paintcmd.MaxCommands {
		b.err = errors.New("baseui: control command budget exceeded")
		return
	}
	b.frame.Commands = append(b.frame.Commands, op)
}
func (p *Painter) shape(r Rect, radii [4]float64, width float64, c color.NRGBA) {
	if r.W <= 0 || r.H <= 0 || !finite(r.X) || !finite(r.Y) || !finite(r.W) || !finite(r.H) {
		return
	}
	op := p.command(r, radii, c)
	op.Width = float32(width * p.scale)
	p.batch.add(op)
}
func corners(r float64) [4]float64 { return [4]float64{r, r, r, r} }
func (p *Painter) segment(x1, y1, x2, y2, width float64, c color.NRGBA) {
	op := p.command(Rect{x1, y1, x2, y2}, [4]float64{}, c)
	op.Kind = paintcmd.Segment
	op.Width = float32(width * p.scale)
	p.batch.add(op)
}
func (p *Painter) softShadow(r Rect, radius, blur float64, c color.NRGBA) {
	op := p.command(r, corners(radius), c)
	op.Kind = paintcmd.Shadow
	op.Blur = float32(blur * p.scale)
	p.batch.add(op)
}
func (b *paintBatch) allocate(count int) {
	if count < 0 || count > paintcmd.MaxAtlas-len(b.frame.Atlas) {
		panic(errors.New("baseui: control atlas budget exceeded"))
	}
	b.frame.Atlas = append(b.frame.Atlas, make([]byte, (count+3)&^3)...)
}

// Arbitrary Go color functions cannot execute on a device. Sample them only
// over the clipped area; composite the resulting texture in the same GPU pass.
func (p *Painter) shadeTexture(r Rect, distance func(float64, float64) float64, shade func(float64, float64) color.NRGBA, skip roundedSpan) {
	if !finite(r.X) || !finite(r.Y) || !finite(r.W) || !finite(r.H) || r.W <= 0 || r.H <= 0 {
		return
	}
	scale := p.scale
	area := intersect(r.inset(-1/scale), p.clip)
	if area.W <= 0 || area.H <= 0 {
		return
	}
	rect := image.Rect(int(math.Floor(area.X*scale)), int(math.Floor(area.Y*scale)), int(math.Ceil((area.X+area.W)*scale)), int(math.Ceil((area.Y+area.H)*scale))).Intersect(p.image.Rect)
	emit := func(tile image.Rectangle) {
		if tile.Empty() {
			return
		}
		b := p.batch
		b.begin()
		w, h := tile.Dx(), tile.Dy()
		off := len(b.frame.Atlas)
		b.allocate(w * h * 4)
		q := *p
		q.batch = nil
		q.image = &image.RGBA{Pix: b.frame.Atlas[off:], Stride: w * 4, Rect: tile}
		q.rasterSpans(r, distance, shade, skip)
		box := Rect{float64(tile.Min.X), float64(tile.Min.Y), float64(w), float64(h)}
		b.add(paintcmd.Command{Kind: paintcmd.Bitmap, Box: physicalBox(box, 1), Clip: physicalClip(box, 1), Offset: off, Stride: w, Rows: h})
	}
	// Don't reserve a full panel in the atlas for a thin stroke. Between
	// the corner arcs the entire inner width is clear. Split at whole
	// pixels so adjacent textures never double-blend fractional clips.
	if !skip.bounds.Empty() {
		gap := skip.bounds.Intersect(rect)
		gap.Min.Y = max(gap.Min.Y, int(math.Ceil(skip.top+skip.radius)))
		gap.Max.Y = min(gap.Max.Y, int(math.Floor(skip.bottom-skip.radius)))
		if !gap.Empty() {
			emit(image.Rect(rect.Min.X, rect.Min.Y, rect.Max.X, gap.Min.Y))
			emit(image.Rect(rect.Min.X, gap.Min.Y, gap.Min.X, gap.Max.Y))
			emit(image.Rect(gap.Max.X, gap.Min.Y, rect.Max.X, gap.Max.Y))
			emit(image.Rect(rect.Min.X, gap.Max.Y, rect.Max.X, rect.Max.Y))
			return
		}
	}
	emit(rect)
}
func (b *paintBatch) bitmap(src image.Image, r, clip Rect, scale, radius float64, avatar bool) {
	b.begin()
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	off := len(b.frame.Atlas)
	b.allocate(w * h * 4)
	dst := &image.RGBA{Pix: b.frame.Atlas[off:], Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
	draw.Draw(dst, dst.Rect, src, bounds.Min, draw.Src)
	op := paintcmd.Command{Kind: paintcmd.Bitmap, Box: physicalBox(r, scale), Clip: physicalClip(clip, scale), Offset: off, Stride: w, Rows: h}
	if avatar || r.W*scale != float64(w) || r.H*scale != float64(h) || r.X*scale != math.Trunc(r.X*scale) || r.Y*scale != math.Trunc(r.Y*scale) {
		// The CPU rounds nearest-neighbour ties in logical float64 space. A GPU
		// float32 division can pick the adjacent texel. Encode two 1D lookup
		// tables, so sampling is identical without rescaling the image on CPU.
		area := intersect(r.inset(-1/scale), clip)
		if avatar {
			area = intersect(r, clip)
		}
		samples := image.Rect(int(math.Floor(area.X*scale)), int(math.Floor(area.Y*scale)), int(math.Ceil((area.X+area.W)*scale)), int(math.Ceil((area.Y+area.H)*scale))).Intersect(b.dst.Rect)
		if samples.Empty() {
			return
		}
		op.Kind = paintcmd.MappedBitmap
		op.Samples = samples
		pos := len(b.frame.Atlas)
		b.allocate((samples.Dx() + samples.Dy()) * 4)
		axis := func(start, end, size int, origin, extent float64) {
			span := float64(size)
			if avatar {
				span = float64(min(w, h))
			}
			for i := start; i < end; i++ {
				logical := (float64(i) + .5) / scale
				idx := int((float64(size)-span)/2 + (logical-origin)/extent*span)
				binary.LittleEndian.PutUint32(b.frame.Atlas[pos:], uint32(max(0, min(size-1, idx))))
				pos += 4
			}
		}
		axis(samples.Min.X, samples.Max.X, w, r.X, r.W)
		axis(samples.Min.Y, samples.Max.Y, h, r.Y, r.H)
	}
	for i := range op.Radii {
		op.Radii[i] = float32(radius * scale)
	}
	b.add(op)
}

// Font faces may reuse the previous glyph mask on the very next Glyph call.
// Copy only the visible samples, retaining the font's exact 26.6 positions.
func (p *Painter) glyphs(dot fixed.Point26_6, clip image.Rectangle, text string, c color.NRGBA) {
	b := p.batch
	prev := rune(-1)
	for _, ch := range text {
		if prev >= 0 {
			dot.X += p.face.Kern(prev, ch)
		}
		r, mask, at, advance, _ := p.face.Glyph(dot, ch)
		dot.X += advance
		prev = ch
		visible := r.Intersect(clip)
		if visible.Empty() {
			continue
		}
		b.begin()
		w, h := visible.Dx(), visible.Dy()
		off := len(b.frame.Atlas)
		// A fallbackFace owns immutable small masks. Custom faces can
		// overwrite the same mask on every call, so always copy those.
		var shared *atlasGlyph
		alpha, isAlpha := mask.(*image.Alpha)
		_, owned := p.face.(*fallbackFace)
		if owned && isAlpha && visible == r && w*h <= 64<<10 && at == alpha.Rect.Min && alpha.Rect.Size() == visible.Size() {
			if b.glyphs == nil {
				b.glyphs = new([256]atlasGlyph)
			}
			shared = &b.glyphs[uint8(ch)]
		}
		if shared != nil && shared.mask == alpha {
			off = shared.offset
		} else {
			b.allocate(w * h)
			at = at.Add(visible.Min.Sub(r.Min))
			// The standard rasterizers already return an Alpha plane.
			if isAlpha && image.Rect(at.X, at.Y, at.X+w, at.Y+h).In(alpha.Rect) {
				for y := 0; y < h; y++ {
					start := alpha.PixOffset(at.X, at.Y+y)
					copy(b.frame.Atlas[off+y*w:off+(y+1)*w], alpha.Pix[start:start+w])
				}
			} else {
				if mask == nil {
					mask = image.Opaque
				}
				dst := &image.Alpha{Pix: b.frame.Atlas[off:], Stride: w, Rect: image.Rect(0, 0, w, h)}
				draw.Draw(dst, dst.Rect, mask, at, draw.Src)
			}
			if shared != nil {
				*shared = atlasGlyph{alpha, off}
			}
		}
		box := Rect{float64(visible.Min.X), float64(visible.Min.Y), float64(w), float64(h)}
		b.add(paintcmd.Command{Kind: paintcmd.Glyph, Box: physicalBox(box, 1), Clip: physicalClip(box, 1), Color: c, Offset: off, Stride: w, Rows: h})
	}
}

func (p *Painter) drawBitmap(r Rect, src image.Image, radius float64) bool {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if w > 16384 || h > 16384 || w*h > 16_000_000 {
		p.batch.barrier()
		return false
	}
	if a := intersect(p.clip, r.inset(-1/p.scale)); a.W > 0 && a.H > 0 {
		p.batch.bitmap(src, r, p.clip, p.scale, radius, false)
	}
	return true
}

// Preserve translucent joins by emitting one command per run.
func (p *Painter) path(bounds Rect, points []chartPoint, width, zero float64, c color.NRGBA, polygon bool) {
	op := p.command(bounds, [4]float64{}, c)
	switch {
	case polygon:
		op.Kind = paintcmd.Polygon
	case width > 0:
		op.Kind = paintcmd.Polyline
		op.Width = float32(width * p.scale)
	default:
		op.Kind = paintcmd.Area
		op.Baseline = float32(zero * p.scale)
	}
	p.batch.vertices += len(points)
	if p.batch.vertices > paintcmd.MaxVertices {
		p.batch.err = errors.New("baseui: path vertex budget exceeded")
		return
	}
	op.Vertices = make([][2]float32, len(points))
	for i, v := range points {
		op.Vertices[i] = [2]float32{float32(v.x * p.scale), float32(v.y * p.scale)}
	}
	p.batch.add(op)
}

// Accelerated reports whether the current paint pass targets an accelerated
// backend. It is false for CPU frames, including oversized frame fallbacks.
func (p *Painter) Accelerated() bool {
	if p.batch == nil {
		return false
	}
	r, ok := p.batch.renderer.(interface{ Accelerated() bool })
	return ok && r.Accelerated()
}
