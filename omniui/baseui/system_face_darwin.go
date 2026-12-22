//go:build darwin

package baseui

import (
	"image"
	"math"
	"runtime"
	"sync"
	"unicode/utf16"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

type fontPoint struct{ X, Y float64 }
type fontRect struct{ X, Y, W, H float64 }
type fontSize struct{ W, H float64 }

var nativeFontAPI struct {
	attributedCreate                             func(uintptr, int64) uintptr
	attributedReplace                            func(uintptr, fontRange, uintptr)
	attributedSet                                func(uintptr, fontRange, uintptr, uintptr)
	lineCreate                                   func(uintptr) uintptr
	lineWidth                                    func(uintptr, uintptr, uintptr, uintptr) float64
	fontAttribute                                uintptr
	once                                         sync.Once
	ready                                        bool
	retain                                       func(uintptr) uintptr
	release                                      func(uintptr)
	glyphs                                       func(uintptr, *uint16, *uint16, int64) bool
	advances                                     func(uintptr, uint32, *uint16, *fontSize, int64) float64
	bounds                                       func(uintptr, uint32, *uint16, *fontRect, int64) fontRect
	ascent, descent, leading, xHeight, capHeight func(uintptr) float64
	traits                                       func(uintptr, float64, uintptr, uint32, uint32) uintptr
	stringCreate                                 func(uintptr, *uint16, int64) uintptr
	fontForString                                func(uintptr, uintptr, fontRange) uintptr
	draw                                         func(uintptr, *uint16, *fontPoint, int64, uintptr)
	space                                        func() uintptr
	spaceRelease                                 func(uintptr)
	bitmap                                       func(unsafe.Pointer, uintptr, uintptr, uintptr, uintptr, uintptr, uint32) uintptr
	contextRelease                               func(uintptr)
	fill                                         func(uintptr, float64, float64, float64, float64)
	antialias                                    func(uintptr, bool)
	smoothing                                    func(uintptr, bool)
}

type fontRange struct{ Start, Length int64 }

func init() {
	if runtime.GOOS == "ios" {
		platformFallback = func(size float64) font.Face {
			return platformSystemFace("system-ui", 400, size)
		}
	}
}

func loadNativeFontAPI() {
	nativeFontAPI.once.Do(func() {
		defer func() {
			if recover() != nil {
				nativeFontAPI.ready = false
			}
		}()
		framework := "AppKit"
		if runtime.GOOS == "ios" {
			framework = "UIKit"
		}
		_, err := purego.Dlopen("/System/Library/Frameworks/"+framework+".framework/"+framework, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		for _, lib := range []struct {
			path      string
			functions []struct {
				fn   any
				name string
			}
		}{
			{"CoreFoundation", []struct {
				fn   any
				name string
			}{{&nativeFontAPI.retain, "CFRetain"}, {&nativeFontAPI.release, "CFRelease"}, {&nativeFontAPI.stringCreate, "CFStringCreateWithCharacters"}}},
			{"CoreText", []struct {
				fn   any
				name string
			}{{&nativeFontAPI.glyphs, "CTFontGetGlyphsForCharacters"}, {&nativeFontAPI.advances, "CTFontGetAdvancesForGlyphs"}, {&nativeFontAPI.bounds, "CTFontGetBoundingRectsForGlyphs"}, {&nativeFontAPI.ascent, "CTFontGetAscent"}, {&nativeFontAPI.descent, "CTFontGetDescent"}, {&nativeFontAPI.leading, "CTFontGetLeading"}, {&nativeFontAPI.xHeight, "CTFontGetXHeight"}, {&nativeFontAPI.capHeight, "CTFontGetCapHeight"}, {&nativeFontAPI.traits, "CTFontCreateCopyWithSymbolicTraits"}, {&nativeFontAPI.fontForString, "CTFontCreateForString"}, {&nativeFontAPI.draw, "CTFontDrawGlyphs"}}},
			{"CoreGraphics", []struct {
				fn   any
				name string
			}{{&nativeFontAPI.space, "CGColorSpaceCreateDeviceRGB"}, {&nativeFontAPI.spaceRelease, "CGColorSpaceRelease"}, {&nativeFontAPI.bitmap, "CGBitmapContextCreate"}, {&nativeFontAPI.contextRelease, "CGContextRelease"}, {&nativeFontAPI.fill, "CGContextSetRGBFillColor"}, {&nativeFontAPI.antialias, "CGContextSetShouldAntialias"}, {&nativeFontAPI.smoothing, "CGContextSetShouldSmoothFonts"}}},
		} {
			h, err := purego.Dlopen("/System/Library/Frameworks/"+lib.path+".framework/"+lib.path, purego.RTLD_NOW|purego.RTLD_LOCAL)
			if err != nil {
				return
			}
			for _, fn := range lib.functions {
				purego.RegisterLibFunc(fn.fn, h, fn.name)
			}
		}
		ct, _ := purego.Dlopen("/System/Library/Frameworks/CoreText.framework/CoreText", purego.RTLD_NOW|purego.RTLD_LOCAL)
		cf, _ := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_LOCAL)
		purego.RegisterLibFunc(&nativeFontAPI.attributedCreate, cf, "CFAttributedStringCreateMutable")
		purego.RegisterLibFunc(&nativeFontAPI.attributedReplace, cf, "CFAttributedStringReplaceString")
		purego.RegisterLibFunc(&nativeFontAPI.attributedSet, cf, "CFAttributedStringSetAttribute")
		purego.RegisterLibFunc(&nativeFontAPI.lineCreate, ct, "CTLineCreateWithAttributedString")
		purego.RegisterLibFunc(&nativeFontAPI.lineWidth, ct, "CTLineGetTypographicBounds")
		symbol, err := purego.Dlsym(ct, "kCTFontAttributeName")
		if err != nil {
			return
		}
		var copyPointer func(*uintptr, uintptr, uintptr) uintptr
		purego.RegisterLibFunc(&copyPointer, purego.RTLD_DEFAULT, "memcpy")
		copyPointer(&nativeFontAPI.fontAttribute, symbol, unsafe.Sizeof(nativeFontAPI.fontAttribute))
		nativeFontAPI.ready = true
	})
}

type nativeGlyph struct {
	face    uintptr
	owned   bool
	glyph   uint16
	bounds  fontRect
	advance fixed.Int26_6
	ok      bool
}
type nativeMaskKey struct {
	r    rune
	x, y uint8
}
type nativeMask struct {
	mask   *image.Alpha
	offset image.Point
}

// coreTextFace owns one retained font and bounded glyph/mask caches. It uses
// CoreText for both advances and masks, keeping layout and drawing consistent.
// Like other font.Face implementations it is confined to its Surface goroutine.
type coreTextFace struct {
	maskBytes int
	kerns     map[[2]rune]fixed.Int26_6
	face      uintptr
	metrics   font.Metrics
	glyphs    map[rune]nativeGlyph
	masks     map[nativeMaskKey]nativeMask
	closed    bool
}

func platformSystemFace(family string, weight int, size float64) font.Face {
	if family != "system-ui" && family != "system-monospace" {
		return nil
	}
	if size <= 0 || size > 4096 {
		return nil
	}
	loadNativeFontAPI()
	if !nativeFontAPI.ready {
		return nil
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	value := 0.
	switch {
	case weight >= 700:
		value = .4
	case weight >= 600:
		value = .3
	case weight >= 500:
		value = .23
	case weight > 0 && weight <= 300:
		value = -.4
	}
	selector := "systemFontOfSize:weight:"
	if family == "system-monospace" {
		selector = "monospacedSystemFontOfSize:weight:"
	}
	class := "NSFont"
	if runtime.GOOS == "ios" {
		class = "UIFont"
	}
	ref := uintptr(objc.ID(objc.GetClass(class)).Send(objc.RegisterName(selector), size, value))
	if ref == 0 {
		return nil
	}
	nativeFontAPI.retain(ref)
	if weight == 401 || weight == 701 {
		italic := nativeFontAPI.traits(ref, size, 0, 1, 1)
		if italic != 0 {
			nativeFontAPI.release(ref)
			ref = italic
		}
	}
	f := &coreTextFace{face: ref, glyphs: map[rune]nativeGlyph{}, masks: map[nativeMaskKey]nativeMask{}}
	ascent, descent, leading := nativeFontAPI.ascent(ref), nativeFontAPI.descent(ref), nativeFontAPI.leading(ref)
	f.metrics = font.Metrics{Ascent: fontFixed(ascent), Descent: fontFixed(descent), Height: fontFixed(ascent + descent + leading), XHeight: fontFixed(nativeFontAPI.xHeight(ref)), CapHeight: fontFixed(nativeFontAPI.capHeight(ref)), CaretSlope: image.Pt(0, 1)}
	return f
}
func fontFixed(v float64) fixed.Int26_6 { return fixed.Int26_6(math.Round(v * 64)) }
func (f *coreTextFace) Close() error {
	if f.closed {
		return nil
	}
	for _, g := range f.glyphs {
		if g.owned {
			nativeFontAPI.release(g.face)
		}
	}
	nativeFontAPI.release(f.face)
	f.face = 0
	f.glyphs = nil
	f.masks = nil
	f.kerns = nil
	f.maskBytes = 0
	f.closed = true
	return nil
}
func (f *coreTextFace) Metrics() font.Metrics { return f.metrics }
func (f *coreTextFace) glyph(r rune) nativeGlyph {
	if f.closed {
		return nativeGlyph{}
	}
	if g, ok := f.glyphs[r]; ok {
		return g
	}
	units := utf16.Encode([]rune{r})
	if len(units) == 0 {
		return nativeGlyph{}
	}
	glyphs := make([]uint16, len(units))
	ref := f.face
	owned := false
	ok := nativeFontAPI.glyphs(ref, &units[0], &glyphs[0], int64(len(units)))
	if !ok || glyphs[0] == 0 {
		str := nativeFontAPI.stringCreate(0, &units[0], int64(len(units)))
		if str != 0 {
			fallback := nativeFontAPI.fontForString(ref, str, fontRange{0, int64(len(units))})
			nativeFontAPI.release(str)
			if fallback != 0 {
				ref = fallback
				owned = true
				ok = nativeFontAPI.glyphs(ref, &units[0], &glyphs[0], int64(len(units)))
			}
		}
	}
	glyph := glyphs[0]
	if glyph == 0 && len(glyphs) > 1 {
		glyph = glyphs[1]
	}
	ok = ok && glyph != 0
	var bounds fontRect
	var advance fontSize
	if ok {
		nativeFontAPI.bounds(ref, 0, &glyph, &bounds, 1)
		nativeFontAPI.advances(ref, 0, &glyph, &advance, 1)
	}
	g := nativeGlyph{ref, owned, glyph, bounds, fontFixed(advance.W), ok}
	if len(f.glyphs) >= 2048 {
		for _, old := range f.glyphs {
			if old.owned {
				nativeFontAPI.release(old.face)
			}
		}
		f.glyphs = map[rune]nativeGlyph{}
		f.masks = map[nativeMaskKey]nativeMask{}
		f.maskBytes = 0
	}
	f.glyphs[r] = g
	runtime.KeepAlive(units)
	runtime.KeepAlive(glyphs)
	return g
}
func (f *coreTextFace) GlyphAdvance(r rune) (fixed.Int26_6, bool) {
	g := f.glyph(r)
	return g.advance, g.ok
}
func (f *coreTextFace) GlyphBounds(r rune) (fixed.Rectangle26_6, fixed.Int26_6, bool) {
	g := f.glyph(r)
	b := g.bounds
	return fixed.Rectangle26_6{Min: fixed.Point26_6{X: fontFixed(b.X), Y: fontFixed(-b.Y - b.H)}, Max: fixed.Point26_6{X: fontFixed(b.X + b.W), Y: fontFixed(-b.Y)}}, g.advance, g.ok
}
func (f *coreTextFace) Kern(r0, r1 rune) fixed.Int26_6 {
	if f.closed {
		return 0
	}
	key := [2]rune{r0, r1}
	if v, ok := f.kerns[key]; ok {
		return v
	}
	a, b := f.glyph(r0), f.glyph(r1)
	if !a.ok || !b.ok {
		return 0
	}
	units := utf16.Encode([]rune{r0, r1})
	str := nativeFontAPI.stringCreate(0, &units[0], int64(len(units)))
	if str == 0 {
		return 0
	}
	defer nativeFontAPI.release(str)
	attr := nativeFontAPI.attributedCreate(0, 0)
	if attr == 0 {
		return 0
	}
	defer nativeFontAPI.release(attr)
	nativeFontAPI.attributedReplace(attr, fontRange{}, str)
	nativeFontAPI.attributedSet(attr, fontRange{0, int64(len(units))}, nativeFontAPI.fontAttribute, f.face)
	line := nativeFontAPI.lineCreate(attr)
	if line == 0 {
		return 0
	}
	width := nativeFontAPI.lineWidth(line, 0, 0, 0)
	nativeFontAPI.release(line)
	result := fontFixed(width) - a.advance - b.advance
	if f.kerns == nil || len(f.kerns) >= 4096 {
		f.kerns = map[[2]rune]fixed.Int26_6{}
	}
	f.kerns[key] = result
	runtime.KeepAlive(units)
	return result
}
func (f *coreTextFace) Glyph(dot fixed.Point26_6, r rune) (image.Rectangle, image.Image, image.Point, fixed.Int26_6, bool) {
	g := f.glyph(r)
	if !g.ok {
		return image.Rectangle{}, nil, image.Point{}, g.advance, false
	}
	// Whitespace advances without allocating a bitmap.
	if g.bounds.W <= 0 || g.bounds.H <= 0 {
		return image.Rectangle{}, image.NewAlpha(image.Rectangle{}), image.Point{}, g.advance, true
	}
	key := nativeMaskKey{r, uint8(dot.X & 63), uint8(dot.Y & 63)}
	cached, ok := f.masks[key]
	if !ok {
		fx, fy := float64(key.x)/64, float64(key.y)/64
		left, top := int(math.Floor(fx+g.bounds.X))-1, int(math.Floor(fy-g.bounds.Y-g.bounds.H))-1
		right, bottom := int(math.Ceil(fx+g.bounds.X+g.bounds.W))+1, int(math.Ceil(fy-g.bounds.Y))+1
		w, h := right-left, bottom-top
		if w <= 0 || h <= 0 || w > 8192 || h > 8192 || w*h > 4_000_000 {
			return image.Rectangle{}, nil, image.Point{}, g.advance, false
		}
		pixels := make([]byte, w*h*4)
		space := nativeFontAPI.space()
		ctx := nativeFontAPI.bitmap(unsafe.Pointer(&pixels[0]), uintptr(w), uintptr(h), 8, uintptr(w*4), space, 1|4<<12)
		nativeFontAPI.spaceRelease(space)
		if ctx == 0 {
			return image.Rectangle{}, nil, image.Point{}, g.advance, false
		}
		nativeFontAPI.antialias(ctx, true)
		nativeFontAPI.smoothing(ctx, false)
		nativeFontAPI.fill(ctx, 0, 0, 0, 1)
		point := fontPoint{fx - float64(left), float64(h) - (fy - float64(top))}
		nativeFontAPI.draw(g.face, &g.glyph, &point, 1, ctx)
		nativeFontAPI.contextRelease(ctx)
		mask := image.NewAlpha(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				p := pixels[(y*w+x)*4:]
				// Color glyphs can have a solid silhouette. Preserve their
				// internal contrast in the foreground-tinted alpha mask.
				luma := (77*int(p[0]) + 150*int(p[1]) + 29*int(p[2])) >> 8
				mask.Pix[y*mask.Stride+x] = byte(max(0, int(p[3])-luma*4/5))
			}
		}
		cached = nativeMask{mask, image.Pt(left, top)}
		if len(f.masks) >= 2048 || f.maskBytes+w*h > 8<<20 {
			f.masks = map[nativeMaskKey]nativeMask{}
			f.maskBytes = 0
		}
		f.masks[key] = cached
		f.maskBytes += w * h
		runtime.KeepAlive(pixels)
	}
	position := image.Pt(dot.X.Floor(), dot.Y.Floor()).Add(cached.offset)
	return cached.mask.Bounds().Add(position), cached.mask, image.Point{}, g.advance, true
}

var _ font.Face = (*coreTextFace)(nil)
