//go:build darwin && !ios && (arm64 || amd64)

package export

import (
	"context"
	"errors"
	"fmt"
	"image"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/herlanai/omnigo/omniui/plugins/motion/timeline"
)

func init() { encodeNative = writeAVFoundation }

type mediaTime struct {
	Value     int64
	Timescale int32
	Flags     uint32
	Epoch     int64
}

type avAPI struct {
	key          map[string]objc.ID
	createPool   func(uintptr, uintptr, objc.ID, *uintptr) int32
	releasePool  func(uintptr)
	allocate     func(uintptr, uintptr, *uintptr) int32
	lock, unlock func(uintptr, uintptr) int32
	data         func(uintptr) unsafe.Pointer
	stride       func(uintptr) uintptr
	release      func(uintptr)
}

var avFoundation = sync.OnceValues(func() (*avAPI, error) {
	for _, name := range []string{"AVFoundation", "CoreVideo"} {
		if _, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			return nil, err
		}
	}
	a := &avAPI{key: map[string]objc.ID{}}
	var copyPointer func(*objc.ID, uintptr, uintptr) uintptr
	for name, fn := range map[string]any{"memcpy": &copyPointer, "CVPixelBufferPoolCreate": &a.createPool, "CVPixelBufferPoolRelease": &a.releasePool, "CVPixelBufferPoolCreatePixelBuffer": &a.allocate, "CVPixelBufferLockBaseAddress": &a.lock, "CVPixelBufferUnlockBaseAddress": &a.unlock, "CVPixelBufferGetBaseAddress": &a.data, "CVPixelBufferGetBytesPerRow": &a.stride, "CVBufferRelease": &a.release} {
		p, err := purego.Dlsym(purego.RTLD_DEFAULT, name)
		if err != nil {
			return nil, err
		}
		purego.RegisterFunc(fn, p)
	}
	for _, k := range []string{"AVVideoCodecKey", "AVVideoCodecTypeH264", "AVVideoWidthKey", "AVVideoHeightKey", "AVMediaTypeVideo", "AVFileTypeMPEG4", "kCVPixelBufferWidthKey", "kCVPixelBufferHeightKey", "kCVPixelBufferPixelFormatTypeKey"} {
		symbol, err := purego.Dlsym(purego.RTLD_DEFAULT, k)
		if err != nil {
			return nil, err
		}
		var id objc.ID
		copyPointer(&id, symbol, unsafe.Sizeof(id))
		if id == 0 {
			return nil, ErrNativeVideoUnavailable
		}
		a.key[k] = id
	}
	return a, nil
})

