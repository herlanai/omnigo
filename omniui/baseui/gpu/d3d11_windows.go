//go:build windows && (amd64 || arm64)

package gpu

import (
	_ "embed"
	"errors"
	"fmt"
	"image"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

//go:embed composite.hlsl
var compositeSource string

var compositeHLSL = []byte(kernel(compositeSource))

var (
	createDevice  = windows.NewLazySystemDLL("d3d11.dll").NewProc("D3D11CreateDevice")
	compileShader = windows.NewLazySystemDLL("d3dcompiler_47.dll").NewProc("D3DCompile")
)

const d3dHardware = 1 // D3D_DRIVER_TYPE_HARDWARE

func openRenderer() (renderer, error) {
	r, err := openD3D11(d3dHardware)
	if err == nil {
		return r, nil
	}
	cl, clErr := openCL(clGPU)
	if clErr != nil {
		return nil, errors.Join(fmt.Errorf("%w: %w", ErrUnavailable, err), clErr)
	}
	return cl, nil
}

// The renderer owns an immediate context. All COM calls are synchronous
// with respect to Go memory, and each successful creation owns one reference.
type d3dObject struct{ vtable *uintptr }

//go:uintptrescapes
func (o *d3dObject) call(slot int, args ...uintptr) uintptr {
	fn := *(*uintptr)(unsafe.Add(unsafe.Pointer(o.vtable), uintptr(slot)*unsafe.Sizeof(uintptr(0))))
	result, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return result
}

func (o *d3dObject) release() {
	if o != nil {
		o.call(2) // IUnknown::Release
	}
}

func d3dError(op string, hr uintptr) error {
	if int32(hr) < 0 {
		return fmt.Errorf("Direct3D 11 %s failed (HRESULT %#08x)", op, uint32(hr))
	}
	return nil
}

type d3dRenderer struct {
	device, context, shader *d3dObject
	input, output, scene    d3dBuffer
}

func (r *d3dRenderer) trim() {
	r.input.release()
	r.output.release()
	r.scene.release()
	r.scene = d3dBuffer{}
	r.input, r.output = d3dBuffer{}, d3dBuffer{}
}
func (r *d3dRenderer) close() {
	r.trim()
	r.shader.release()
	r.context.release()
	r.device.release()
}

func openD3D11(driver uintptr) (*d3dRenderer, error) {
	for _, proc := range []*windows.LazyProc{createDevice, compileShader} {
		if err := proc.Find(); err != nil {
			return nil, err
		}
	}
	r := new(d3dRenderer)
	level := uint32(0xb000) // D3D_FEATURE_LEVEL_11_0, required by cs_5_0
	hr, _, _ := createDevice.Call(0, driver, 0, 0, uintptr(unsafe.Pointer(&level)), 1, 7,
		uintptr(unsafe.Pointer(&r.device)), 0, uintptr(unsafe.Pointer(&r.context)))
	if err := d3dError("create device", hr); err != nil {
		r.close()
		return nil, err
	}
	if err := r.compile(compositeHLSL, &r.shader); err != nil {
		r.close()
		return nil, err
	}
	return r, nil
}
func (r *d3dRenderer) compile(source []byte, shader **d3dObject) error {
	var code, diagnostics *d3dObject
	entry, target := []byte("main\x00"), []byte("cs_5_0\x00")
	hr, _, _ := compileShader.Call(uintptr(unsafe.Pointer(&source[0])), uintptr(len(source)), 0, 0, 0,
		uintptr(unsafe.Pointer(&entry[0])), uintptr(unsafe.Pointer(&target[0])), 0, 0,
		uintptr(unsafe.Pointer(&code)), uintptr(unsafe.Pointer(&diagnostics)))
	defer code.release()
	defer diagnostics.release()
	if err := d3dError("compile shader", hr); err != nil {
		return err
	}
	return d3dError("create compute shader", r.device.call(18, code.call(3), code.call(4), 0, uintptr(unsafe.Pointer(shader))))
}

type bufferDesc struct {
	bytes, usage, bind, cpuAccess, misc, stride uint32
}

type d3dBuffer struct {
	data, view, staging *d3dObject
	count               uint32
}

func (b *d3dBuffer) release() {
	b.staging.release()
	b.view.release()
	b.data.release()
}

const (
	bindShaderResource  = 8
	bindUnorderedAccess = 128
)

// Reuse equal-sized buffers. A full UpdateSubresource reads exactly the
// resource's byte width, so never use a larger input than the supplied slice.
func (b *d3dBuffer) ensure(device *d3dObject, count, stride, bind uint32) error {
	if b.count == count {
		return nil
	}
	next := d3dBuffer{count: count}
	desc := bufferDesc{bytes: count * stride, bind: bind, misc: 0x40, stride: stride} // structured
	hr := device.call(3, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&next.data)))
	if err := d3dError("create buffer", hr); err != nil {
		return err
	}
	slot := 7 // CreateShaderResourceView
	if bind == bindUnorderedAccess {
		slot = 8 // CreateUnorderedAccessView
	}
	// DXGI_FORMAT_UNKNOWN, BUFFER, first element 0, no UAV flags.
	view := [6]uint32{0, 1, 0, count}
	hr = device.call(slot, uintptr(unsafe.Pointer(next.data)), uintptr(unsafe.Pointer(&view)), uintptr(unsafe.Pointer(&next.view)))
	if err := d3dError("create buffer view", hr); err != nil {
		next.release()
		return err
	}
	if bind == bindUnorderedAccess {
		read := bufferDesc{bytes: desc.bytes, usage: 3, cpuAccess: 0x20000} // STAGING, READ
		hr = device.call(3, uintptr(unsafe.Pointer(&read)), 0, uintptr(unsafe.Pointer(&next.staging)))
		if err := d3dError("create readback buffer", hr); err != nil {
			next.release()
			return err
		}
	}
	b.release()
	*b = next
	return nil
}

