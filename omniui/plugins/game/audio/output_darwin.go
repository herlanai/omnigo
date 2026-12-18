//go:build darwin && !ios && (arm64 || amd64)

package gameaudio

import (
	"fmt"
	"github.com/ebitengine/purego"
	"sync"
	"sync/atomic"
	"unsafe"
)

// AudioStreamBasicDescription and the prefix of AudioQueueBuffer.
type format struct {
	Rate                                                       float64
	ID, Flags, Packet, Frames, Frame, Channels, Bits, Reserved uint32
}
type buffer struct {
	Capacity uint32
	Data     unsafe.Pointer
	Size     uint32
}

var aq struct {
	once     sync.Once
	err      error
	callback uintptr
	create   func(*format, uintptr, uintptr, uintptr, uintptr, uint32, *uintptr) int32
	alloc    func(uintptr, uint32, **buffer) int32
	enqueue  func(uintptr, *buffer, uint32, uintptr) int32
	start    func(uintptr, uintptr) int32
	dispose  func(uintptr, bool) int32
	active   sync.Map
}

type output struct {
	queue   uintptr
	write   func([]float32)
	failure atomic.Int32
	closed  atomic.Bool
	once    sync.Once
	err     error
}

func load() {
	lib, err := purego.Dlopen("/System/Library/Frameworks/AudioToolbox.framework/AudioToolbox", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		aq.err = err
		return
	}
	purego.RegisterLibFunc(&aq.create, lib, "AudioQueueNewOutput")
	purego.RegisterLibFunc(&aq.alloc, lib, "AudioQueueAllocateBuffer")
	purego.RegisterLibFunc(&aq.enqueue, lib, "AudioQueueEnqueueBuffer")
	purego.RegisterLibFunc(&aq.start, lib, "AudioQueueStart")
	purego.RegisterLibFunc(&aq.dispose, lib, "AudioQueueDispose")
	aq.callback = purego.NewCallback(func(_ uintptr, q uintptr, b *buffer) {
		if o, ok := aq.active.Load(q); ok {
			o.(*output).fill(b)
		}
	})
}
func (o *output) fill(b *buffer) {
	if o.closed.Load() {
		return
	}
	o.write(unsafe.Slice((*float32)(b.Data), int(b.Capacity)/4))
	b.Size = b.Capacity
	if code := aq.enqueue(o.queue, b, 0, 0); code != 0 && !o.closed.Load() {
		o.failure.Store(code)
	}
}
func status(code int32) error {
	if code != 0 {
		return fmt.Errorf("gameaudio: AudioQueue status %d", code)
	}
	return nil
}
func (o *output) Err() error { return status(o.failure.Load()) }
func (o *output) Close() error {
	o.once.Do(func() { o.closed.Store(true); aq.active.Delete(o.queue); o.err = status(aq.dispose(o.queue, true)) })
	return o.err
}

// Open starts a device queue. Close it before discarding the mixer.
func Open(m *Mixer) (Output, error) {
	if m == nil {
		return nil, ErrUnavailable
	}
	return OpenPCM(m.Mix)
}

// OpenPCM streams stereo 48 kHz PCM. The audio-thread callback must fill all
// samples immediately without blocking, retaining the buffer or calling Close.
func OpenPCM(write func([]float32)) (Output, error) {
	if write == nil {
		return nil, ErrUnavailable
	}
	aq.once.Do(load)
	if aq.err != nil {
		return nil, aq.err
	}
	o := &output{write: write}
	f := format{Rate: SampleRate, ID: 0x6c70636d, Flags: 9, Packet: 8, Frames: 1, Frame: 8, Channels: 2, Bits: 32}
	if err := status(aq.create(&f, aq.callback, 0, 0, 0, 0, &o.queue)); err != nil {
		return nil, err
	}
	aq.active.Store(o.queue, o)
	for range 3 {
		var b *buffer
		if err := status(aq.alloc(o.queue, 512*8, &b)); err != nil {
			o.Close()
			return nil, err
		}
		o.fill(b)
		if err := o.Err(); err != nil {
			o.Close()
			return nil, err
		}
	}
	if err := status(aq.start(o.queue, 0)); err != nil {
		o.Close()
		return nil, err
	}
	return o, nil
}
