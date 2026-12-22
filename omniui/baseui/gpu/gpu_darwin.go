//go:build darwin && (amd64 || arm64)

package gpu

import (
	"bytes"
	"fmt"
	"image"
	"structs"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	native "github.com/herlanai/omnigo/internal/metal"
	"github.com/herlanai/omnigo/omniui/baseui/internal/paintcmd"
)

// The native shader is compiled by Metal at runtime; no external shader compiler
// or non-Go build step is required. The algorithm is independently authored.
const shader = `#include <metal_stdlib>
using namespace metal;
struct Fill { float4 bounds; float4 color; float4 bottom; float4 style; };
struct Parameters { uint width; uint height; uint count; uint origin; float4 background; };
kernel void display_frame(const device uchar4* pixels [[buffer(0)]], constant uint &stride [[buffer(1)]], texture2d<float, access::write> target [[texture(0)]], uint2 pos [[thread_position_in_grid]]) {
 target.write(float4(pixels[stride == 0 ? 0 : pos.y*stride+pos.x])/255.0f,pos);
}
template<bool material>
static inline void compose(const device Fill* fills, device uchar4* pixels, constant Parameters& p, const device uchar4* scene, uint2 position) {
 position += uint2(p.origin & 65535u, p.origin >> 16);
 if (position.x >= p.width || position.y >= p.height) return;
 uint px=position.x, py=position.y, frameWidth=p.width;
#define COMPACT_TILE_OFFSETS
#define MATERIALS material
#define V2(a,b) float2(a,b)
#define V4(a,b,c,d) float4(a,b,c,d)
#define ABS2 abs
#define ASUINT as_type<uint>
#define BACKDROP(ix,iy) float4(scene[(iy)*frameWidth+(ix)])
#define STORE_RESULT pixels[py*frameWidth+px]=uchar4(clamp(result,0.0f,255.0f));
// CONTROL_KERNEL
 float2 point = float2(position) + 0.5;
 float4 value = p.background; value.rgb *= value.a;
 for (uint i = 1; i <= p.count; i++) {
  float4 box = fills[i].bounds;
  if (point.x >= box.x && point.y >= box.y && point.x < box.x + box.z && point.y < box.y + box.w) {
   float radius = fills[i].style.x;
   float coverage = 1.0f;
   if (radius > 0.0f) {
     float2 halfSize = box.zw * 0.5f;
     float2 q = abs(point - box.xy - halfSize) - halfSize + radius;
     float distanceToEdge = length(max(q, float2(0.0f))) + min(max(q.x, q.y), 0.0f) - radius;
     coverage = clamp(0.5f - distanceToEdge, 0.0f, 1.0f);
   }
   float4 top = fills[i].color, bottom = fills[i].bottom;
   top.xyz *= top.w;
   bottom.xyz *= bottom.w;
   float t = clamp((point.y - box.y) / box.w, 0.0f, 1.0f);
   float4 src = mix(top, bottom, t) * coverage;
   value = src + value * (1.0f - src.w);
  }
 }
 pixels[position.y * p.width + position.x] = uchar4(clamp(value, 0.0, 1.0) * 255.0 + 0.5);
}
kernel void fill_rects(const device Fill* fills [[buffer(0)]], device uchar4* pixels [[buffer(1)]], constant Parameters& p [[buffer(2)]], uint2 position [[thread_position_in_grid]]) {
 compose<false>(fills,pixels,p,nullptr,position);
}
kernel void fill_materials(const device Fill* fills [[buffer(0)]], device uchar4* pixels [[buffer(1)]], constant Parameters& p [[buffer(2)]], const device uchar4* scene [[buffer(3)]], uint2 position [[thread_position_in_grid]]) {
 compose<true>(fills,pixels,p,scene,position);
}`