func (r *d3dRenderer) render(dst *image.RGBA, fills []fill) error {
	return r.draw(dst, fills, false)
}
func (r *d3dRenderer) renderBackdrop(dst *image.RGBA, fills []fill) error {
	return r.draw(dst, fills, true)
}
func (r *d3dRenderer) draw(dst *image.RGBA, fills []fill, save bool) error {
	width, height := dst.Rect.Dx(), dst.Rect.Dy()

	if err := r.input.ensure(r.device, uint32(len(fills)), uint32(unsafe.Sizeof(fill{})), bindShaderResource); err != nil {
		return err
	}
	if err := r.output.ensure(r.device, uint32(width*height), 4, bindUnorderedAccess); err != nil {
		return err
	}
	fills[0].Bounds = [4]float32{float32(width), float32(height), float32(len(fills) - 1)}
	ctx := r.context
	ctx.call(48, uintptr(unsafe.Pointer(r.input.data)), 0, 0, uintptr(unsafe.Pointer(&fills[0])), 0, 0) // UpdateSubresource
	ctx.call(67, 0, 1, uintptr(unsafe.Pointer(&r.input.view)))                                          // CSSetShaderResources
	if fills[0].Style[3] != 0 {
		ctx.call(67, 1, 1, uintptr(unsafe.Pointer(&r.scene.view)))
	}
	ctx.call(68, 0, 1, uintptr(unsafe.Pointer(&r.output.view)), 0) // CSSetUnorderedAccessViews
	ctx.call(69, uintptr(unsafe.Pointer(r.shader)), 0, 0)          // CSSetShader
	ctx.call(41, uintptr((width+7)/8), uintptr((height+7)/8), 1)   // Dispatch
	ctx.call(110)                                                  // ClearState releases bindings before copying or resizing.
	if save {
		if err := r.scene.ensure(r.device, uint32(width*height), 4, bindShaderResource); err != nil {
			return err
		}
		ctx.call(47, uintptr(unsafe.Pointer(r.scene.data)), uintptr(unsafe.Pointer(r.output.data))) // CopyResource
		return nil
	}
	staging := uintptr(unsafe.Pointer(r.output.staging))
	ctx.call(47, staging, uintptr(unsafe.Pointer(r.output.data))) // CopyResource
	var mapped struct {
		data                 unsafe.Pointer
		rowPitch, depthPitch uint32
	}
	hr := ctx.call(14, staging, 0, 1, 0, uintptr(unsafe.Pointer(&mapped))) // Map READ
	if err := d3dError("map readback buffer", hr); err != nil {
		return err
	}
	defer ctx.call(15, staging, 0) // Unmap

	copy(dst.Pix, unsafe.Slice((*byte)(mapped.data), width*height*4))
	return nil
}
