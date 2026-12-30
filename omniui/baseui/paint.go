package baseui

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/herlanai/omnigo/internal/text/rope"
	"github.com/herlanai/omnigo/omniui/baseui/internal/paintcmd"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// Painter is a clipped drawing context, also usable by Go-only extensions.
// Coordinates are logical pixels; RenderScaled maps them to physical pixels.
type Painter struct {
	surface        *Surface
	batch          *paintBatch
	textScratch    *cpuText
	image          *image.RGBA
	backdrop       *image.RGBA
	clip           Rect
	decorationClip Rect
	face           font.Face
	now            time.Duration
	theme          Theme
	scale          float64
	focused        bool
	pointerBlocked bool
}

// One clipped image header and one uniform per CPU frame. A nested render
// gets its own scratch and no caller-owned pixel buffer survives the frame.
type cpuText struct {
	dst image.RGBA
	src image.Uniform
	ink color.NRGBA
}

func (t *cpuText) source(c color.NRGBA) *image.Uniform {
	t.ink = c
	t.src.C = &t.ink
	return &t.src
}

// Clip returns the current logical drawing bounds for virtualized custom painting.
func (p *Painter) Clip() Rect { return p.clip }

// Scale is the number of output pixels per logical pixel for this frame.
func (p *Painter) Scale() float64 {
	if p.scale == 0 {
		return 1
	}
	return p.scale
}

// PointerPosition samples the last known pointer in surface coordinates.
// It does not capture input, register a listener, or schedule a redraw.
// Inactive, disabled, read-only and modal-blocked content receives no sample.
func (p *Painter) PointerPosition() (x, y float64, ok bool) {
	s := p.surface
	if s == nil || s.inactive || !s.pointerKnown || p.pointerBlocked {
		return 0, 0, false
	}
	return s.pointerX, s.pointerY, true
}

// Focused reports whether this control owns focus in an active window.
func (p *Painter) Focused() bool { return p.focused }

// Clipped returns a drawing context limited to the intersection with bounds.
// Like Painter itself, the result must not be retained beyond the paint call.
func (p *Painter) Clipped(bounds Rect) *Painter {
	q := *p
	q.clip = intersect(p.clip, bounds)
	q.decorationClip = Rect{}
	return &q
}

func (p *Painter) Now() time.Duration { return p.now }
func (p *Painter) Theme() Theme       { return p.theme }

// raster evaluates coverage once per pixel, so translucent strokes do not
// darken at overlapping samples. Geometry and clipping remain in DIP.
func (p *Painter) raster(r Rect, c color.NRGBA, distance func(float64, float64) float64) {
	if c.A == 0 {
		return
	}
	p.rasterShade(r, distance, func(float64, float64) color.NRGBA { return c })
}
func (p *Painter) rasterShade(r Rect, distance func(float64, float64) float64, shade func(float64, float64) color.NRGBA) {
	if p.batch != nil {
		p.shadeTexture(r, distance, shade, roundedSpan{})
		return
	}
	p.rasterShadeOutside(r, distance, shade, image.Rectangle{})
}

// skip contains whole pixels already filled, or known to be outside a stroke.
// Edge pixels still use the same coverage/blending path at every DPI.
func (p *Painter) rasterShadeOutside(r Rect, distance func(float64, float64) float64, shade func(float64, float64) color.NRGBA, skip image.Rectangle) {
	p.rasterSpans(r, distance, shade, roundedSpan{bounds: skip})
}
func (p *Painter) rasterSpans(r Rect, distance func(float64, float64) float64, shade func(float64, float64) color.NRGBA, span roundedSpan) {
	if !finite(r.X) || !finite(r.Y) || !finite(r.W) || !finite(r.H) || r.W <= 0 || r.H <= 0 {
		return
	}
	if p.batch != nil {
		p.batch.barrier()
	}
	scale := p.scale
	if scale == 0 {
		scale = 1
	}
	area := intersect(r.inset(-1/scale), p.clip)
	xmin, xmax := max(p.image.Rect.Min.X, int(math.Floor(area.X*scale))), min(p.image.Rect.Max.X, int(math.Ceil((area.X+area.W)*scale)))
	ymin, ymax := max(p.image.Rect.Min.Y, int(math.Floor(area.Y*scale))), min(p.image.Rect.Max.Y, int(math.Ceil((area.Y+area.H)*scale)))
	clipLeft, clipRight := p.clip.X*scale, (p.clip.X+p.clip.W)*scale
	clipTop, clipBottom := p.clip.Y*scale, (p.clip.Y+p.clip.H)*scale
	var seed []byte
	for y := ymin; y < ymax; y++ {
		lo, hi := span.row(y)
		if span.fill.A == 255 && hi > lo {
			at := p.image.PixOffset(lo, y)
			line := p.image.Pix[at : at+4*(hi-lo)]
			if len(seed) >= len(line) {
				copy(line, seed)
			} else {
				for i := 0; i < len(line); i += 4 {
					line[i], line[i+1], line[i+2], line[i+3] = span.fill.R, span.fill.G, span.fill.B, 255
				}
				seed = line
			}
		} else if span.fill.A != 0 && hi > lo {
			at := p.image.PixOffset(lo, y)
			blendSolidSpan(p.image.Pix[at:at+4*(hi-lo)], span.fill)
		}
		cy := max(0, min(float64(y+1), clipBottom)-max(float64(y), clipTop))
		for x := xmin; x < xmax; x++ {
			if x >= lo && x < hi {
				x = hi - 1
				continue
			}
			px, py := (float64(x)+.5)/scale, (float64(y)+.5)/scale
			// Fractional clip coverage prevents painting beyond an ancestor's edge.
			cx := max(0, min(float64(x+1), clipRight)-max(float64(x), clipLeft))
			coverage := max(0, min(1, .5-distance(px, py)*scale))
			if coverage == 0 || cx == 0 || cy == 0 {
				continue
			}
			c := shade(px, py)
			alpha := float64(c.A) / 255 * coverage * cx * cy
			if alpha == 0 {
				continue
			}
			at := p.image.PixOffset(x, y)
			if alpha == 1 {
				p.image.Pix[at], p.image.Pix[at+1], p.image.Pix[at+2], p.image.Pix[at+3] = c.R, c.G, c.B, 255
				continue
			}
			// Mirrored fractional edges can straddle the same half-byte tie
			// by a few floating-point ulps. Round those ties consistently.
			const tieEpsilon = 1e-9
			for i, v := range [3]uint8{c.R, c.G, c.B} {
				p.image.Pix[at+i] = uint8(math.Round(float64(v)*alpha + float64(p.image.Pix[at+i])*(1-alpha) + tieEpsilon))
			}
			p.image.Pix[at+3] = uint8(math.Round(255*alpha + float64(p.image.Pix[at+3])*(1-alpha) + tieEpsilon))
		}
	}
}
func roundedDistance(r Rect, radius, x, y float64) float64 {
	radius = max(0, min(radius, min(r.W, r.H)/2))
	dx := math.Abs(x-r.X-r.W/2) - r.W/2 + radius
	dy := math.Abs(y-r.Y-r.H/2) - r.H/2 + radius
	// Away from a corner the distance is axis-aligned: no square root needed.
	if dx <= 0 || dy <= 0 {
		return max(dx, dy) - radius
	}
	return math.Hypot(dx, dy) - radius
}
func (p *Painter) Fill(r Rect, c color.NRGBA, radius float64) {
	if !finite(radius) {
		return
	}
	if c.A == 0 {
		return
	}
	if p.batch != nil {
		p.shape(r, corners(radius), 0, c)
		return
	}
	if radius == 0 && c.A == 255 && p.fillOpaqueRect(r, c) {
		return
	}
	skip := p.interior(r, radius)
	skip.fill = c
	p.rasterSpans(r, func(x, y float64) float64 { return roundedDistance(r, radius, x, y) }, func(float64, float64) color.NRGBA { return c }, skip)
}

