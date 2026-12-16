//go:build darwin && (arm64 || amd64)

package gamegpu

import (
	_ "embed"
	"fmt"
	"image"
	"structs"
	"unsafe"

	"github.com/ebitengine/purego/objc"
	"github.com/herlanai/omnigo/internal/metal"
)

//go:embed game.metal
var shader string

type id = objc.ID

var sel = objc.RegisterName

func class(name string) id { return id(objc.GetClass(name)) }
func str(s string) id      { return class("NSString").Send(sel("stringWithUTF8String:"), s) }
func release(a id) {
	if a != 0 {
		a.Send(sel("release"))
	}
}
func failure(where string, e id) error {
	if e != 0 {
		return fmt.Errorf("gamegpu: %s: %s", where, objc.Send[string](e.Send(sel("localizedDescription")), sel("UTF8String")))
	}
	return fmt.Errorf("gamegpu: %s failed", where)
}

type device struct {
	dev, queue, world, overlay, depth, flat, mesh, atlas, models, quads, target, z, multisample id
	samples                                                                                     int
}

func (d *device) close() {
	for _, v := range []id{d.multisample, d.z, d.target, d.quads, d.models, d.atlas, d.mesh, d.flat, d.depth, d.overlay, d.world, d.queue, d.dev} {
		release(v)
	}
}

const (
	rgba8   = 70
	depth32 = 252
)

func open(vertices []vertex, pixels []byte, bounds image.Rectangle, source string) (backend, error) {
	if err := metal.Load(); err != nil {
		return nil, err
	}
	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))
	dev := metal.Device()
	if dev == 0 {
		return nil, ErrUnavailable
	}
	d := &device{dev: dev, samples: 1}
	if source != "" && dev.Send(sel("supportsTextureSampleCount:"), uintptr(4)) != 0 {
		d.samples = 4
	}
	ok := false
	defer func() {
		if !ok {
			d.close()
		}
	}()
	d.queue = dev.Send(sel("newCommandQueue"))
	if d.queue == 0 {
		return nil, failure("queue", 0)
	}
	var e id
	lib := dev.Send(sel("newLibraryWithSource:options:error:"), str(shader+"\n"+source), id(0), &e)
	if lib == 0 {
		return nil, failure("compile", e)
	}
	defer release(lib)
	for _, pass := range []struct {
		vs, fs          string
		pipeline, depth *id
		blend           bool
	}{
		{"world", "solid", &d.world, &d.depth, false}, {"overlay", "sampleAtlas", &d.overlay, &d.flat, true},
	} {
		if source != "" {
			if pass.blend {
				continue
			}
			pass.vs, pass.fs = "streamWorld", "material"
		}
		v := lib.Send(sel("newFunctionWithName:"), str(pass.vs))
		defer release(v)
		f := lib.Send(sel("newFunctionWithName:"), str(pass.fs))
		defer release(f)
		if v == 0 || f == 0 {
			return nil, failure("shader entry point", 0)
		}
		desc := class("MTLRenderPipelineDescriptor").Send(sel("new"))
		defer release(desc)
		desc.Send(sel("setRasterSampleCount:"), uintptr(d.samples))
		desc.Send(sel("setVertexFunction:"), v)
		desc.Send(sel("setFragmentFunction:"), f)
		desc.Send(sel("setDepthAttachmentPixelFormat:"), uintptr(depth32))
		color := desc.Send(sel("colorAttachments")).Send(sel("objectAtIndexedSubscript:"), uintptr(0))
		color.Send(sel("setPixelFormat:"), uintptr(rgba8))
		ds := class("MTLDepthStencilDescriptor").Send(sel("new"))
		defer release(ds)
		if pass.blend {
			color.Send(sel("setBlendingEnabled:"), true)
			// Premultiplied source over opaque destination.
			color.Send(sel("setDestinationRGBBlendFactor:"), uintptr(5))
			color.Send(sel("setDestinationAlphaBlendFactor:"), uintptr(5))
		} else {
			ds.Send(sel("setDepthCompareFunction:"), uintptr(1)) // less
			ds.Send(sel("setDepthWriteEnabled:"), true)
		}
		*pass.depth = dev.Send(sel("newDepthStencilStateWithDescriptor:"), ds)
		*pass.pipeline = dev.Send(sel("newRenderPipelineStateWithDescriptor:error:"), desc, &e)
		if *pass.pipeline == 0 || *pass.depth == 0 {
			return nil, failure("pipeline", e)
		}
	}
	if source != "" {
		width, height := uintptr(bounds.Dx()), uintptr(bounds.Dy())
		desc := class("MTLTextureDescriptor").Send(sel("texture2DDescriptorWithPixelFormat:width:height:mipmapped:"), uintptr(rgba8), width, height, true)
		desc.Send(sel("setUsage:"), uintptr(1))
		d.atlas = dev.Send(sel("newTextureWithDescriptor:"), desc)
		if d.atlas == 0 {
			return nil, failure("material atlas", 0)
		}
		d.atlas.Send(sel("replaceRegion:mipmapLevel:withBytes:bytesPerRow:"), region{W: width, H: height, D: 1}, uintptr(0), unsafe.Pointer(&pixels[0]), width*4)
		cmd := d.queue.Send(sel("commandBuffer"))
		blit := cmd.Send(sel("blitCommandEncoder"))
		blit.Send(sel("generateMipmapsForTexture:"), d.atlas)
		blit.Send(sel("endEncoding"))
		cmd.Send(sel("commit"))
		cmd.Send(sel("waitUntilCompleted"))
		if cmd.Send(sel("status")) != 4 {
			return nil, failure("mipmaps", cmd.Send(sel("error")))
		}
	} else if !upload(dev, &d.mesh, vertices) || !upload(dev, &d.atlas, pixels) {
		return nil, failure("static buffers", 0)
	}
	ok = true
	return d, nil
}
func upload[T any](dev id, buf *id, data []T) bool {
	if len(data) == 0 {
		return true
	}
	size := uintptr(len(data)) * unsafe.Sizeof(data[0])
	if *buf == 0 || uintptr((*buf).Send(sel("length"))) < size {
		next := dev.Send(sel("newBufferWithLength:options:"), size, uintptr(0))
		if next == 0 {
			return false
		}
		release(*buf)
		*buf = next
	}
	dst := objc.Send[unsafe.Pointer](*buf, sel("contents"))
	if dst == nil {
		return false
	}
	copy(unsafe.Slice((*T)(dst), len(data)), data)
	return true
}

