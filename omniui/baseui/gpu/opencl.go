//go:build (windows || (linux && !android) || (darwin && !ios)) && (amd64 || arm64)

package gpu

import (
	"fmt"
	"image"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
)

const clGPU = 1 << 2

// Each work item composites one pixel. Slot zero carries the background,
// so an empty batch is valid and never requests a zero-byte device buffer.
const clSource = `
typedef struct { float4 bounds; float4 color; float4 bottom; float4 style; } Fill;
__kernel void composite(__global const Fill *fills, __global uchar4 *pixels, uint count, __global const uchar4 *scene) {
 size_t x = get_global_id(0), y = get_global_id(1);
 uint px=(uint)x, py=(uint)y, frameWidth=(uint)get_global_size(0);
#define V2(a,b) (float2)(a,b)
#define V4(a,b,c,d) (float4)(a,b,c,d)
#define ABS2 fabs
#define ASUINT as_uint
#define BACKDROP(ix,iy) convert_float4(scene[(iy)*frameWidth+(ix)])
#define STORE_RESULT pixels[py*frameWidth+px]=convert_uchar4_sat_rtz(result);
// CONTROL_KERNEL
 float2 p = (float2)(x + 0.5f, y + 0.5f);
 float4 dst = fills[0].color;
 dst.xyz *= dst.w;
 for (uint i = 1; i <= count; ++i) {
   float4 box = fills[i].bounds;
   if (all(p >= box.xy) && all(p < box.xy + box.zw)) {
     float radius = fills[i].style.x;
     float coverage = 1.0f;
     if (radius > 0.0f) {
       float2 halfSize = box.zw * 0.5f;
       float2 q = fabs(p - box.xy - halfSize) - halfSize + radius;
       float distanceToEdge = length(max(q, (float2)(0.0f))) + min(max(q.x, q.y), 0.0f) - radius;
       coverage = clamp(0.5f - distanceToEdge, 0.0f, 1.0f);
     }
     float4 top = fills[i].color, bottom = fills[i].bottom;
     top.xyz *= top.w;
     bottom.xyz *= bottom.w;
     float t = clamp((p.y - box.y) / box.w, 0.0f, 1.0f);
     float4 src = mix(top, bottom, t) * coverage;
     dst = src + dst * (1.0f - src.w);
   }
 }
 pixels[y * get_global_size(0) + x] = convert_uchar4_sat_rtz(dst * 255.0f + 0.5f);
}`

type clAPI struct {
	platforms   func(uint32, *uintptr, *uint32) int32
	devices     func(uintptr, uint64, uint32, *uintptr, *uint32) int32
	context     func(*uintptr, uint32, *uintptr, uintptr, uintptr, *int32) uintptr
	queue       func(uintptr, uintptr, uint64, *int32) uintptr
	program     func(uintptr, uint32, **byte, *uintptr, *int32) uintptr
	build       func(uintptr, uint32, *uintptr, uintptr, uintptr, uintptr) int32
	buildInfo   func(uintptr, uintptr, uint32, uintptr, *byte, *uintptr) int32
	kernel      func(uintptr, string, *int32) uintptr
	buffer      func(uintptr, uint64, uintptr, uintptr, *int32) uintptr
	arg         func(uintptr, uint32, uintptr, unsafe.Pointer) int32
	enqueue     func(uintptr, uintptr, uint32, *uintptr, *uintptr, *uintptr, uint32, uintptr, uintptr) int32
	read, write func(uintptr, uintptr, uint32, uintptr, uintptr, unsafe.Pointer, uint32, uintptr, uintptr) int32

	freeContext, freeQueue  func(uintptr) int32
	freeProgram, freeKernel func(uintptr) int32
	freeBuffer              func(uintptr) int32
}
type clBuffer struct{ handle, capacity uintptr }
type clRenderer struct {
	api                             clAPI
	unload                          func()
	context, queue, program, kernel uintptr
	input, output, scene            clBuffer
}