// Stroke draws a rounded border inside r without filling its interior.
func (p *Painter) Stroke(r Rect, c color.NRGBA, radius, width float64) {
	if !finite(radius) || !finite(width) || width <= 0 {
		return
	}
	if c.A == 0 {
		return
	}
	if p.batch != nil {
		p.shape(r, corners(radius), width, c)
		return
	}
	p.stroke(r, radius, width, func(float64, float64) color.NRGBA { return c })
}

// ShadeStroke draws the same inside border as Stroke, evaluating shade only
// on covered pixels. u and v are normalized coordinates within r.
func (p *Painter) ShadeStroke(r Rect, radius, width float64, shade func(u, v float64) color.NRGBA) {
	if !finite(radius) || !finite(width) || width <= 0 || shade == nil {
		return
	}
	p.stroke(r, radius, width, func(x, y float64) color.NRGBA {
		return shade(max(0, min(1, (x-r.X)/r.W)), max(0, min(1, (y-r.Y)/r.H)))
	})
}

func (p *Painter) stroke(r Rect, radius, width float64, shade func(float64, float64) color.NRGBA) {
	inner := r.inset(width)
	skip := p.interior(inner, max(0, radius-width))
	distance := func(x, y float64) float64 {
		outer := roundedDistance(r, radius, x, y)
		if inner.W == 0 || inner.H == 0 {
			return outer
		}
		return max(outer, -roundedDistance(inner, max(0, radius-width), x, y))
	}
	if p.batch != nil {
		p.shadeTexture(r, distance, shade, skip)
		return
	}
	p.rasterSpans(r, distance, shade, skip)
}

func (p *Painter) Line(x1, y1, x2, y2, width float64, c color.NRGBA) {
	if !finite(x1) || !finite(y1) || !finite(x2) || !finite(y2) || !finite(width) || width <= 0 {
		return
	}
	dx, dy := x2-x1, y2-y1
	length := math.Hypot(dx, dy)
	if !finite(length) {
		return
	}
	if p.batch != nil {
		p.segment(x1, y1, x2, y2, width, c)
		return
	}
	r := Rect{min(x1, x2) - width/2, min(y1, y2) - width/2, math.Abs(dx) + width, math.Abs(dy) + width}
	p.raster(r, c, func(x, y float64) float64 {
		along := 0.
		if length > 0 {
			along = max(0, min(length, (x-x1)*(dx/length)+(y-y1)*(dy/length)))
		}
		if length == 0 {
			return math.Hypot(x-x1, y-y1) - width/2
		}
		return math.Hypot(x-x1-along*dx/length, y-y1-along*dy/length) - width/2
	})
}

// CenteredText fits one line in bounds using the current control's face.
func (p *Painter) CenteredText(bounds Rect, text string, c color.NRGBA) {
	if bounds.W <= 0 || bounds.H <= 0 || text == "" {
		return
	}
	scale := p.scale
	if scale <= 0 {
		scale = 1
	}
	width := func(s string) float64 { return float64(font.MeasureString(p.face, s)) / 64 / scale }
	text = fitLabel(text, bounds.W, width)
	metrics := p.face.Metrics()
	baseline := bounds.Y + bounds.H/2 + float64(metrics.Ascent-metrics.Descent)/128/scale
	p.Clipped(bounds).Text(bounds.X+(bounds.W-width(text))/2, baseline, text, c)
}

func (p *Painter) Text(x, y float64, text string, c color.NRGBA) {
	if text == "" {
		return
	}
	scale := p.scale
	if scale == 0 {
		scale = 1
	}
	// Don't canonicalize inverted edges. A fractional clip may contain
	// no whole pixels, in which case swapping the edges would leak ink.
	clip := image.Rectangle{
		Min: image.Pt(int(math.Ceil(p.clip.X*scale)), int(math.Ceil(p.clip.Y*scale))),
		Max: image.Pt(int(math.Floor((p.clip.X+p.clip.W)*scale)), int(math.Floor((p.clip.Y+p.clip.H)*scale))),
	}.Intersect(p.image.Bounds())
	if clip.Empty() {
		return
	}
	dot := fixed.Point26_6{X: fixed.Int26_6(math.Round(x * scale * 64)), Y: fixed.Int26_6(math.Round(y * scale * 64))}
	if p.batch != nil {
		p.glyphs(dot, clip, text, c)
		return
	}
	t := p.textScratch
	if t == nil {
		t = &cpuText{}
	}
	t.dst = image.RGBA{Pix: p.image.Pix[p.image.PixOffset(clip.Min.X, clip.Min.Y):], Stride: p.image.Stride, Rect: clip}
	if c.A == 255 {
		t.drawOpaque(p.face, dot, text, c)
		return
	}
	d := font.Drawer{Dst: &t.dst, Src: t.source(c), Face: p.face, Dot: dot}
	d.DrawString(text)
}

func blend(a, b color.NRGBA, t float64) color.NRGBA {
	return color.NRGBA{uint8(float64(a.R)*(1-t) + float64(b.R)*t), uint8(float64(a.G)*(1-t) + float64(b.G)*t), uint8(float64(a.B)*(1-t) + float64(b.B)*t), uint8(float64(a.A)*(1-t) + float64(b.A)*t)}
}

// Render returns a newly owned image. Call only when content/input/animation
// changes; stable surfaces do not schedule timers or render themselves.
func (s *Surface) Render() (*image.RGBA, error) { return s.RenderScaled(1, nil) }