type metalSize struct {
	_                    structs.HostLayout
	Width, Height, Depth uintptr
}
type parameters struct {
	Width, Height, Count, Origin uint32
	Background                   [4]float32
}
type metal struct {
	device, queue, pipeline objc.ID
	materials               objc.ID
	output                  metalBuffer
	scene                   metalBuffer
	slots                   [3]metalSlot
	next                    int
	display, layer          objc.ID
	lastLayer               objc.ID
	history                 damageHistory
	presented               bool
	damage                  image.Rectangle
}

// A command retains its output resources until completion. Only the input
// is rewritten by the CPU; the single command queue orders output hazards.
type metalSlot struct {
	input   metalBuffer
	command objc.ID
}

func (s *metalSlot) retire(wait bool) error {
	if s.command == 0 {
		return nil
	}
	if !wait && metalGet(s.command, "status") < 4 {
		return nil
	}
	if wait {
		metalGet(s.command, "waitUntilCompleted")
	}
	cmd := s.command
	s.command = 0
	defer metalGet(cmd, "release")
	if metalGet(cmd, "status") != 4 {
		return nativeError("asynchronous Metal command", metalGet(cmd, "error"))
	}
	return nil
}
func (m *metal) drain() error {
	var err error
	for i := range m.slots {
		if e := m.slots[i].retire(true); e != nil {
			err = e
		}
	}
	return err
}

type metalBuffer struct {
	handle objc.ID
	size   uintptr
}

func (b *metalBuffer) reserve(device objc.ID, size uintptr) error {
	if size <= b.size {
		return nil
	}
	id := device.Send(sel("newBufferWithLength:options:"), size, uintptr(0))
	if id == 0 {
		return nativeError("allocate shared buffer", 0)
	}
	if b.handle != 0 {
		b.handle.Send(sel("release"))
	}
	b.handle, b.size = id, size
	return nil
}

// Metal uses integer registers for object handles, selectors, sizes and
// offsets. Leave pointers and aggregate arguments to typed ABI bindings.
var messageAddress = sync.OnceValue(func() uintptr {
	p, err := purego.Dlsym(purego.RTLD_DEFAULT, "objc_msgSend")
	if err != nil {
		panic(err)
	}
	return p
})

func metalGet(id objc.ID, name string) objc.ID {
	v, _, _ := purego.SyscallN(messageAddress(), uintptr(id), uintptr(sel(name)))
	return objc.ID(v)
}
func metalSet(id objc.ID, name string, value objc.ID) {
	purego.SyscallN(messageAddress(), uintptr(id), uintptr(sel(name)), uintptr(value))
}
func bindBuffer(encoder, buffer objc.ID, index uintptr) {
	purego.SyscallN(messageAddress(), uintptr(encoder), uintptr(sel("setBuffer:offset:atIndex:")), uintptr(buffer), 0, index)
}

var metalContents = sync.OnceValue(func() func(objc.ID, objc.SEL) unsafe.Pointer {
	var fn func(objc.ID, objc.SEL) unsafe.Pointer
	purego.RegisterLibFunc(&fn, purego.RTLD_DEFAULT, "objc_msgSend")
	return fn
})

var metalSelectors sync.Map