func (d *device) texture(w, h, format, samples int) id {
	desc := class("MTLTextureDescriptor").Send(sel("texture2DDescriptorWithPixelFormat:width:height:mipmapped:"), uintptr(format), uintptr(w), uintptr(h), false)
	desc.Send(sel("setUsage:"), uintptr(4)) // render target
	if samples > 1 {
		desc.Send(sel("setTextureType:"), uintptr(4))
		desc.Send(sel("setSampleCount:"), uintptr(samples))
	}
	if format == depth32 || samples > 1 {
		desc.Send(sel("setStorageMode:"), uintptr(2))
	} else {
		desc.Send(sel("setStorageMode:"), uintptr(0))
	}
	return d.dev.Send(sel("newTextureWithDescriptor:"), desc)
}

type clearColor struct {
	_          structs.HostLayout
	R, G, B, A float64
}
type region struct {
	_                structs.HostLayout
	X, Y, Z, W, H, D uintptr
}

func (d *device) render(r *Renderer, f Frame, cam matrix) error {
	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))
	w, h := f.Width, f.Height
	bounds := image.Rect(0, 0, w, h)
	if r.output == nil || r.output.Rect != bounds {
		target, z := d.texture(w, h, rgba8, 1), d.texture(w, h, depth32, d.samples)
		var ms id
		if d.samples > 1 {
			ms = d.texture(w, h, rgba8, d.samples)
		}
		if target == 0 || z == 0 || d.samples > 1 && ms == 0 {
			release(ms)
			release(target)
			release(z)
			return failure("render targets", 0)
		}
		release(d.multisample)
		d.multisample = ms
		release(d.target)
		release(d.z)
		d.target, d.z = target, z
		r.output = image.NewNRGBA(bounds)
	}
	if !upload(d.dev, &d.mesh, r.stream) || !upload(d.dev, &d.models, r.transforms) || !upload(d.dev, &d.quads, r.sprites) {
		return failure("dynamic buffers", 0)
	}
	pass := class("MTLRenderPassDescriptor").Send(sel("renderPassDescriptor"))
	c := pass.Send(sel("colorAttachments")).Send(sel("objectAtIndexedSubscript:"), uintptr(0))
	c.Send(sel("setTexture:"), d.target)
	c.Send(sel("setLoadAction:"), uintptr(2))
	c.Send(sel("setStoreAction:"), uintptr(1))
	if d.multisample != 0 {
		c.Send(sel("setTexture:"), d.multisample)
		c.Send(sel("setResolveTexture:"), d.target)
		c.Send(sel("setStoreAction:"), uintptr(2))
	}
	bg := f.Background
	c.Send(sel("setClearColor:"), clearColor{R: float64(bg.R) / 255, G: float64(bg.G) / 255, B: float64(bg.B) / 255, A: 1})
	z := pass.Send(sel("depthAttachment"))
	z.Send(sel("setTexture:"), d.z)
	z.Send(sel("setLoadAction:"), uintptr(2))
	cmd := d.queue.Send(sel("commandBuffer"))
	enc := cmd.Send(sel("renderCommandEncoderWithDescriptor:"), pass)
	if enc == 0 {
		return failure("encoder", 0)
	}
	if len(r.transforms) > 0 || len(r.stream) > 0 {
		enc.Send(sel("setRenderPipelineState:"), d.world)
		enc.Send(sel("setDepthStencilState:"), d.depth)
		enc.Send(sel("setVertexBuffer:offset:atIndex:"), d.mesh, uintptr(0), uintptr(0))
		enc.Send(sel("setVertexBytes:length:atIndex:"), unsafe.Pointer(&cam), unsafe.Sizeof(cam), uintptr(2))
		if len(r.stream) > 0 {
			enc.Send(sel("setFragmentTexture:atIndex:"), d.atlas, uintptr(0))
			enc.Send(sel("drawPrimitives:vertexStart:vertexCount:"), uintptr(3), uintptr(0), uintptr(len(r.stream)))
		}
		var offset uintptr
		for _, b := range f.Batches {
			if len(b.Instances) == 0 {
				continue
			}
			s := r.meshes[b.Mesh]
			enc.Send(sel("setVertexBuffer:offset:atIndex:"), d.models, offset, uintptr(1))
			enc.Send(sel("drawPrimitives:vertexStart:vertexCount:instanceCount:"), uintptr(3), uintptr(s.first), uintptr(s.count), uintptr(len(b.Instances)))
			offset += uintptr(len(b.Instances)) * unsafe.Sizeof(matrix{})
		}
	}
	if len(r.sprites) > 0 {
		enc.Send(sel("setRenderPipelineState:"), d.overlay)
		enc.Send(sel("setDepthStencilState:"), d.flat)
		enc.Send(sel("setVertexBuffer:offset:atIndex:"), d.quads, uintptr(0), uintptr(0))
		scale := vec{2 / float32(w), -2 / float32(h)}
		enc.Send(sel("setVertexBytes:length:atIndex:"), unsafe.Pointer(&scale), unsafe.Sizeof(scale), uintptr(1))
		enc.Send(sel("setFragmentBuffer:offset:atIndex:"), d.atlas, uintptr(0), uintptr(0))
		stride := uint32(r.atlas.Dx())
		enc.Send(sel("setFragmentBytes:length:atIndex:"), unsafe.Pointer(&stride), unsafe.Sizeof(stride), uintptr(1))
		enc.Send(sel("drawPrimitives:vertexStart:vertexCount:instanceCount:"), uintptr(3), uintptr(0), uintptr(6), uintptr(len(r.sprites)))
	}
	enc.Send(sel("endEncoding"))
	cmd.Send(sel("commit"))
	cmd.Send(sel("waitUntilCompleted"))
	if cmd.Send(sel("status")) != 4 {
		return failure("command", cmd.Send(sel("error")))
	}
	d.target.Send(sel("getBytes:bytesPerRow:fromRegion:mipmapLevel:"), unsafe.Pointer(&r.output.Pix[0]), uintptr(w*4), region{W: uintptr(w), H: uintptr(h), D: 1}, uintptr(0))
	return nil
}