// RenderScaled rasterizes in physical pixels without changing layout, hit
// testing or accessibility bounds. suppliedFace, if provided, must be sized at
// theme.FontSize*scale and remains caller-owned. Custom-font surfaces require
// this face for scales other than 1; the default font is scaled automatically.
func (s *Surface) RenderScaled(scale float64, suppliedFace font.Face) (*image.RGBA, error) {
	return s.renderScaled(scale, suppliedFace, nil, false)
}

// RenderScaledInto redraws into a caller-owned, tightly packed RGBA frame with
// origin (0,0) and dimensions ceil(surface size * scale). It does not retain dst.
// Call on the UI goroutine, after previous consumers finish reading the frame.
// On a painting error dst may be partially drawn. Render/RenderScaled continue
// to return independently owned images for consumers that need snapshots.
func (s *Surface) RenderScaledInto(dst *image.RGBA, scale float64, suppliedFace font.Face) error {
	if dst == nil {
		return errors.New("baseui: nil render target")
	}
	_, err := s.renderScaled(scale, suppliedFace, dst, false)
	return err
}

// RenderWindow paints to the active native target without reserving a CPU
// framebuffer. A nil image indicates direct presentation. If no such target
// is bound, the returned image contains the fallback pixels. Call only on the
// owning UI goroutine. Use RenderScaled for independent offscreen images.
func (s *Surface) RenderWindow(scale float64) (*image.RGBA, error) {
	return s.renderScaled(scale, nil, nil, true)
}

func (s *Surface) renderScaled(scale float64, suppliedFace font.Face, img *image.RGBA, window bool) (*image.RGBA, error) {
	if s.closed {
		return nil, errors.New("baseui: closed surface")
	}
	if !finite(scale) || scale <= 0 || scale > 8 {
		return nil, errors.New("baseui: invalid render scale")
	}
	w, h := math.Ceil(float64(s.width)*scale), math.Ceil(float64(s.height)*scale)
	if w > 16384 || h > 16384 || w*h > 64_000_000 {
		return nil, errors.New("baseui: scaled surface exceeds pixel budget")
	}
	if img != nil && (img.Rect != image.Rect(0, 0, int(w), int(h)) || img.Stride != int(w)*4 || len(img.Pix) < int(w)*int(h)*4) {
		return nil, errors.New("baseui: render target dimensions or storage mismatch")
	}
	face := suppliedFace
	if face == nil {
		face = s.face
		if scale != 1 {
			if !s.ownedFace {
				return nil, errors.New("baseui: scaled rendering requires a scaled custom font face")
			}
			face = s.rasterFace(textFaceKey{size: s.theme.FontSize, family: s.theme.FontFamily}, scale)
		}
	}
	var batch *paintBatch
	var textScratch *cpuText
	var prior richPaintRun
	// Decide before painting so a high-DPI resize never repeats Canvas callbacks.
	renderer := s.renderer
	if bounded, ok := renderer.(interface{ SupportsControlSize(width, height int) bool }); ok && !bounded.SupportsControlSize(int(w), int(h)) {
		renderer = nil
	}
	if img == nil {
		bounds := image.Rect(0, 0, int(w), int(h))
		if target, ok := renderer.(interface{ DirectWindowActive() bool }); window && ok && target.DirectWindowActive() {
			img = &image.RGBA{Rect: bounds, Stride: 4 * int(w)}
		} else {
			img = image.NewRGBA(bounds)
		}
	}
	if renderer != nil {
		batch = &paintBatch{renderer: renderer, dst: img, glyphs: s.glyphScratch}
		s.glyphScratch = nil
		batch.frame = s.renderScratch
		prior, s.richScratch = s.richScratch, richPaintRun{}
		s.renderScratch = paintcmd.Frame{}
		defer func() {
			clear(batch.frame.Commands)
			if !s.closed && s.renderer != nil && cap(batch.frame.Atlas) <= 8<<20 {
				if batch.glyphs != nil {
					clear(batch.glyphs[:])
					s.glyphScratch = batch.glyphs
				}
				if batch.resume && batch.err == nil && batch.rich.revision == s.accessRevision {
					s.richScratch = batch.rich
				}
				s.renderScratch = paintcmd.Frame{Commands: batch.frame.Commands[:0], Atlas: batch.frame.Atlas[:0]}
			}
		}()
		batch.frame.Background = color.RGBAModel.Convert(s.theme.Background).(color.RGBA)
	} else {
		textScratch = &cpuText{}
		draw.Draw(img, img.Bounds(), textScratch.source(s.theme.Background), image.Point{}, draw.Src)
	}
	// Each Painter is borrowed only until its drawing callback returns.
	var p Painter
	// A styled face changes only this draw call. Borrow one scratch copy
	// per render, including when nested renders run inside callbacks.
	var styled *Surface
	active := batch
	var layer *overlayLayer
	for i := 0; i < len(s.entries); i++ {
		entry := s.entries[i]
		if len(s.arrivals) > 0 {
			if layer != nil && (overlay(entry.element) || !s.within(entry.element.id, layer.id)) {
				layer.composite(img)
				layer = nil
			}
			if layer == nil {
				layer = s.enteringLayer(entry, img.Rect, scale)
			}
			entry = s.revealEntry(entry)
		}
		// Stacked backdrop filters otherwise upload and read back the entire
		// framebuffer for each control. Finish the stack in the readable image
		// after repeated snapshots, then submit the result once for presentation.
		if active != nil && (active.snapshots >= 2 || layer != nil) {
			if err := active.flush(); err != nil {
				return nil, err
			}
			active = nil
			textScratch = &cpuText{}
		}
		if batch != nil && !batch.barrierSeen {
			if batch.rich.end == i && i > 0 {
				batch.finishRichRun()
			}
			if entry.element.cullPaint && batch.rich.end == 0 && len(batch.frame.Atlas) == 0 {
				if end := s.beginRichRun(batch, prior, i, scale); end > i {
					i = end - 1
					continue
				}
			}
		}
		// Ordinary clipped controls cannot contribute pixels. Preserve callbacks,
		// overlays and focus decoration whose ink can extend outside their box.
		if (entry.clip.W <= 0 || entry.clip.H <= 0) && !overlay(entry.element) && (entry.element.paint == nil || entry.element.cullPaint && entry.element.surfacePainter == nil) && !(s.focusVisible && s.within(s.focus, entry.element.id)) {
			continue
		}
		if entry.element.kind == ModalKind && !entry.element.passive {
			p := Painter{batch: active, image: img, clip: Rect{W: float64(s.width), H: float64(s.height)}, face: face, now: s.now, theme: s.theme, scale: scale}
			shade := color.NRGBA{0, 0, 0, 100}
			if entry.element.backdrop != nil {
				shade = *entry.element.backdrop
			}
			shade.A = uint8(float64(shade.A) * s.arrival(entry.element.id))
			if err := guarded(func() {
				if filter := entry.element.backdropFilter; filter != nil {
					filter(&p, p.clip)
				}
				p.Fill(p.clip, shade, 0)
			}); err != nil {
				return nil, err
			}
		}
		entryFace := face
		if s.ownedFace && (entry.element.fontSize != 0 || entry.element.fontWeight >= 500 || entry.element.role == "note" || entry.element.monospace || entry.element.fontFamily != "") {
			size := entry.element.fontSize
			if size == 0 {
				size = s.theme.FontSize
				if entry.element.kind == TextKind && entry.element.role == "note" {
					size = max(6, size-1)
				}
			}
			family := s.theme.FontFamily
			if entry.element.fontFamily != "" {
				family = entry.element.fontFamily
			}
			if entry.element.codeConfig != nil {
				family = entry.element.codeConfig.FontFamily
			}
			key := textFaceKey{size: size, weight: textWeight(entry.element), mono: entry.element.monospace, family: family}
			if scale == 1 {
				entryFace = s.elementFace(entry.element)
			} else {
				entryFace = s.rasterFace(key, scale)
			}
		}
		p = Painter{surface: s, batch: active, textScratch: textScratch, image: img, clip: entry.clip, face: entryFace, now: s.now, theme: s.theme, scale: scale, focused: !s.inactive && s.focus == entry.element.id, pointerBlocked: entry.disabled || entry.element.readOnly || !s.inScope(entry)}
		if layer != nil {
			p.image, p.backdrop = layer.pixels, img
		}
		target := s
		if metrics := s.elementFace(entry.element); metrics != s.face {
			if styled == nil {
				styled = new(Surface)
			}
			*styled = *s
			styled.face = metrics
			target = styled
		}
		if err := guarded(func() { target.drawElement(&p, entry) }); err != nil {
			return nil, err
		}
	}
	if layer != nil {
		layer.composite(img)
	}
	if batch != nil {
		if active == nil {
			if target, ok := renderer.(interface{ DirectWindowActive() bool }); ok && !target.DirectWindowActive() {
				return img, nil
			}
			if err := guarded(batch.begin); err != nil {
				return nil, err
			}
		}
		if batch.rich.end == len(s.entries) {
			batch.finishRichRun()
		}
		batch.frame.Final = true
		if err := batch.flush(); err != nil {
			return nil, err
		}
	}
	if img.Pix == nil {
		return nil, nil
	}
	return img, nil
}

