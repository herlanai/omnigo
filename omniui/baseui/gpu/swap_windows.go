//go:build windows && (amd64 || arm64)

package gpu

import (
	"image"
	"unsafe"

	"github.com/herlanai/omnigo/omniui/baseui/internal/paintcmd"
	"golang.org/x/sys/windows"
)

// Use the factory of the rendering device, including on hybrid-GPU machines.
type swapRenderer struct {
	*d3dRenderer
	windowTarget
	cache                        uploadCache
	commands                     d3dBuffer
	chain, kernel, texture, view *d3dObject
	extent                       image.Point
	history                      damageHistory
}
type swapDesc struct {
	width, height, numerator, denominator, format, scan, scaling uint32
	samples, quality, usage, count                               uint32
	window                                                       uintptr
	windowed, effect, flags                                      uint32
}

func openNative(hwnd uintptr) (renderer, error) {
	d, err := openD3D11(d3dHardware)
	if err != nil {
		return nil, err
	}
	r := &swapRenderer{d3dRenderer: d}
	if err = r.create(hwnd); err != nil {
		r.close()
		return nil, err
	}
	return r, nil
}
func (r *swapRenderer) create(hwnd uintptr) error {
	if err := r.compile(append([]byte("#define WINDOW 1\n"), compositeHLSL...), &r.kernel); err != nil {
		return err
	}
	var dx, adapter, factory *d3dObject
	iidDevice := windows.GUID{Data1: 0x54ec77fa, Data2: 0x1377, Data3: 0x44e6, Data4: [8]byte{0x8c, 0x32, 0x88, 0xfd, 0x5f, 0x44, 0xc8, 0x4c}}
	iidFactory := windows.GUID{Data1: 0x7b7166ec, Data2: 0x21c7, Data3: 0x44ae, Data4: [8]byte{0xb2, 0x1a, 0xc9, 0xae, 0x32, 0x1a, 0xe3, 0x69}}
	if err := d3dError("query DXGI", r.device.call(0, uintptr(unsafe.Pointer(&iidDevice)), uintptr(unsafe.Pointer(&dx)))); err != nil {
		return err
	}
	defer dx.release()
	if err := d3dError("get adapter", dx.call(7, uintptr(unsafe.Pointer(&adapter)))); err != nil {
		return err
	}
	defer adapter.release()
	if err := d3dError("get factory", adapter.call(6, uintptr(unsafe.Pointer(&iidFactory)), uintptr(unsafe.Pointer(&factory)))); err != nil {
		return err
	}
	defer factory.release()
	desc := swapDesc{format: 28, samples: 1, usage: 0x20, count: 2, window: hwnd, windowed: 1, effect: 4}
	if err := d3dError("create swapchain", factory.call(10, uintptr(unsafe.Pointer(r.device)), uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(&r.chain)))); err != nil {
		return err
	}
	factory.call(8, hwnd, 2) // leave Alt+Enter to the application
	return nil
}
func (r *swapRenderer) trim() {
	r.d3dRenderer.trim()
	r.releaseTarget()
}
func (r *swapRenderer) releaseTarget() {
	r.commands.release()
	r.commands = d3dBuffer{}
	r.cache = uploadCache{}
	r.view.release()
	r.texture.release()
	r.texture, r.view = nil, nil
	r.history = damageHistory{}
}
func (r *swapRenderer) close() {
	r.trim()
	r.kernel.release()
	r.chain.release()
	r.context.call(111) // Flush outstanding references before replacing the swapchain
	r.d3dRenderer.close()
}
func (r *swapRenderer) presentControls(dst *image.RGBA, s *controlScratch, f paintcmd.Frame) error {
	if r.size.X <= 0 || r.size.Y <= 0 {
		return r.render(dst, s.data)
	}
	if r.extent != r.size {
		// The current frame may already have a prepared backdrop.
		r.releaseTarget()
		if err := d3dError("resize buffers", r.chain.call(13, 0, uintptr(r.size.X), uintptr(r.size.Y), 0, 0)); err != nil {
			return err
		}
		r.extent = r.size
	}
	if r.texture == nil {
		desc := [11]uint32{uint32(r.size.X), uint32(r.size.Y), 1, 1, 28, 1, 0, 0, bindUnorderedAccess, 0, 0}
		if err := d3dError("create persistent texture", r.device.call(5, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&r.texture)))); err != nil {
			return err
		}
		if err := d3dError("create texture view", r.device.call(8, uintptr(unsafe.Pointer(r.texture)), 0, uintptr(unsafe.Pointer(&r.view)))); err != nil {
			r.trim()
			return err
		}
	}
	dirty := r.history.update(dst.Rect, f, s.regions).Intersect(image.Rectangle{Max: r.size})
	ctx := r.context
	if !dirty.Empty() {
		needed := uint32((len(s.data) + 63) / 64 * 64)
		if r.commands.count < needed {
			if err := r.commands.ensure(r.device, needed, 64, bindShaderResource); err != nil {
				return err
			}
			r.cache = uploadCache{}
		}
		s.data[0].Bounds = [4]float32{float32(dst.Rect.Dx()), float32(dst.Rect.Dy())}
		s.data[0].Bottom = [4]float32{float32(dirty.Min.X), float32(dirty.Min.Y), float32(dirty.Max.X), float32(dirty.Max.Y)}
		r.cache.update(s.data, func(int) {}, func(offset int, b []byte) {
			box := [6]uint32{uint32(offset), 0, 0, uint32(offset + len(b)), 1, 1}
			ctx.call(48, uintptr(unsafe.Pointer(r.commands.data)), 0, uintptr(unsafe.Pointer(&box)), uintptr(unsafe.Pointer(&b[0])), 0, 0)
		})
		ctx.call(67, 0, 1, uintptr(unsafe.Pointer(&r.commands.view)))
		if f.Backdrop {
			ctx.call(67, 1, 1, uintptr(unsafe.Pointer(&r.scene.view)))
		}
		ctx.call(68, 0, 1, uintptr(unsafe.Pointer(&r.view)), 0)
		ctx.call(69, uintptr(unsafe.Pointer(r.kernel)), 0, 0)
		ctx.call(41, uintptr((dirty.Dx()+7)/8), uintptr((dirty.Dy()+7)/8), 1)
		ctx.call(110)
	}
	iid := windows.GUID{Data1: 0x6f15aaf2, Data2: 0xd208, Data3: 0x4e89, Data4: [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
	var back *d3dObject
	if err := d3dError("get back buffer", r.chain.call(9, 0, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&back)))); err != nil {
		return err
	}
	ctx.call(47, uintptr(unsafe.Pointer(back)), uintptr(unsafe.Pointer(r.texture)))
	back.release()
	if err := d3dError("present", r.chain.call(8, 1, 0)); err != nil {
		return err
	}
	r.presented = true
	return nil
}