func sel(s string) objc.SEL {
	if v, ok := metalSelectors.Load(s); ok {
		return v.(objc.SEL)
	}
	v := objc.RegisterName(s)
	metalSelectors.Store(s, v)
	return v
}
func ns(s string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), s)
}
func nativeError(stage string, e objc.ID) error {
	if e != 0 {
		return fmt.Errorf("gpu: %s: %s", stage, objc.Send[string](e.Send(sel("localizedDescription")), sel("UTF8String")))
	}
	return fmt.Errorf("gpu: %s failed", stage)
}
func openRenderer() (renderer, error) {
	if err := native.Load(); err != nil {
		return nil, err
	}
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer metalGet(pool, "drain")
	m := &metal{device: native.Device()}
	if m.device == 0 {
		return nil, ErrUnavailable
	}
	success := false
	defer func() {
		if !success {
			m.close()
		}
	}()
	m.queue = m.device.Send(sel("newCommandQueue"))
	if m.queue == 0 {
		return nil, nativeError("create command queue", 0)
	}
	var errorObject objc.ID
	library := m.device.Send(sel("newLibraryWithSource:options:error:"), ns(kernel(shader)), objc.ID(0), &errorObject)
	if library == 0 {
		return nil, nativeError("compile shader", errorObject)
	}
	defer library.Send(sel("release"))
	function := library.Send(sel("newFunctionWithName:"), ns("fill_rects"))
	if function == 0 {
		return nil, nativeError("find kernel", 0)
	}
	defer function.Send(sel("release"))
	m.pipeline = m.device.Send(sel("newComputePipelineStateWithFunction:error:"), function, &errorObject)
	if m.pipeline == 0 {
		return nil, nativeError("create pipeline", errorObject)
	}
	materials := library.Send(sel("newFunctionWithName:"), ns("fill_materials"))
	if materials == 0 {
		return nil, nativeError("find material kernel", 0)
	}
	defer materials.Send(sel("release"))
	m.materials = m.device.Send(sel("newComputePipelineStateWithFunction:error:"), materials, &errorObject)
	if m.materials == 0 {
		return nil, nativeError("create material pipeline", errorObject)
	}
	display := library.Send(sel("newFunctionWithName:"), ns("display_frame"))
	if display != 0 {
		defer display.Send(sel("release"))
		m.display = m.device.Send(sel("newComputePipelineStateWithFunction:error:"), display, &errorObject)
	}
	success = true
	return m, nil
}
func (m *metal) trim() {
	_ = m.drain()
	for i := range m.slots {
		if b := m.slots[i].input.handle; b != 0 {
			b.Send(sel("release"))
		}
		m.slots[i] = metalSlot{}
	}
	if m.output.handle != 0 {
		m.output.handle.Send(sel("release"))
		m.output = metalBuffer{}
	}
	if m.scene.handle != 0 {
		m.scene.handle.Send(sel("release"))
		m.scene = metalBuffer{}
	}
	m.history = damageHistory{}
}

func (m *metal) close() {
	m.trim()
	for _, id := range []objc.ID{m.display, m.materials, m.pipeline, m.queue, m.device} {
		if id != 0 {
			id.Send(sel("release"))
		}
	}
}
func (m *metal) render(dst *image.RGBA, fills []fill) error {
	m.history = damageHistory{}
	return m.submit(dst, fills, dst.Rect, 0, false)
}

func (m *metal) renderBackdrop(dst *image.RGBA, fills []fill) error {
	m.history = damageHistory{}
	return m.submit(dst, fills, dst.Rect, 0, true)
}

// WithMetalLayer directs only the final window pass to a borrowed CAMetalLayer.
// Intermediate snapshots and offscreen renders retain their RGBA contract.
func (d *Device) WithMetalLayer(layer uintptr, draw func() error) (bool, error) {
	m, ok := d.backend.(*metal)
	if !ok || m.display == 0 || layer == 0 || d.closed {
		return false, draw()
	}
	m.layer = objc.ID(layer)
	m.presented = false
	defer func() { m.layer = 0 }()
	err := draw()
	return m.presented, err
}

// A byte-identical scene was already validated and remains on the layer.
// Check offsets against the saved commands before looking into the atlas.
func (m *metal) reuseFrame(bounds image.Rectangle, f paintcmd.Frame) (bool, error) {
	h := &m.history
	if h.backdrop || m.layer == 0 || m.layer != m.lastLayer || h.bounds != bounds || h.background != f.Background || len(f.Commands) != len(h.commands) || len(h.atlas) != len(f.Atlas) {
		return false, nil
	}
	for i := 0; i < len(f.Commands); i++ {
		// Only the same already validated run may bypass comparison. Check
		// dynamic commands (including scrollbars) on both sides as usual.
		if run := f.Static; run != nil && run == h.static && i == run.First && run.Limit > i && run.Limit <= len(f.Commands) {
			i = run.Limit - 1
			continue
		}
		c := f.Commands[i]
		if c.Offset != h.commands[i].Offset || !sameCommand(h.commands[i], c, h.atlas, f.Atlas) {
			return false, nil
		}
	}
	for i := range m.slots {
		if err := m.slots[i].retire(false); err != nil {
			m.history = damageHistory{}
			return false, err
		}
	}
	m.damage = image.Rectangle{}
	m.presented = true
	return true, nil
}

