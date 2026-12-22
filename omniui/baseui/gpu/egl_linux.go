//go:build linux && !android && (amd64 || arm64)

package gpu

import (
	"errors"
	"fmt"
	"image"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/herlanai/omnigo/omniui/baseui/internal/paintcmd"
)

// A private X connection keeps eglTerminate local to this window. The
// X11 host creates client windows with the default screen visual.
type eglRenderer struct {
	windowTarget

	software                       bool
	libs                           []uintptr
	x, display, surface, context   uintptr
	closeX                         func(uintptr) int32
	terminate                      func(uintptr) uint32
	destroySurface, destroyContext func(uintptr, uintptr) uint32
	current                        func(uintptr, uintptr, uintptr, uintptr) uint32
	swap                           func(uintptr, uintptr) uint32

	use, deleteProgram, deleteShader, compile, link, barrier func(uint32)
	createProgram                                            func() uint32
	createShader                                             func(uint32) uint32
	source                                                   func(uint32, int32, **byte, *int32)
	attach, bindBuffer, bindTexture, bindFramebuffer         func(uint32, uint32)
	shaderStatus, programStatus                              func(uint32, uint32, *int32)
	shaderLog                                                func(uint32, int32, *int32, *byte)
	genBuffers, genTextures, genFrames                       func(int32, *uint32)
	deleteBuffers, deleteTextures, deleteFrames              func(int32, *uint32)
	bufferData                                               func(uint32, uintptr, unsafe.Pointer, uint32)
	bufferSubData                                            func(uint32, uintptr, uintptr, unsafe.Pointer)
	base, dispatch                                           func(uint32, uint32, uint32)
	store                                                    func(uint32, int32, uint32, int32, int32)
	bindImage                                                func(uint32, uint32, int32, uint8, int32, uint32, uint32)
	attachTexture                                            func(uint32, uint32, uint32, uint32, int32)
	framebufferStatus                                        func(uint32) uint32
	blit                                                     func(int32, int32, int32, int32, int32, int32, int32, int32, uint32, uint32)
	read                                                     func(uint32, int32, uint32, uint32, unsafe.Pointer)
	copyScene                                                func(uint32, int32, int32, int32, int32, int32, int32, int32)
	glError                                                  func() uint32

	program, texture, frame, input uint32
	scene                          uint32
	extent                         image.Point
	history                        damageHistory
	cache                          uploadCache
}

func (r *eglRenderer) softwareOnly() bool { return r.software }

func openNative(handle uintptr) (renderer, error) {
	r := new(eglRenderer)
	if err := r.init(handle); err != nil {
		r.close()
		return nil, err
	}
	return r, nil
}

func (r *eglRenderer) load(name string, symbols map[string]any) error {
	lib, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return err
	}
	r.libs = append(r.libs, lib)
	for name, fn := range symbols {
		addr, err := purego.Dlsym(lib, name)
		if err != nil {
			return err
		}
		purego.RegisterFunc(fn, addr)
	}
	return nil
}

// A pure Go entry point can bypass musl's __libc_start_main, leaving
// program_invocation_name NULL. Mesa 25.1 dereferences it in eglInitialize
// unless the process name override is visible to libc. Avoid mutating the
// process environment or libc globals on behalf of the application.
func checkEGLProcessName() error {
	addr, err := purego.Dlsym(purego.RTLD_DEFAULT, "program_invocation_name")
	if err != nil {
		return nil // libc without this symbol
	}
	var read func(*uintptr, uintptr, uintptr) uintptr
	var getenv func(string) uintptr
	for name, fn := range map[string]any{"memcpy": &read, "getenv": &getenv} {
		entry, err := purego.Dlsym(purego.RTLD_DEFAULT, name)
		if err != nil {
			return err
		}
		purego.RegisterFunc(fn, entry)
	}
	var name uintptr
	read(&name, addr, unsafe.Sizeof(name))
	if name == 0 && getenv("MESA_PROCESS_NAME") == 0 {
		return errors.New("EGL: missing libc process name, set MESA_PROCESS_NAME before starting the application")
	}
	return nil
}