func (a *clAPI) bind(symbol func(string) (uintptr, error)) error {
	for name, fn := range map[string]any{
		"clGetPlatformIDs": &a.platforms, "clGetDeviceIDs": &a.devices,
		"clCreateContext": &a.context, "clCreateCommandQueue": &a.queue,
		"clCreateProgramWithSource": &a.program, "clBuildProgram": &a.build,
		"clGetProgramBuildInfo": &a.buildInfo, "clCreateKernel": &a.kernel,
		"clCreateBuffer": &a.buffer, "clSetKernelArg": &a.arg,
		"clEnqueueNDRangeKernel": &a.enqueue, "clEnqueueReadBuffer": &a.read, "clEnqueueWriteBuffer": &a.write,
		"clReleaseContext": &a.freeContext, "clReleaseCommandQueue": &a.freeQueue,
		"clReleaseProgram": &a.freeProgram, "clReleaseKernel": &a.freeKernel, "clReleaseMemObject": &a.freeBuffer,
	} {
		addr, err := symbol(name)
		if err != nil || addr == 0 {
			return fmt.Errorf("%w: OpenCL symbol %s: %v", ErrUnavailable, name, err)
		}
		purego.RegisterFunc(fn, addr)
	}
	return nil
}
func clError(stage string, code int32) error {
	return fmt.Errorf("gpu: OpenCL %s failed (%d)", stage, code)
}
func openCL(kind uint64) (renderer, error) {
	symbol, unload, err := loadCL()
	if err != nil {
		return nil, fmt.Errorf("%w: OpenCL loader: %v", ErrUnavailable, err)
	}
	var api clAPI
	if err = api.bind(symbol); err != nil {
		unload()
		return nil, err
	}
	var n uint32
	if code := api.platforms(0, nil, &n); code != 0 || n == 0 || n > 1024 {
		unload()
		return nil, fmt.Errorf("%w: OpenCL platforms (%d)", ErrUnavailable, code)
	}
	platforms := make([]uintptr, n)
	if code := api.platforms(n, &platforms[0], nil); code != 0 {
		unload()
		return nil, clError("enumerate platforms", code)
	}
	for _, p := range platforms {
		var count uint32
		if api.devices(p, kind, 0, nil, &count) != 0 || count == 0 || count > 1024 {
			continue
		}
		devices := make([]uintptr, count)
		if api.devices(p, kind, count, &devices[0], nil) != 0 {
			continue
		}
		for _, device := range devices {
			r := &clRenderer{api: api}
			if err = r.init(p, device); err == nil {
				r.unload = unload
				return r, nil
			}
			r.close()
		}
	}
	unload()
	if err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("%w: no matching OpenCL device", ErrUnavailable)
}
func (r *clRenderer) init(platform, device uintptr) error {
	a := &r.api
	var code int32
	props := [...]uintptr{0x1084, platform, 0} // CL_CONTEXT_PLATFORM
	r.context = a.context(&props[0], 1, &device, 0, 0, &code)
	if r.context == 0 {
		return clError("create context", code)
	}
	r.queue = a.queue(r.context, device, 0, &code)
	if r.queue == 0 {
		return clError("create queue", code)
	}
	source := []byte(kernel(clSource) + "\x00")
	ptr := &source[0]
	r.program = a.program(r.context, 1, &ptr, nil, &code)
	runtime.KeepAlive(source)
	if r.program == 0 {
		return clError("create program", code)
	}
	if code = a.build(r.program, 1, &device, 0, 0, 0); code != 0 {
		var size uintptr
		if a.buildInfo(r.program, device, 0x1183, 0, nil, &size) == 0 && size > 1 && size <= 65536 {
			log := make([]byte, size)
			if a.buildInfo(r.program, device, 0x1183, size, &log[0], nil) == 0 {
				return fmt.Errorf("%w: %s", clError("build program", code), log[:size-1])
			}
		}
		return clError("build program", code)
	}
	r.kernel = a.kernel(r.program, "composite", &code)
	if r.kernel == 0 {
		return clError("create kernel", code)
	}
	return nil
}
func (r *clRenderer) close() {
	a := &r.api
	if r.kernel != 0 {
		a.freeKernel(r.kernel)
	}
	if r.program != 0 {
		a.freeProgram(r.program)
	}
	r.trim()
	if r.queue != 0 {
		a.freeQueue(r.queue)
	}
	if r.context != 0 {
		a.freeContext(r.context)
	}
	if r.unload != nil {
		r.unload()
	}
}
func (r *clRenderer) reserve(b *clBuffer, flags uint64, size uintptr) error {
	if size <= b.capacity {
		return nil
	}
	var code int32
	mem := r.api.buffer(r.context, flags, size, 0, &code)
	if mem == 0 {
		return clError("allocate buffer", code)
	}
	if b.handle != 0 {
		r.api.freeBuffer(b.handle)
	}
	*b = clBuffer{mem, size}
	return nil
}
func (r *clRenderer) render(dst *image.RGBA, fills []fill) error {
	return r.draw(dst, fills, false)
}
func (r *clRenderer) renderBackdrop(dst *image.RGBA, fills []fill) error {
	return r.draw(dst, fills, true)
}
func (r *clRenderer) draw(dst *image.RGBA, fills []fill, save bool) error {
	width, height := dst.Rect.Dx(), dst.Rect.Dy()

	a := &r.api
	count := uint32(len(fills) - 1)
	inSize, outSize := uintptr(len(fills))*unsafe.Sizeof(fill{}), uintptr(width*height*4)
	if err := r.reserve(&r.input, 4, inSize); err != nil {
		return err
	} // CL_MEM_READ_ONLY
	if err := r.reserve(&r.output, 1, outSize); err != nil {
		return err
	} // CL_MEM_READ_WRITE, may become a subsequent pass's backdrop
	// Blocking transfers ensure that the driver retains no Go pointer on return.
	if code := a.write(r.queue, r.input.handle, 1, 0, inSize, unsafe.Pointer(&fills[0]), 0, 0, 0); code != 0 {
		return clError("upload", code)
	}
	for i, mem := range [...]uintptr{r.input.handle, r.output.handle} {
		if code := a.arg(r.kernel, uint32(i), unsafe.Sizeof(mem), unsafe.Pointer(&mem)); code != 0 {
			return clError("set buffer", code)
		}
	}
	if code := a.arg(r.kernel, 2, unsafe.Sizeof(count), unsafe.Pointer(&count)); code != 0 {
		return clError("set count", code)
	}
	scene := r.input.handle
	if fills[0].Style[3] != 0 {
		scene = r.scene.handle
	}
	if code := a.arg(r.kernel, 3, unsafe.Sizeof(scene), unsafe.Pointer(&scene)); code != 0 {
		return clError("set backdrop", code)
	}
	size := [2]uintptr{uintptr(width), uintptr(height)}
	if code := a.enqueue(r.queue, r.kernel, 2, nil, &size[0], nil, 0, 0, 0); code != 0 {
		return clError("dispatch", code)
	}

	if save {
		r.scene, r.output = r.output, r.scene
		return nil
	}
	if code := a.read(r.queue, r.output.handle, 1, 0, outSize, unsafe.Pointer(&dst.Pix[0]), 0, 0, 0); code != 0 {
		return clError("readback", code)
	}
	return nil
}

func (r *clRenderer) trim() {
	for _, buf := range []*clBuffer{&r.input, &r.output, &r.scene} {
		if buf.handle != 0 {
			r.api.freeBuffer(buf.handle)
			*buf = clBuffer{}
		}
	}
}