func (m *metal) directWindowActive() bool { return m.layer != 0 }

func (*metal) compactTileOffsets() {}

func (m *metal) presentControls(dst *image.RGBA, s *controlScratch, f paintcmd.Frame) error {
	if m.layer == 0 {
		return m.render(dst, s.data)
	}
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer metalGet(pool, "drain")
	if metalGet(m.layer, "device") != m.device {
		m.layer.Send(sel("setDevice:"), m.device)
	}
	wasClear := len(m.history.commands) == 0
	m.damage = m.history.update(dst.Rect, f, s.regions)
	if wasClear && len(f.Commands) != 0 {
		// A clear-only frame has no retained per-pixel output.
		m.damage = dst.Rect
	}
	drawable := metalGet(m.layer, "nextDrawable")
	texture := metalGet(drawable, "texture")
	if texture == 0 || int(metalGet(texture, "width")) != dst.Rect.Dx() || int(metalGet(texture, "height")) != dst.Rect.Dy() {
		if dst.Pix == nil {
			dst.Pix = make([]byte, dst.Stride*dst.Rect.Dy())
		}
		if len(s.data) == 0 {
			if err := s.pack(dst.Rect.Dx(), dst.Rect.Dy(), f); err != nil {
				return err
			}
		}
		return m.render(dst, s.data)
	}
	m.lastLayer = m.layer
	if err := m.submit(dst, s.data, m.damage, drawable, false); err != nil {
		m.history = damageHistory{}
		return err
	}
	m.presented = true
	return nil
}

// Prefer an idle buffer that already fits. In particular, intermittent
// redraws should not grow every slot just because the last frame advanced
// the ring. Only wait for a command when all slots are still in flight.
func (m *metal) inputSlot(size uintptr) int {
	free := -1
	for n := range m.slots {
		i := (m.next + n) % len(m.slots)
		s := &m.slots[i]
		if s.command != 0 {
			continue
		}
		if s.input.size >= size {
			return i
		}
		if free < 0 || s.input.size > m.slots[free].input.size {
			free = i
		}
	}
	if free < 0 {
		return m.next
	}
	return free
}