func (r *eglRenderer) init(handle uintptr) error {
	if err := checkEGLProcessName(); err != nil {
		return err
	}
	var open func(uintptr) uintptr
	var visual func(uintptr, int32) uintptr
	var visualID func(uintptr) uintptr
	var screen func(uintptr) int32
	if err := r.load("libX11.so.6", map[string]any{"XOpenDisplay": &open,
		"XCloseDisplay":       &r.closeX,
		"XDefaultScreen":      &screen,
		"XDefaultVisual":      &visual,
		"XVisualIDFromVisual": &visualID,
	}); err != nil {
		return err
	}
	var display func(uintptr) uintptr
	var initialize func(uintptr, uintptr, uintptr) uint32
	var bind func(uint32) uint32
	var choose func(uintptr, *int32, *uintptr, int32, *int32) uint32
	var getConfig func(uintptr, uintptr, int32, *int32) uint32
	var window func(uintptr, uintptr, uintptr, uintptr) uintptr
	var context func(uintptr, uintptr, uintptr, *int32) uintptr
	var interval func(uintptr, int32) uint32
	if err := r.load("libEGL.so.1", map[string]any{
		"eglGetDisplay":          &display,
		"eglInitialize":          &initialize,
		"eglBindAPI":             &bind,
		"eglChooseConfig":        &choose,
		"eglGetConfigAttrib":     &getConfig,
		"eglCreateWindowSurface": &window,
		"eglCreateContext":       &context,
		"eglMakeCurrent":         &r.current,
		"eglSwapInterval":        &interval,
		"eglSwapBuffers":         &r.swap,
		"eglDestroySurface":      &r.destroySurface,
		"eglDestroyContext":      &r.destroyContext,
		"eglTerminate":           &r.terminate,
	}); err != nil {
		return err
	}
	r.x = open(0)
	if r.x == 0 {
		return ErrUnavailable
	}
	d := display(r.x)
	if d == 0 || initialize(d, 0, 0) == 0 {
		return ErrUnavailable
	}
	r.display = d
	if bind(0x30a2) == 0 {
		return ErrUnavailable
	} // EGL_OPENGL_API
	attrs := []int32{0x3033, 4, 0x3040, 8, 0x3024, 8, 0x3023, 8, 0x3022, 8, 0x3038}
	var configs [256]uintptr
	var n int32
	if choose(d, &attrs[0], &configs[0], 256, &n) == 0 {
		return ErrUnavailable
	}
	want := int32(visualID(visual(r.x, screen(r.x))))
	for _, c := range configs[:n] {
		var v int32
		if getConfig(d, c, 0x302e, &v) == 0 || v != want {
			continue
		}
		version := []int32{0x3098, 4, 0x30fb, 3, 0x3038}
		r.context = context(d, c, 0, &version[0])
		if r.context == 0 {
			continue
		}
		r.surface = window(d, c, handle, 0)
		break
	}
	if !r.activate() || interval(d, 1) == 0 {
		return ErrUnavailable
	}
	var getString func(uint32) string
	if err := r.load("libGL.so.1", map[string]any{
		"glGetString":              &getString,
		"glGetError":               &r.glError,
		"glUseProgram":             &r.use,
		"glCreateShader":           &r.createShader,
		"glShaderSource":           &r.source,
		"glCompileShader":          &r.compile,
		"glGetShaderiv":            &r.shaderStatus,
		"glGetShaderInfoLog":       &r.shaderLog,
		"glDeleteShader":           &r.deleteShader,
		"glCreateProgram":          &r.createProgram,
		"glAttachShader":           &r.attach,
		"glLinkProgram":            &r.link,
		"glGetProgramiv":           &r.programStatus,
		"glDeleteProgram":          &r.deleteProgram,
		"glGenBuffers":             &r.genBuffers,
		"glBindBuffer":             &r.bindBuffer,
		"glBufferData":             &r.bufferData,
		"glBufferSubData":          &r.bufferSubData,
		"glBindBufferBase":         &r.base,
		"glDeleteBuffers":          &r.deleteBuffers,
		"glGenTextures":            &r.genTextures,
		"glBindTexture":            &r.bindTexture,
		"glTexStorage2D":           &r.store,
		"glBindImageTexture":       &r.bindImage,
		"glDeleteTextures":         &r.deleteTextures,
		"glDispatchCompute":        &r.dispatch,
		"glMemoryBarrier":          &r.barrier,
		"glGetTexImage":            &r.read,
		"glCopyTexSubImage2D":      &r.copyScene,
		"glGenFramebuffers":        &r.genFrames,
		"glBindFramebuffer":        &r.bindFramebuffer,
		"glFramebufferTexture2D":   &r.attachTexture,
		"glCheckFramebufferStatus": &r.framebufferStatus,
		"glBlitFramebuffer":        &r.blit,
		"glDeleteFramebuffers":     &r.deleteFrames,
	}); err != nil {
		return err
	}
	name := strings.ToLower(getString(0x1f01))
	for _, sw := range []string{"llvmpipe", "softpipe", "swrast", "software rasterizer"} {
		if strings.Contains(name, sw) {
			r.software = true
		}
	}
	src := []byte(glControlSource() + "\x00")
	p := &src[0]
	sh := r.createShader(0x91b9)
	defer r.deleteShader(sh)
	r.source(sh, 1, &p, nil)
	r.compile(sh)
	var ok int32
	r.shaderStatus(sh, 0x8b81, &ok)
	if ok == 0 {
		var buf [2048]byte
		var size int32
		r.shaderLog(sh, 2048, &size, &buf[0])
		return fmt.Errorf("GL compute shader: %s", buf[:size])
	}
	r.program = r.createProgram()
	r.attach(r.program, sh)
	r.link(r.program)
	r.programStatus(r.program, 0x8b82, &ok)
	if ok == 0 {
		return errors.New("GL compute link failed")
	}
	return nil
}

