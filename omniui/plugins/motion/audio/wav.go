package audio

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"

	"github.com/herlanai/omnigo/omniui/plugins/motion/internal/output"
)

func WAV(ctx context.Context, s Sound, path string) error {
	return output.File(ctx, path, func(f *os.File) error { return s.WriteWAV(ctx, f) })
}

// WriteWAV streams 16-bit stereo PCM without requiring a seekable file.
func (s Sound) WriteWAV(ctx context.Context, w io.Writer) error {
	if len(s.Samples)%2 != 0 || s.Len() == 0 || s.Len() > 600*SampleRate {
		return errors.New("audio: invalid PCM length")
	}
	size := uint32(s.Len() * 4)
	header := struct {
		RIFF               [4]byte
		Total              uint32
		Format             [8]byte
		Chunk              uint32
		Encoding, Channels uint16
		Rate, Bytes        uint32
		Align, Bits        uint16
		Data               [4]byte
		Size               uint32
	}{[4]byte{'R', 'I', 'F', 'F'}, size + 36, [8]byte{'W', 'A', 'V', 'E', 'f', 'm', 't', ' '}, 16, 1, 2, SampleRate, SampleRate * 4, 4, 16, [4]byte{'d', 'a', 't', 'a'}, size}
	if err := binary.Write(w, binary.LittleEndian, header); err != nil {
		return err
	}
	var buf [8192]byte
	for src := s.Samples; len(src) > 0; {
		if err := ctx.Err(); err != nil {
			return err
		}
		n := min(len(src), len(buf)/2)
		for i, x := range src[:n] {
			if !(x <= math.MaxFloat32 && x >= -math.MaxFloat32) {
				return errors.New("audio: non-finite sample")
			}
			v := int16(math.Round(float64(min(1, max(-1, x))) * 32767))
			binary.LittleEndian.PutUint16(buf[i*2:], uint16(v))
		}
		if _, err := w.Write(buf[:2*n]); err != nil {
			return err
		}
		src = src[n:]
	}
	return nil
}