func avError(operation string, e objc.ID) error {
	if e == 0 {
		return fmt.Errorf("motion: AVFoundation %s failed", operation)
	}
	return fmt.Errorf("motion: %s: %s", operation, objc.Send[string](e.Send(objc.RegisterName("localizedDescription")), objc.RegisterName("UTF8String")))
}
func writeAVFoundation(ctx context.Context, c timeline.Composition, name string, o Options, frames int) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	a, err := avFoundation()
	if err != nil {
		return err
	}
	sel := objc.RegisterName
	class := func(name string) objc.ID { return objc.ID(objc.GetClass(name)) }
	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))
	url := class("NSURL").Send(sel("fileURLWithPath:"), class("NSString").Send(sel("stringWithUTF8String:"), name))
	var problem objc.ID
	key := a.key
	writer := class("AVAssetWriter").Send(sel("assetWriterWithURL:fileType:error:"), url, key["AVFileTypeMPEG4"], &problem)
	if writer == 0 {
		return avError("create", problem)
	}
	num := func(n int) objc.ID { return class("NSNumber").Send(sel("numberWithInteger:"), int64(n)) }
	settings, attrs := class("NSMutableDictionary").Send(sel("dictionary")), class("NSMutableDictionary").Send(sel("dictionary"))
	set := sel("setObject:forKey:")
	settings.Send(set, key["AVVideoCodecTypeH264"], key["AVVideoCodecKey"])
	settings.Send(set, num(c.Width), key["AVVideoWidthKey"])
	settings.Send(set, num(c.Height), key["AVVideoHeightKey"])
	attrs.Send(set, num(0x42475241), key["kCVPixelBufferPixelFormatTypeKey"])
	attrs.Send(set, num(c.Width), key["kCVPixelBufferWidthKey"])
	attrs.Send(set, num(c.Height), key["kCVPixelBufferHeightKey"])
	input := class("AVAssetWriterInput").Send(sel("assetWriterInputWithMediaType:outputSettings:"), key["AVMediaTypeVideo"], settings)
	if input == 0 || !objc.Send[bool](writer, sel("canAddInput:"), input) {
		return errors.New("motion: H.264 settings rejected")
	}
	adapter := class("AVAssetWriterInputPixelBufferAdaptor").Send(sel("assetWriterInputPixelBufferAdaptorWithAssetWriterInput:sourcePixelBufferAttributes:"), input, attrs)
	if adapter == 0 {
		return ErrNativeVideoUnavailable
	}
	writer.Send(sel("addInput:"), input)
	if !objc.Send[bool](writer, sel("startWriting")) {
		return avError("start", writer.Send(sel("error")))
	}
	defer func() {
		if writer.Send(sel("status")) == 1 {
			writer.Send(sel("cancelWriting"))
		}
	}()
	pts := func(i int) mediaTime { return mediaTime{Value: int64(i), Timescale: int32(c.FPS), Flags: 1} }
	writer.Send(sel("startSessionAtSourceTime:"), pts(0))
	var buffers uintptr
	if a.createPool(0, 0, attrs, &buffers) != 0 || buffers == 0 {
		return errors.New("motion: pixel buffer pool unavailable")
	}
	defer a.releasePool(buffers)
	err = Frames(ctx, c, o, func(index int, img *image.RGBA) error {
		inner := class("NSAutoreleasePool").Send(sel("new"))
		defer inner.Send(sel("drain"))
		deadline := time.Now().Add(30 * time.Second)
		for !objc.Send[bool](input, sel("isReadyForMoreMediaData")) {
			if writer.Send(sel("status")) != 1 {
				return avError("encode", writer.Send(sel("error")))
			}
			if time.Now().After(deadline) {
				return errors.New("motion: native encoder stalled")
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Millisecond):
			}
		}
		if img.Rect.Dx() != c.Width || img.Rect.Dy() != c.Height {
			return errors.New("motion: unexpected frame size")
		}
		var buffer uintptr
		if status := a.allocate(0, uintptr(buffers), &buffer); status != 0 || buffer == 0 {
			return fmt.Errorf("motion: pixel buffer at frame %d (CoreVideo %d): %w", index, status, avError("write", writer.Send(sel("error"))))
		}
		defer a.release(buffer)
		if err := a.copyFrame(buffer, img); err != nil {
			return err
		}
		if !objc.Send[bool](adapter, sel("appendPixelBuffer:withPresentationTime:"), buffer, pts(index)) {
			return avError("append", writer.Send(sel("error")))
		}
		return nil
	})
	if err != nil {
		return err
	}
	input.Send(sel("markAsFinished"))
	writer.Send(sel("endSessionAtSourceTime:"), pts(frames))
	// Keep the writer and the private destination alive until AVFoundation
	// drains its references, including when cancellation races finalization.
	done := make(chan struct{})
	completed := objc.NewBlock(func(_ objc.Block) { close(done) })
	writer.Send(sel("finishWritingWithCompletionHandler:"), completed)
	completed.Release()
	<-done
	if writer.Send(sel("status")) != 2 {
		return avError("finalize", writer.Send(sel("error")))
	}
	return ctx.Err()
}
func (a *avAPI) copyFrame(buffer uintptr, src *image.RGBA) error {
	if a.lock(buffer, 0) != 0 {
		return errors.New("motion: lock failed")
	}
	defer a.unlock(buffer, 0)
	stride := int(a.stride(buffer))
	base := a.data(buffer)
	if base == nil || stride < src.Rect.Dx()*4 {
		return fmt.Errorf("motion: invalid native frame (stride %d, width %d, null %v)", stride, src.Rect.Dx(), base == nil)
	}
	for y := 0; y < src.Rect.Dy(); y++ {
		row := unsafe.Slice((*byte)(unsafe.Add(base, y*stride)), src.Rect.Dx()*4)
		in := src.Pix[y*src.Stride : y*src.Stride+len(row)]
		for i := 0; i < len(row); i += 4 {
			row[i], row[i+1], row[i+2], row[i+3] = in[i+2], in[i+1], in[i], 255
		}
	}
	return nil
}