func (r *eglRenderer) activate() bool {
	return r.surface != 0 && r.context != 0 && r.current(r.display, r.surface, r.surface, r.context) != 0
}
func (r *eglRenderer) trim() {
	if r.program == 0 || !r.activate() {
		return
	}
	r.deleteFrames(1, &r.frame)
	r.deleteTextures(1, &r.texture)
	r.deleteTextures(1, &r.scene)
	r.scene = 0
	r.deleteBuffers(1, &r.input)
	r.input, r.frame, r.texture = 0, 0, 0
	r.history = damageHistory{}
	r.cache = uploadCache{}
}
func (r *eglRenderer) close() {
	if r.display != 0 {
		if r.activate() && r.program != 0 {
			r.trim()
			r.deleteProgram(r.program)
		}
		r.current(r.display, 0, 0, 0)
		if r.surface != 0 {
			r.destroySurface(r.display, r.surface)
		}
		if r.context != 0 {
			r.destroyContext(r.display, r.context)
		}
		r.terminate(r.display)
	}
	if r.x != 0 {
		r.closeX(r.x)
	}
	for i := len(r.libs) - 1; i >= 0; i-- {
		purego.Dlclose(r.libs[i])
	}
}
func (r *eglRenderer) render(dst *image.RGBA, fills []fill) error {
	r.history = damageHistory{}
	return r.draw(dst, fills, dst.Rect, false, false)
}
func (r *eglRenderer) renderBackdrop(dst *image.RGBA, fills []fill) error {
	r.history = damageHistory{}
	return r.draw(dst, fills, dst.Rect, false, true)
}
func (r *eglRenderer) presentControls(dst *image.RGBA, s *controlScratch, f paintcmd.Frame) error {
	if r.size.X == 0 {
		return r.render(dst, s.data)
	}
	return r.draw(dst, s.data, r.history.update(dst.Rect, f, s.regions), true, false)
}