func (m *metal) submit(dst *image.RGBA, fills []fill, dirty image.Rectangle, drawable objc.ID, save bool) error {
	width, height := dst.Rect.Dx(), dst.Rect.Dy()

	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer metalGet(pool, "drain")
	for i := range m.slots {
		if err := m.slots[i].retire(drawable == 0 && !save); err != nil {
			return err
		}
	}
	inSize := uintptr(len(fills)) * unsafe.Sizeof(fill{})
	index := m.inputSlot(inSize)
	slot := &m.slots[index]
	if err := slot.retire(true); err != nil {
		return err
	}
	command := metalGet(m.queue, "commandBuffer")
	if command == 0 {
		return nativeError("create command", 0)
	}
	clearOnly := drawable != 0 && len(m.history.commands) == 0
	if !dirty.Empty() && !clearOnly {
		params := parameters{Origin: uint32(dirty.Min.X) | uint32(dirty.Min.Y)<<16, Width: uint32(width), Height: uint32(height), Count: uint32(len(fills) - 1), Background: fills[0].Color}
		if err := slot.input.reserve(m.device, inSize); err != nil {
			return err
		}
		if err := m.output.reserve(m.device, uintptr(width*height*4)); err != nil {
			return err
		}
		input, output := slot.input.handle, m.output.handle
		upload := metalContents()(input, sel("contents"))
		if upload == nil {
			return nativeError("map input", 0)
		}
		// The shared buffer itself is the cache. Byte equality also handles
		// the NaNs in packed glyph masks and RGBA texture words.
		src := unsafe.Slice((*byte)(unsafe.Pointer(&fills[0])), int(inSize))
		target := unsafe.Slice((*byte)(upload), int(inSize))
		for start := 0; start < len(src); start += 4096 {
			end := min(start+4096, len(src))
			if !bytes.Equal(src[start:end], target[start:end]) {
				copy(target[start:end], src[start:end])
			}
		}

		encoder := metalGet(command, "computeCommandEncoder")
		if encoder == 0 {
			return nativeError("create encoder", 0)
		}
		pipeline := m.pipeline
		if fills[0].Style[0] == 2 || fills[0].Style[3] != 0 {
			pipeline = m.materials
			scene := input // unused for a standalone shader
			if fills[0].Style[3] != 0 {
				scene = m.scene.handle
			}
			bindBuffer(encoder, scene, 3)
		}
		metalSet(encoder, "setComputePipelineState:", pipeline)
		bindBuffer(encoder, input, 0)
		bindBuffer(encoder, output, 1)
		encoder.Send(sel("setBytes:length:atIndex:"), unsafe.Pointer(&params), unsafe.Sizeof(params), uintptr(2))
		groupWidth := metalGet(pipeline, "threadExecutionWidth")
		if groupWidth == 0 {
			groupWidth = 1
		}
		encoder.Send(sel("dispatchThreads:threadsPerThreadgroup:"), metalSize{Width: uintptr(dirty.Dx()), Height: uintptr(dirty.Dy()), Depth: 1}, metalSize{Width: uintptr(groupWidth), Height: 1, Depth: 1})
		metalGet(encoder, "endEncoding")
	}
	if drawable != 0 {
		// The swapchain rotates. Copy the retained result to every acquired texture
		// on the GPU, even when the compositor has no dirty tiles.
		enc := metalGet(command, "computeCommandEncoder")
		if enc == 0 {
			return nativeError("create display encoder", 0)
		}
		metalSet(enc, "setComputePipelineState:", m.display)
		stride := uint32(width)
		if clearOnly {
			// A constant background occupies one pixel in the command buffer.
			stride = 0
			bg := m.history.background
			enc.Send(sel("setBytes:length:atIndex:"), unsafe.Pointer(&bg), unsafe.Sizeof(bg), uintptr(0))
		} else {
			bindBuffer(enc, m.output.handle, 0)
		}
		enc.Send(sel("setBytes:length:atIndex:"), unsafe.Pointer(&stride), unsafe.Sizeof(stride), uintptr(1))
		enc.Send(sel("setTexture:atIndex:"), metalGet(drawable, "texture"), uintptr(0))
		enc.Send(sel("dispatchThreads:threadsPerThreadgroup:"), metalSize{Width: uintptr(width), Height: uintptr(height), Depth: 1}, metalSize{Width: 8, Height: 8, Depth: 1})
		metalGet(enc, "endEncoding")
		metalSet(command, "presentDrawable:", drawable)
	}
	metalGet(command, "commit")
	if save {
		// Keep the previous pass resident. The command queue orders access
		// to both buffers, even while earlier frames are in flight.
		m.scene, m.output = m.output, m.scene
	}
	if drawable != 0 || save {
		slot.command = metalGet(command, "retain")
		m.next = (index + 1) % len(m.slots)
		return nil
	}
	metalGet(command, "waitUntilCompleted")
	if metalGet(command, "status") != 4 {
		return nativeError("GPU command", metalGet(command, "error"))
	}
	pointer := objc.Send[unsafe.Pointer](m.output.handle, sel("contents"))
	if pointer == nil {
		return nativeError("read output", 0)
	}

	copy(dst.Pix, unsafe.Slice((*byte)(pointer), width*height*4))
	return nil
}
