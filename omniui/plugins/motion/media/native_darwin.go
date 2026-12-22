//go:build darwin && !ios && (arm64 || amd64)

package media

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
)

func init() { nativeFrame = readAVFrame }

type mediaTime struct {
	Value int64
	Scale int32
	Flags uint32
	Epoch int64
}
type frameSize struct{ W, H float64 }
type frameRect struct{ X, Y, W, H float64 }
type graphicsAPI struct {
	createSpace                       func() uintptr
	freeSpace, freeImage, freeContext func(uintptr)
	width, height                     func(uintptr) uintptr
	create                            func(unsafe.Pointer, uintptr, uintptr, uintptr, uintptr, uintptr, uint32) uintptr
	draw                              func(uintptr, frameRect, uintptr)
}

var avDecoder = sync.OnceValues(func() (*graphicsAPI, error) {
	for _, name := range []string{"AVFoundation", "CoreGraphics"} {
		if _, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			return nil, err
		}
	}
	a := &graphicsAPI{}
	for name, fn := range map[string]any{
		"CGColorSpaceCreateDeviceRGB": &a.createSpace, "CGColorSpaceRelease": &a.freeSpace, "CGImageRelease": &a.freeImage,
		"CGContextRelease": &a.freeContext, "CGImageGetWidth": &a.width, "CGImageGetHeight": &a.height,
		"CGBitmapContextCreate": &a.create, "CGContextDrawImage": &a.draw,
	} {
		p, err := purego.Dlsym(purego.RTLD_DEFAULT, name)
		if err != nil {
			return nil, err
		}
		purego.RegisterFunc(fn, p)
	}
	return a, nil
})

func readAVFrame(ctx context.Context, path string, at time.Duration, width, height int) (*image.RGBA, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	api, err := avDecoder()
	if err != nil {
		return nil, err
	}
	class := func(s string) objc.ID { return objc.ID(objc.GetClass(s)) }
	sel := objc.RegisterName
	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))
	url := class("NSURL").Send(sel("fileURLWithPath:"), class("NSString").Send(sel("stringWithUTF8String:"), path))
	asset := class("AVURLAsset").Send(sel("URLAssetWithURL:options:"), url, objc.ID(0))
	if asset == 0 {
		return nil, errors.New("motion: cannot open movie")
	}
	decoder := class("AVAssetImageGenerator").Send(sel("assetImageGeneratorWithAsset:"), asset)
	if decoder == 0 {
		return nil, ErrNativeFrameUnavailable
	}
	decoder.Send(sel("setAppliesPreferredTrackTransform:"), true)
	decoder.Send(sel("setMaximumSize:"), frameSize{float64(width), float64(height)})
	zero := mediaTime{Scale: 1, Flags: 1}
	decoder.Send(sel("setRequestedTimeToleranceBefore:"), zero)
	decoder.Send(sel("setRequestedTimeToleranceAfter:"), zero)
	var problem objc.ID
	stamp := mediaTime{Value: int64(at), Scale: 1_000_000_000, Flags: 1}
	ref := uintptr(decoder.Send(sel("copyCGImageAtTime:actualTime:error:"), stamp, uintptr(0), &problem))
	if ref == 0 {
		if problem != 0 {
			return nil, fmt.Errorf("motion: %s", objc.Send[string](problem.Send(sel("localizedDescription")), sel("UTF8String")))
		}
		return nil, errors.New("motion: frame unavailable")
	}
	defer api.freeImage(ref)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	w, h := api.width(ref), api.height(ref)
	if w == 0 || h == 0 || w > uintptr(width) || h > uintptr(height) {
		return nil, errors.New("motion: decoder exceeded requested bounds")
	}
	space := api.createSpace()
	if space == 0 {
		return nil, errors.New("motion: device RGB unavailable")
	}
	defer api.freeSpace(space)
	img := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	var pin runtime.Pinner
	pin.Pin(&img.Pix[0])
	defer pin.Unpin()
	bitmap := api.create(unsafe.Pointer(&img.Pix[0]), w, h, 8, uintptr(img.Stride), space, 1|4<<12)
	if bitmap == 0 {
		return nil, errors.New("motion: bitmap context unavailable")
	}
	defer api.freeContext(bitmap)
	api.draw(bitmap, frameRect{W: float64(w), H: float64(h)}, ref)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return img, nil
}