func (r *eglRenderer) draw(dst *image.RGBA, fills []fill, dirty image.Rectangle, present, save bool) error {
	if !r.activate() {
		return ErrUnavailable
	}
	w, h := int32(dst.Rect.Dx()), int32(dst.Rect.Dy())
	if r.texture == 0 || r.extent != dst.Rect.Size() {
		r.deleteTextures(1, &r.texture)
		r.deleteTextures(1, &r.scene)
		r.scene = 0
		r.genTextures(1, &r.texture)
		r.bindTexture(0xde1, r.texture)
		r.store(0xde1, 1, 0x8058, w, h)
		if r.frame == 0 {
			r.genFrames(1, &r.frame)
		}
		r.bindFramebuffer(0x8ca8, r.frame)
		r.attachTexture(0x8ca8, 0x8ce0, 0xde1, r.texture, 0)
		if r.framebufferStatus(0x8ca8) != 0x8cd5 {
			return errors.New("GL framebuffer incomplete")
		}
		r.extent = dst.Rect.Size()
		dirty = dst.Rect
	}
	if !dirty.Empty() {
		fills[0].Bounds = [4]float32{float32(w), float32(h), float32(len(fills) - 1)}
		fills[0].Bottom = [4]float32{float32(dirty.Min.X), float32(dirty.Min.Y), float32(dirty.Max.X), float32(dirty.Max.Y)}
		if r.input == 0 {
			r.genBuffers(1, &r.input)
		}
		const ssbo = 0x90d2
		r.bindBuffer(ssbo, r.input)
		r.cache.update(fills, func(n int) { r.bufferData(ssbo, uintptr(n), nil, 0x88e8) }, func(offset int, b []byte) {
			r.bufferSubData(ssbo, uintptr(offset), uintptr(len(b)), unsafe.Pointer(&b[0]))
		})
		r.base(ssbo, 0, r.input)
		r.bindImage(0, r.texture, 0, 0, 0, 0x88b9, 0x8058)
		if fills[0].Style[3] != 0 {
			r.bindImage(1, r.scene, 0, 0, 0, 0x88b8, 0x8058)
		}
		r.use(r.program)
		r.dispatch(uint32((dirty.Dx()+7)/8), uint32((dirty.Dy()+7)/8), 1)
		r.barrier(0x400 | 0x100 | 0x20)
	}
	if save {
		if r.scene == 0 {
			r.genTextures(1, &r.scene)
			r.bindTexture(0xde1, r.scene)
			r.store(0xde1, 1, 0x8058, w, h)
		} else {
			r.bindTexture(0xde1, r.scene)
		}
		r.copyScene(0xde1, 0, 0, 0, 0, 0, w, h)
		r.barrier(0x100 | 0x20)
		r.bindTexture(0xde1, r.texture)
	} else if present {
		r.blit(0, 0, w, h, 0, h, w, 0, 0x4000, 0x2600)
	} else {
		r.read(0xde1, 0, 0x1908, 0x1401, unsafe.Pointer(&dst.Pix[0]))
	}
	if code := r.glError(); code != 0 {
		return fmt.Errorf("GL submission: %#x", code)
	}
	if present {
		if r.swap(r.display, r.surface) == 0 {
			return errors.New("EGL swap failed")
		}
		r.presented = true
	}
	return nil
}

func glControlSource() string {
	return kernel(`#version 430 core
#define TO_FLOAT float
#define TO_UINT uint
#define float4 vec4
#define float2 vec2
#define V2 vec2
#define V4 vec4
#define ABS2 abs
#define ASUINT floatBitsToUint
#define STORE_RESULT imageStore(target,ivec2(px,py),clamp(result/255.0,0.0,1.0));
struct Fill{vec4 bounds;vec4 color;vec4 bottom;vec4 style;};
layout(std430,binding=0) readonly buffer Scene {Fill fills[];};
layout(rgba8,binding=0) writeonly uniform image2D target;
layout(rgba8,binding=1) readonly uniform image2D scene;
#define BACKDROP(ix,iy) floor(imageLoad(scene,ivec2(ix,iy))*255.0f+0.5f)
layout(local_size_x=8,local_size_y=8) in;
// Preserve all payload bits in packed glyph and image words.
uint atlasWord(uint n) {
 Fill f = fills[uint(fills[0].style.y)+n/16u];
 uvec4 lanes = (n&8u)==0u ? ((n&4u)==0u ? floatBitsToUint(f.bounds) : floatBitsToUint(f.color))
                           : ((n&4u)==0u ? floatBitsToUint(f.bottom) : floatBitsToUint(f.style));
 return lanes[n&3u];
}
#define READ_WORD(n) atlasWord(n)
void main(){
 uvec2 id=gl_GlobalInvocationID.xy+uvec2(fills[0].bottom.xy);
 if(any(greaterThanEqual(id,uvec2(fills[0].bottom.zw))))return;
 uint px=id.x,py=id.y,frameWidth=uint(fills[0].bounds.x);
 // CONTROL_KERNEL
 // Standalone rectangle/layer API, which always reads back pixels.
 vec2 point=vec2(id)+0.5;
 vec4 result=fills[0].color;
 result.rgb*=result.a;
 for(uint i=1u;i<=uint(fills[0].bounds.z);i++){
    Fill f=fills[i];
    vec2 local=point-f.bounds.xy;
    if(any(lessThan(local,vec2(0)))||any(greaterThanEqual(local,f.bounds.zw)))continue;
    float radius=f.style.x;
    vec2 q=abs(local-f.bounds.zw*0.5)-f.bounds.zw*0.5+radius;
    float coverage=radius>0.0?clamp(0.5-length(max(q,vec2(0)))-min(max(q.x,q.y),0.0)+radius,0.0,1.0):1.0;
    f.color.rgb*=f.color.a;
    f.bottom.rgb*=f.bottom.a;
    vec4 src=mix(f.color,f.bottom,local.y/f.bounds.w)*coverage;
    result=src+result*(1.0-src.a);
 }
 imageStore(target,ivec2(id),result);
}
`)
}