func (s *Surface) drawElement(p *Painter, item entry) {
	e, r, t := item.element, item.bounds, s.theme
	if e.otpLength > 0 {
		s.drawOTP(p, item)
		return
	}
	fg, bg, border := t.Text, t.Surface, t.Border
	if e.menuStyled && e.kind == PopupKind && t.MenuStyle != nil {
		bg = t.MenuStyle.Background
		border = t.MenuStyle.Border
	}
	if e.mutedText {
		fg = t.MutedText
	}
	if e.textColor != nil {
		fg = *e.textColor
	}
	for ancestor := e.id; len(s.hoverCandidates) > 0 && ancestor != ""; {
		a := s.entries[s.index[ancestor]]
		if a.element.hoverOptions != nil && a.element.hoverOptions.tooltip && a.element.variant != Secondary {
			fg, bg, border = t.Background, t.Text, t.Text
			break
		}
		ancestor = a.parent
	}
	if item.disabled && e.kind != ButtonKind && e.kind != BadgeKind {
		fg = blend(fg, t.Background, .5)
	}
	if e.kind == InputKind || e.kind == TextareaKind || e.inputGroup {
		bg = t.Border
		bg.A = 77
		if t.Style != StyleMaia && t.Background.R > 127 {
			bg = t.Surface
		}
	}
	if !item.disabled && (e.kind == InputKind || e.kind == TextareaKind || e.inputGroup) {
		if s.hover == e.id {
			border = blend(t.Border, t.Text, .2)
		}
		if s.focus == e.id || e.inputGroup && s.within(s.focus, e.id) {
			border = t.Focus
		}
	}
	if e.invalid {
		border = t.Danger
	}
	radius := controlRadius(t, e)
	focusRect, focusRadius := r, radius
	if e.surfacePainter != nil && containsFace(item.clip, r) {
		p.decorationClip = item.paintClip
	}
	shape := func(part SurfacePart, bounds Rect, radius float64, fill, border color.NRGBA) {
		if e.surfacePainter != nil && e.surfacePainter(p, SurfaceAppearance{
			First:      item.parent == "" || len(s.entries[s.index[item.parent]].element.children) == 0 || s.entries[s.index[item.parent]].element.children[0].id == e.id,
			Disclosure: e.disclosureMark, Expanded: e.expanded,
			FocusWithin: s.within(s.focus, e.id),
			HoverWithin: !item.disabled && s.within(s.hover, e.id), PressWithin: s.pressWithin(e), Arrival: s.arrival(e.id),
			Selection: s.selectionPosition(e), Pressure: s.pressure(e), PointerX: s.pointerX, Indicator: s.indicator(item),
			Part: part, Kind: e.kind, Bounds: bounds, Radius: radius, Fill: fill, Border: border,
			Variant: e.variant, Hovered: !item.disabled && s.hover == e.id,
			Pressed: !item.disabled && !e.readOnly && s.pressed == e.id,
			Focused: s.focus == e.id, Disabled: item.disabled, ReadOnly: e.readOnly,
			Checked: e.checked || e.mixed, Selected: e.selected, Invalid: e.invalid,
		}) {
			return
		}
		// A custom popup painter owns its silhouette and elevation, including
		// transparent viewports that display independently shaded children.
		if e.kind == ModalKind || e.kind == PopupKind {
			q := *p
			q.clip = item.paintClip
			if fill.A == 255 {
				q.raisedShadow(r, radius, 8, 4, 22)
				q.raisedShadow(r, radius, 2, 1, 24)
			} else {
				q.Shadow(r, radius, 6, 3, color.NRGBA{0, 0, 0, 20})
			}
		}
		if e.kind == CardKind && e.flat {
			p.Fill(r, fill, radius)
			return
		}
		if e.joinStart || e.joinEnd {
			radii := item.groupRadii(radius)
			p.FillCorners(bounds, fill, radii)
			q := *p
			if e.joinStart && !e.invalid {
				clip := bounds
				clip.W = max(0, clip.W-1)
				if !item.rtl {
					clip.X++
				}
				q.clip = intersect(clip, p.clip)
			}
			q.StrokeCorners(bounds, border, radii, 1)
			return
		}
		if !item.disabled && fill.A == 255 && e.surfacePainter == nil {
			q := *p
			q.clip = item.paintClip
			// Never cast a full silhouette through a clipped face.
			if item.clip != r {
				q.clip = item.clip
			}
			switch {
			case part == SurfaceThumb:
				q.raisedShadow(bounds, radius, 1.25, 1, 64)
			case e.kind == CardKind:
				q.raisedShadow(bounds, radius, 2, 1, 15)
			case e.kind == ButtonKind && s.pressed != e.id && (e.role == "tab" && e.selected || e.role == "button" && (e.variant == Primary || e.variant == Secondary)):
				q.raisedShadow(bounds, radius, 1.5, 1, 23)
			}
		}
		p.Fill(bounds, fill, radius)
		p.Stroke(bounds, border, radius, 1)
	}
	frame := func(fill color.NRGBA) { shape(SurfaceBody, r, radius, fill, border) }
	label := func(text string, x float64) {
		if e.kind == BadgeKind {
			x += (1 - s.arrival(e.id)) * r.W
		}
		p.Text(x, r.Y+(r.H-float64(s.face.Metrics().Height.Ceil()))/2+float64(s.face.Metrics().Ascent.Ceil()), text, fg)
	}
	if (e.kind == RowKind || e.kind == ColumnKind || e.kind == ScrollKind || e.kind == SplitKind || e.kind == CustomKind || e.kind == TextKind || e.kind == SeparatorKind) && e.surfacePainter != nil {
		shape(SurfaceBody, r, radius, color.NRGBA{}, color.NRGBA{})
	}
	switch e.kind {
	case RowKind:
		if e.role == "tablist" {
			shape(SurfaceBody, r, controlRadius(t, &Element{kind: ButtonKind}), t.Muted, color.NRGBA{})
		}
		if e.role == "row" && e.selected {
			p.Fill(r, t.Selection, 4)
		}
		if e.role == "row" && e.variant == Secondary && !e.selected {
			p.Fill(r, blend(t.Surface, t.Muted, .35), 4)
		}
		if e.inputGroup {
			frame(bg)
		}
	case CardKind, ModalKind, PopupKind:
		if e.variant == Secondary {
			bg = t.Muted
		}
		frame(bg)
	case ScrollKind:
		hidden := e.autoHideScrollbars && !e.keepScrollbars && s.scrollDrag != e.id && !s.within(s.hover, e.id)
		if hidden && (e.scrollDecor == nil || len(e.scrollDecor.marks) == 0) {
			break
		}
		for _, horizontal := range []bool{false, true} {
			if horizontal && (!e.horizontal || hidden) {
				continue
			}
			track, thumb := s.scrollbar(item, horizontal)
			if thumb.W == 0 || thumb.H == 0 {
				continue
			}
			if hidden {
				paintScrollMarks(p, track, e.scrollDecor.marks, item.disabled)
				continue
			}
			p.Fill(track, t.Muted, 3)
			c := t.MutedText
			if t.Scrollbar.A > 0 {
				c = t.Scrollbar
			}
			if item.disabled {
				c = blend(c, t.Background, .5)
			}
			p.Fill(thumb, c, 3)
			if !horizontal && e.scrollDecor != nil {
				paintScrollMarks(p, track, e.scrollDecor.marks, item.disabled)
			}
		}
	case TextKind:
		if e.role == "alert" {
			fg = t.Danger
		}
		if e.role == "note" {
			fg = t.MutedText
		}
		one := [1]string{e.text}
		lines := one[:]
		if e.wrap || strings.Contains(e.text, "\n") {
			lines = s.textLines(e, max(0, r.W-e.textIndent))
		}
		top := r.Y
		if e.height > 0 {
			top += max(0, (r.H-s.lineHeight()*float64(len(lines)))/2)
			// Fixed-height text uses symmetric leading, matching button labels.
			top += (s.lineHeight() - float64(s.face.Metrics().Height.Ceil())) / 2
		}
		for i, line := range lines {
			if !e.wrap {
				line = fitLabel(line, max(0, r.W-e.textIndent), s.textWidth)
			}
			x := r.X + e.textIndent
			if e.centerText {
				x += max(0, (r.W-e.textIndent-s.textWidth(line))/2)
			}
			p.Text(x, top+float64(s.face.Metrics().Ascent.Ceil())+float64(i)*s.lineHeight(), line, fg)
		}
	case SeparatorKind:
		p.Fill(r, t.Border, 0)
	case ButtonKind, BadgeKind:
		switch e.variant {
		case Primary:
			bg = t.Accent
			fg = t.AccentText
			border = bg
		case Outline:
			bg = t.Surface
			if t.Style == StyleMaia {
				bg = t.Border
				bg.A = 77
			}
		case Secondary:
			bg = t.Muted
			border = bg
		case Link:
			bg = color.NRGBA{}
			border = bg
			fg = t.Accent
		case Ghost:
			bg = color.NRGBA{}
			border = bg
		case Destructive:
			bg = t.Danger
			bg.A = 26
			if t.Background.R < 128 {
				bg.A = 51
			}
			fg = t.Danger
			border = color.NRGBA{}
		}
		if e.role == "kbd" {
			bg = t.Surface
			border = t.Border
			fg = t.MutedText
		}
		if e.selected {
			bg = t.Selection
			fg = t.Text
			border = color.NRGBA{}
		}
		if e.selected && (e.role == "option" || strings.HasPrefix(e.role, "menuitem")) && t.BoldMenus {
			bg, fg = t.Accent, t.AccentText
		}
		if e.selected && strings.HasPrefix(e.role, "menuitem") && !t.BoldMenus {
			bg = t.Hover
			fg = t.Text
			border = color.NRGBA{}
		}
		if e.selected && e.role == "gridcell" {
			bg, fg, border = t.Accent, t.AccentText, color.NRGBA{}
		}
		if e.role == "tab" {
			border = color.NRGBA{}
			fg = t.MutedText
			if e.selected {
				bg = t.Surface
				fg = t.Text
			}
		}
		if s.hover == e.id && !item.disabled && e.variant != Link && !e.selected {
			switch e.variant {
			case Primary:
				bg = t.Accent
				bg.A = 204
			case Outline:
				bg = t.Hover
			case Secondary:
				bg = blend(t.Muted, t.Text, .05)
			case Ghost:
				bg = t.Hover
			case Destructive:
				bg = t.Danger
				bg.A = 51
				if t.Background.R < 128 {
					bg.A = 77
				}
			}
		}

		menuRow := e.role == "option" || strings.HasPrefix(e.role, "menuitem")
		if menuRow && !item.disabled && (e.selected || e.expanded || s.focus == e.id || s.hover == e.id) {
			bg, fg, border = t.Hover, t.Text, color.NRGBA{}
			if t.BoldMenus {
				bg, fg = t.Accent, t.AccentText
			}
		}

		if menuRow && e.menuStyled && t.MenuStyle != nil {
			fg = t.Text
			border = color.NRGBA{}
			bg = color.NRGBA{}
			if !item.disabled && (e.selected || e.expanded || s.focus == e.id || s.hover == e.id) {
				bg = t.MenuStyle.Hover
			}
		}
		if s.pressed == e.id && !item.disabled && e.variant != Link {
			bg = blend(bg, fg, .16)
		}
		if e.inlineLink {
			fg = t.MutedText
			if s.hover == e.id {
				fg = t.Text
			}
		}
		if item.disabled {
			bg.A = uint8(float64(bg.A) * .5)
			fg.A = uint8(float64(fg.A) * .5)
			border.A = uint8(float64(border.A) * .5)
		}

		if e.invalid {
			border = t.Danger
		}
		frame(bg)
		// Fit before positioning so RTL and centered labels use the visible width.
		layoutLabel := func(value string) (string, float64) {
			leading, trailing := 2., 2.
			if e.inlineLink {
				leading, trailing = 0, 0
			} else if e.alignStart {
				leading, trailing = 12+e.textIndent, 12
				if e.submenu || e.disclosureMark || e.optionMark {
					trailing = 28
				}
			}
			if e.iconSource != nil && !e.alignStart && e.textIndent > 0 {
				text := fitLabel(value, max(0, r.W-leading-trailing-e.textIndent), s.textWidth)
				x := r.X + (r.W-s.textWidth(text)-e.textIndent)/2
				if !item.rtl {
					x += e.textIndent
				}
				return text, x
			}
			text := fitLabel(value, max(0, r.W-leading-trailing), s.textWidth)
			if e.alignStart || e.inlineLink {
				if item.rtl {
					return text, r.X + r.W - leading - s.textWidth(text)
				}
				return text, r.X + leading
			}
			return text, r.X + (r.W-s.textWidth(text))/2
		}
		if e.disclosureMark || e.optionMark && e.selected {
			cx, cy := r.X+r.W-15, r.Y+r.H/2
			if item.rtl {
				cx = r.X + 15
			}
			if e.disclosureMark {
				paintChevron(p, cx, cy, e.expanded, item.rtl, fg)
			} else {
				p.Line(cx-4, cy, cx-1, cy+3, 1.5, fg)
				p.Line(cx-1, cy+3, cx+5, cy-4, 1.5, fg)
			}
		}
		if e.role == "menuitemradio" && e.checked {
			x := r.X + 16
			if item.rtl {
				x = r.X + r.W - 16
			}
			p.Fill(Rect{x - 3.5, r.Y + r.H/2 - 3.5, 7, 7}, fg, 3.5)
		}
		if e.role == "menuitemcheckbox" && e.checked {
			cx, cy := r.X+16, r.Y+r.H/2
			if item.rtl {
				cx = r.X + r.W - 16
			}
			p.Line(cx-4, cy, cx-1, cy+3, 1.5, fg)
			p.Line(cx-1, cy+3, cx+5, cy-4, 1.5, fg)
		}
		if e.removeMark {
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			const half = 3.25
			p.Line(cx-half, cy-half, cx+half, cy+half, 1.4, fg)
			p.Line(cx-half, cy+half, cx+half, cy-half, 1.4, fg)
		}
		if e.branch {
			cx := r.X + 12 + e.textIndent - 10
			if item.rtl {
				cx = r.X + r.W - 12 - e.textIndent + 10
			}
			paintChevron(p, cx, r.Y+r.H/2, e.expanded, item.rtl, fg)
		}
		if e.submenu {
			cx := r.X + r.W - 12
			if item.rtl {
				cx = r.X + 12
			}
			paintChevron(p, cx, r.Y+r.H/2, false, item.rtl, fg)
		}
		if e.detail != "" {
			text, x := layoutLabel(e.text)
			metrics := s.face.Metrics()
			baseline := r.Y + (r.H-float64(metrics.Height.Ceil()))/2 + float64(metrics.Ascent.Ceil())
			halfLine := s.lineHeight() / 2
			p.Text(x, baseline-halfLine, text, fg)
			detailColor := t.MutedText
			if item.disabled {
				detailColor = blend(detailColor, t.Background, .4)
			}
			detail, dx := layoutLabel(e.detail)
			p.Text(dx, baseline+halfLine, detail, detailColor)
		} else {
			if e.role == "combobox" {
				text := fitLabel(e.text, max(0, r.W-44), s.textWidth)
				x := r.X + 12
				if item.rtl {
					x = r.X + r.W - 12 - s.textWidth(text)
				}
				label(text, x)
				cx := r.X + r.W - 14
				if item.rtl {
					cx = r.X + 14
				}
				paintChevron(p, cx, r.Y+r.H/2, true, false, fg)
			} else {
				label(layoutLabel(e.text))
			}
		}
	case CheckboxKind, RadioKind, SwitchKind:
		box := Rect{r.X, r.Y + (r.H-16)/2, 16, 16}
		corner := t.Radius * 3 / 8
		fill, mark := t.Background, t.AccentText
		if e.checkMarkColor != nil {
			mark = *e.checkMarkColor
		}
		if e.kind == RadioKind {
			corner = 8
		}
		if e.kind == SwitchKind {
			box = Rect{r.X, r.Y + (r.H-18.4)/2, 32, 18.4}
			corner = 9.2
			fill = t.Border
		}
		if e.checkWidth > 0 {
			box = Rect{r.X, r.Y + (r.H-e.checkHeight)/2, e.checkWidth, e.checkHeight}
			corner = box.H / 2
			if e.kind == CheckboxKind {
				corner = box.H * .32
			}
		}
		position := s.selectionPosition(e)
		if item.rtl {
			box.X = r.X + r.W - box.W
		}
		if e.kind != RadioKind {
			fill = blend(fill, t.Accent, position)
			border = blend(border, t.Accent, position)
		}
		if e.invalid {
			border = t.Danger
		}
		if item.disabled {
			fill = blend(fill, t.Background, .5)
			border = blend(border, t.Background, .5)
			mark = blend(mark, t.Background, .5)
		}
		if e.kind == SwitchKind && !e.invalid {
			border = color.NRGBA{}
		}
		shape(SurfaceBody, box, corner, fill, border)
		switch e.kind {
		case SwitchKind:
			travel := position
			if item.rtl {
				travel = 1 - travel
			}
			diameter := 16.
			if e.switchThumb > 0 {
				diameter = e.switchThumb
			}
			diameter = min(box.H, diameter)
			inset := (box.H - diameter) / 2
			x := box.X + inset + (box.W-box.H)*travel
			thumb := t.Text
			if t.Background.R > 127 {
				thumb = t.Background
			}
			thumb = blend(thumb, t.AccentText, position)
			if item.disabled {
				thumb = blend(thumb, t.Background, .5)
			}
			shape(SurfaceThumb, Rect{x, box.Y + inset, diameter, diameter}, diameter/2, thumb, color.NRGBA{})
		case RadioKind:
			if position > 0 {
				dot := t.Accent
				if e.checkMarkColor != nil {
					dot = *e.checkMarkColor
				}
				if item.disabled {
					dot = blend(dot, t.Background, .5)
				}
				p.Fill(box.inset(box.H*(.5-.25*position)), dot, box.H/4)
			}
		default:
			mark.A = uint8(math.Round(float64(mark.A) * position))
			unit := box.H / 16
			if e.mixed || s.selections[e.id].fadingMixed {
				p.Line(box.X+4*unit, box.Y+8*unit, box.X+12*unit, box.Y+8*unit, 1.5*unit, mark)
			} else if position > 0 {
				p.Line(box.X+3*unit, box.Y+8*unit, box.X+6.5*unit, box.Y+11*unit, 1.5*unit, mark)
				p.Line(box.X+6.5*unit, box.Y+11*unit, box.X+12.5*unit, box.Y+5*unit, 1.5*unit, mark)
			}
		}
		focusRect, focusRadius = box, corner
		text := fitLabel(e.text, max(0, r.W-box.W-8), s.textWidth)
		x := box.X + box.W + 8
		if item.rtl {
			x = box.X - 8 - s.textWidth(text)
		}
		label(text, x)
	case InputKind, TextareaKind:
		if e.selectableText {
			s.drawSelectableText(p, item)
			break
		}
		if e.codeConfig != nil {
			s.drawConfiguredCode(p, item)
			break
		}
		if item.disabled {
			bg.A /= 2
			border.A /= 2
		}
		if !e.groupedInput {
			frame(bg)
		}
		if e.codeConfig != nil {
			s.drawConfiguredCode(p, item)
			break
		}
		inputClip := r.inset(8)
		if e.inputInset != nil {
			inputClip = r.inset(min(8, *e.inputInset))
		}
		if e.groupedInput {
			inputClip = Rect{r.X, r.Y + 4, r.W, max(0, r.H-8)}
		}
		p.clip = intersect(p.clip, inputClip)
		b := e.buffer
		document := b.Snapshot()
		anchor, caret := b.Selection()
		markedStart, markedEnd := -1, -1
		if s.focus == e.id && b.composition != "" {
			state, _ := s.NativeText()
			document = rope.New(state.Text)
			anchor = document.RuneOffset(document.FromUTF16(state.Selected.Location))
			caret = document.RuneOffset(document.FromUTF16(state.Selected.Location + state.Selected.Length))
			markedStart = document.RuneOffset(document.FromUTF16(state.Marked.Location))
			markedEnd = document.RuneOffset(document.FromUTF16(state.Marked.Location + state.Marked.Length))
		}
		if e.richEditor != nil {
			s.drawRichEditor(p, item, fg, anchor, caret, markedStart, markedEnd)
			break
		}
		if e.password {
			document = rope.New(maskPassword(document.String()))
		}
		lineHeight := s.lineHeight()
		top := r.Y + codeTextTop(e)
		if e.kind == InputKind {
			top = r.Y + (r.H-lineHeight)/2
		}
		inset := inputTextInset(e)
		x := r.X + inset
		if b.document.Len() == 0 && b.composition == "" && e.placeholder != "" {
			hint := t.MutedText
			if item.disabled {
				hint = blend(hint, t.Background, .5)
			}
			p.Text(x, top+float64(s.face.Metrics().Ascent.Ceil()), e.placeholder, hint)
		}
		scroll := 0.
		if e.kind == InputKind {
			scroll = max(0, s.textWidth(document.Slice(0, document.FromRune(caret)))-(r.W-2*inset))
		}
		// Keep one adjacent line for glyph overhang and composition underlines.
		first := max(0, int(math.Floor((p.clip.Y-top)/lineHeight))-1)
		last := min(document.LineCount(), int(math.Ceil((p.clip.Y+p.clip.H-top)/lineHeight))+1)
		offset := document.RuneOffset(document.LineStart(first))
		for row := first; row < last; row++ {
			line := document.Line(row)
			if editorSpecial(e, line) {
				layout := s.editorLine(e, line)
				if e.kind == InputKind {
					scroll = max(0, layout.stop(caret, b.affinity.trailing).x-(r.W-2*inset))
				}
				y := top + float64(row)*lineHeight
				layout.paintInput(p, x-scroll, y, lineHeight, y+float64(s.face.Metrics().Ascent.Ceil()), b, fg, anchor-offset, caret-offset, markedStart-offset, markedEnd-offset, s.focus == e.id, false)
				offset += layout.n + 1
				continue
			}
			runes := []rune(line)
			start, end := max(0, min(anchor, caret)-offset), min(len(runes), max(anchor, caret)-offset)
			if end > start {
				left := x - scroll + s.textWidth(string(runes[:start]))
				right := x - scroll + s.textWidth(string(runes[:end]))
				p.Fill(Rect{left, top + float64(row)*lineHeight, right - left, lineHeight}, t.Selection, 0)
			}
			baseline := top + float64(row)*lineHeight + float64(s.face.Metrics().Ascent.Ceil())
			if e.codeRows != nil && markedStart < 0 && row < len(e.codeRows) {
				p.Text(r.X+8-scroll, baseline, strconv.Itoa(row+1), t.MutedText)
				tx := x - scroll
				for _, run := range e.codeRows[row] {
					color := fg
					if run.style > 0 {
						color = t.Chart[(run.style-1)%len(t.Chart)]
					}
					p.Text(tx, baseline, run.text, color)
					tx += s.textWidth(run.text)
				}
			} else {
				p.Text(x-scroll, baseline, line, fg)
			}
			if s.focus == e.id && caret >= offset && caret <= offset+len(runes) {
				cx := x - scroll + s.textWidth(string(runes[:caret-offset]))
				p.Fill(Rect{cx, top + float64(row)*lineHeight, 1, lineHeight}, t.Focus, 0)

			}
			if markedStart >= 0 {
				lo, hi := max(0, markedStart-offset), min(len(runes), markedEnd-offset)
				if hi > lo {
					left := x - scroll + s.textWidth(string(runes[:lo]))
					right := x - scroll + s.textWidth(string(runes[:hi]))
					p.Line(left, baseline+2, right, baseline+2, 1, t.Focus)
				}
			}
			offset += len(runes) + 1
		}
	case SliderKind:
		trackHeight, thumbSize := 4., 12.
		if t.Style == StyleMaia {
			trackHeight, thumbSize = 12, 16
		}
		trackRadius, thumbRadius := trackHeight/2, thumbSize/2
		if t.Style == StyleLyra {
			trackRadius, thumbRadius = 0, 0
		}
		track := Rect{r.X + 10, r.Y + r.H/2 - trackHeight/2, max(0, r.W-20), trackHeight}
		if e.sliderThumbWidth > 0 {
			track.X, track.W = r.X, r.W
		}
		shape(SurfaceTrack, track, trackRadius, t.Muted, color.NRGBA{})
		fraction := 0.
		if e.max > e.min {
			fraction = (e.value - e.min) / (e.max - e.min)
		}
		fraction = max(0, min(1, fraction))
		accent := t.Accent
		if item.disabled {
			accent = blend(accent, t.Background, .5)
		}
		value := Rect{track.X, track.Y, track.W * fraction, trackHeight}
		if item.rtl {
			value.X += track.W - value.W
			fraction = 1 - fraction
		}
		shape(SurfaceValue, value, trackRadius, accent, color.NRGBA{})
		thumb := Rect{track.X + track.W*fraction - thumbSize/2, r.Y + r.H/2 - thumbSize/2, thumbSize, thumbSize}
		if e.sliderThumbWidth > 0 {
			w, h := min(e.sliderThumbWidth, r.W), min(e.sliderThumbHeight, r.H)
			thumb = Rect{r.X + (r.W-w)*fraction, r.Y + (r.H-h)/2, w, h}
			thumbRadius = min(w, h) / 2
		}
		shape(SurfaceThumb, thumb, thumbRadius, color.NRGBA{255, 255, 255, 255}, accent)
		focusRect, focusRadius = thumb, thumbRadius
	case ProgressKind:
		shape(SurfaceTrack, r, r.H/2, blend(t.Muted, t.Border, .45), color.NRGBA{})
		value := Rect{r.X, r.Y, r.W * e.value, r.H}
		if item.rtl {
			value.X += r.W - value.W
		}
		accent := t.Accent
		if item.disabled {
			accent = blend(accent, t.Background, .5)
		}
		shape(SurfaceValue, value, r.H/2, accent, color.NRGBA{})
	case SpinnerKind:
		phase := 0.
		if !t.ReduceMotion {
			phase = float64(s.now%time.Second) / float64(time.Second) * 2 * math.Pi
		}
		radius := max(1, min(r.W, r.H)/2-3)
		for i := 0; i < 10; i++ {
			a := phase + float64(i)*2*math.Pi/12
			c := blend(t.Muted, t.Accent, float64(i+1)/10)
			p.Fill(Rect{r.X + r.W/2 + math.Cos(a)*radius - 2, r.Y + r.H/2 + math.Sin(a)*radius - 2, 4, 4}, c, 2)
		}
	case CustomKind:
		if e.split != nil {
			p.Fill(r, t.Muted, 0)
			if e.vertical {
				p.Fill(Rect{r.X + r.W/2 - 12, r.Y + 2, 24, 4}, t.MutedText, 2)
			} else {
				p.Fill(Rect{r.X + 2, r.Y + r.H/2 - 12, 4, 24}, t.MutedText, 2)
			}
		}
		if e.paint != nil {
			e.paint(p, r)
		}
	}
	if e.iconSource != nil {
		box := r
		if e.kind == ButtonKind {
			size := min(e.iconOptions.Size, r.W, r.H)
			box = Rect{r.X + (r.W-size)/2, r.Y + (r.H-size)/2, size, size}
			if !e.alignStart && e.textIndent > 0 {
				label := fitLabel(e.text, max(0, r.W-4-e.textIndent), s.textWidth)
				margin := max(0, (r.W-s.textWidth(label)-e.textIndent)/2)
				box.X = r.X + margin
				if item.rtl {
					box.X = r.X + r.W - margin - size
				}
			}
			if e.alignStart && e.text != "" {
				box.X = r.X + 12
				if item.rtl {
					box.X = r.X + r.W - 12 - size
				}
			}
		}
		c := fg
		if e.iconOptions.Color.A != 0 {
			c = e.iconOptions.Color
			if item.disabled {
				c = blend(c, t.Background, .5)
			}
		}
		stroke := e.iconOptions.StrokeWidth
		if e.iconOptions.AbsoluteStrokeWidth && stroke > 0 {
			_, h := e.iconSource.Size()
			stroke = stroke * h / max(1, box.H)
		}
		if err := p.Icon(e.iconSource, box, c, stroke); err != nil {
			panic(err)
		}
	}
	if e.kind != CustomKind && e.paint != nil {
		q := *p
		if e.decorationOutside {
			q.clip = item.paintClip
		}
		e.paint(&q, r)
	}
	// Composite menu/list rows express keyboard focus through their active fill.
	// A button ring here duplicates that cue and is clipped by the scroll viewport.
	rowFocus := e.role == "option" || strings.HasPrefix(e.role, "menuitem")
	if !e.suppressFocusRing && e.codeConfig == nil && !rowFocus && s.focusVisible && (s.focus == e.id && !e.groupedInput || e.inputGroup && s.within(s.focus, e.id)) && !item.disabled {
		// A composite field may draw one outline around the editor and its
		// accessories. Other buttons in that field keep their own focus cues.
		for parent := item.parent; parent != ""; {
			a := s.entries[s.index[parent]]
			if a.element.suppressFocusRing && a.element.focusTarget == e.id {
				return
			}
			if overlay(a.element) {
				break
			}
			parent = a.parent
		}
		p.clip = item.paintClip
		focus := t.Focus
		if e.invalid {
			focus = t.Danger
		}
		if e.joinStart || e.joinEnd {
			p.clip = item.clip
			p.StrokeCorners(focusRect, focus, item.groupRadii(focusRadius), 2)
			return
		}
		// Keyboard focus sits outside the silhouette, clipped by the parent viewport.
		ring := focus
		ring.A = 128
		outer := Rect{focusRect.X - 3, focusRect.Y - 3, focusRect.W + 6, focusRect.H + 6}
		p.Stroke(outer, ring, focusRadius+3, 3)
		p.Stroke(focusRect, focus, focusRadius, 1)
	}
}

func (item entry) groupRadii(radius float64) [4]float64 {
	left, right := radius, radius
	if item.element.joinStart {
		left = 0
	}
	if item.element.joinEnd {
		right = 0
	}
	if item.rtl {
		left, right = right, left
	}
	return [4]float64{left, right, right, left}
}

// Small control marks are geometry, independent of font glyph coverage.
func paintChevron(p *Painter, x, y float64, down, rtl bool, c color.NRGBA) {
	if down {
		p.Line(x-3, y-1.5, x, y+1.5, 1.5, c)
		p.Line(x, y+1.5, x+3, y-1.5, 1.5, c)
		return
	}
	sign := 1.
	if rtl {
		sign = -1
	}
	p.Line(x-sign*1.5, y-3, x+sign*1.5, y, 1.5, c)
	p.Line(x+sign*1.5, y, x-sign*1.5, y+3, 1.5, c)
}
