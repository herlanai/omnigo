//go:build darwin && (amd64 || arm64)

package gpu

import (
	"fmt"
	"image"
	"structs"
	"unsafe"

	"github.com/ebitengine/purego/objc"
	native "github.com/herlanai/omnigo/internal/metal"
)

// The native shader is compiled by Metal at runtime; no external shader compiler
// or non-Go build step is required. The algorithm is independently authored.
const shader = `#include <metal_stdlib>
using namespace metal;
struct Fill { float4 bounds; float4 color; float4 bottom; float4 style; };
struct Parameters { uint width; uint height; uint count; uint unused; float4 background; };
kernel void fill_rects(const device Fill* fills [[buffer(0)]], device uchar4* pixels [[buffer(1)]], constant Parameters& p [[buffer(2)]], uint2 position [[thread_position_in_grid]]) {
 if (position.x >= p.width || position.y >= p.height) return;
 uint px=position.x, py=position.y, frameWidth=p.width;
#define V2(a,b) float2(a,b)
#define V4(a,b,c,d) float4(a,b,c,d)
#define ABS2 abs
#define ASUINT as_type<uint>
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
}`

type metalSize struct {
	_                    structs.HostLayout
	Width, Height, Depth uintptr
}
type parameters struct {
	Width, Height, Count, Unused uint32
	Background                   [4]float32
}
type metal struct {
	device, queue, pipeline objc.ID
	input, output           metalBuffer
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

func sel(s string) objc.SEL { return objc.RegisterName(s) }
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
	defer pool.Send(sel("drain"))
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
	success = true
	return m, nil
}
func (m *metal) close() {
	for _, id := range []objc.ID{m.input.handle, m.output.handle, m.pipeline, m.queue, m.device} {
		if id != 0 {
			id.Send(sel("release"))
		}
	}
}
func (m *metal) render(dst *image.RGBA, fills []fill) error {
	width, height := dst.Rect.Dx(), dst.Rect.Dy()

	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer pool.Send(sel("drain"))
	params := parameters{Width: uint32(width), Height: uint32(height), Count: uint32(len(fills) - 1), Background: fills[0].Color}
	inSize := uintptr(len(fills)) * unsafe.Sizeof(fill{})
	if err := m.input.reserve(m.device, inSize); err != nil {
		return err
	}
	if err := m.output.reserve(m.device, uintptr(width*height*4)); err != nil {
		return err
	}
	input, output := m.input.handle, m.output.handle
	upload := objc.Send[unsafe.Pointer](input, sel("contents"))
	if upload == nil {
		return nativeError("map input", 0)
	}
	copy(unsafe.Slice((*fill)(upload), len(fills)), fills)
	command := m.queue.Send(sel("commandBuffer"))
	if command == 0 {
		return nativeError("create command", 0)
	}
	encoder := command.Send(sel("computeCommandEncoder"))
	if encoder == 0 {
		return nativeError("create encoder", 0)
	}
	encoder.Send(sel("setComputePipelineState:"), m.pipeline)
	encoder.Send(sel("setBuffer:offset:atIndex:"), input, uintptr(0), uintptr(0))
	encoder.Send(sel("setBuffer:offset:atIndex:"), output, uintptr(0), uintptr(1))
	encoder.Send(sel("setBytes:length:atIndex:"), unsafe.Pointer(&params), unsafe.Sizeof(params), uintptr(2))
	groupWidth := m.pipeline.Send(sel("threadExecutionWidth"))
	if groupWidth == 0 {
		groupWidth = 1
	}
	encoder.Send(sel("dispatchThreads:threadsPerThreadgroup:"), metalSize{Width: uintptr(width), Height: uintptr(height), Depth: 1}, metalSize{Width: uintptr(groupWidth), Height: 1, Depth: 1})
	encoder.Send(sel("endEncoding"))
	command.Send(sel("commit"))
	command.Send(sel("waitUntilCompleted"))
	if command.Send(sel("status")) != 4 {
		return nativeError("GPU command", command.Send(sel("error")))
	}
	pointer := objc.Send[unsafe.Pointer](output, sel("contents"))
	if pointer == nil {
		return nativeError("read output", 0)
	}

	copy(dst.Pix, unsafe.Slice((*byte)(pointer), width*height*4))
	return nil
}
