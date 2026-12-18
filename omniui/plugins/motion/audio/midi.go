package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"sort"

	"github.com/herlanai/omnigo/omniui/plugins/motion/internal/output"
)

// MIDI writes an editable format-1 score at 480 ticks per quarter note.
// Each track needs one zero-based GM program. DrumKit and Kick use channel 10.
// Only explicit beat-based notes are supported, not recorded audio or mix effects.
func MIDI(ctx context.Context, c Composition, programs []int, path string) error {
	const ppq = 480
	if c.Tempo == 0 {
		c.Tempo = 120
	}
	if c.BeatsPerBar == 0 {
		c.BeatsPerBar = 4
	}
	if len(c.Tracks) == 0 || len(c.Tracks) > 16 || len(c.Tracks) != len(programs) || c.Compose != nil || len(c.Clips) != 0 || c.Duration != 0 || c.Bars < 1 || c.Bars > 65536 || c.BeatsPerBar < 1 || c.BeatsPerBar > 64 || !(c.Tempo >= 4 && c.Tempo <= 1000) || float64(c.Bars*c.BeatsPerBar)*60/c.Tempo > 600 {
		return errors.New("audio: expected beat-based MIDI tracks and matching GM programs")
	}
	var file, track bytes.Buffer
	file.WriteString("MThd")
	file.Write([]byte{0, 0, 0, 6, 0, 1, 0, byte(len(programs) + 1), 1, 224})
	delta := func(t int) {
		var buf [4]byte
		i := 3
		buf[i] = byte(t & 127)
		for t >>= 7; t > 0; t >>= 7 {
			i--
			buf[i] = byte(t&127) | 128
		}
		track.Write(buf[i:])
	}
	end := ppq * c.Bars * c.BeatsPerBar
	finish := func(last int) {
		delta(end - last)
		track.Write([]byte{255, 47, 0})
		file.WriteString("MTrk")
		file.Write(binary.BigEndian.AppendUint32(nil, uint32(track.Len())))
		file.Write(track.Bytes())
		track.Reset()
	}
	us := int(math.Round(60000000 / c.Tempo))
	track.Write([]byte{0, 255, 81, 3, byte(us >> 16), byte(us >> 8), byte(us), 0, 255, 88, 4, byte(c.BeatsPerBar), 2, 24, 8})
	finish(0)
	type event struct {
		at            int
		key, velocity byte
	}
	melodic, drums := 0, false
	for i, tr := range c.Tracks {
		if err := ctx.Err(); err != nil {
			return err
		}
		if programs[i] < 0 || programs[i] > 127 {
			return errors.New("audio: invalid GM program")
		}
		ch := 9
		if tr.Instrument == DrumKit || tr.Instrument == Kick {
			if drums {
				return errors.New("audio: MIDI supports one drum track")
			}
			drums = true
		} else {
			if melodic == 9 {
				melodic++
			}
			ch = melodic
			melodic++
			if ch > 15 {
				return errors.New("audio: too many melodic tracks")
			}
		}
		track.Write([]byte{0, 192 | byte(ch), byte(programs[i])})
		var events []event
		for j, n := range tr.Notes {
			if j%1024 == 0 && ctx.Err() != nil {
				return ctx.Err()
			}
			if !(n.Beat >= 0 && n.Beat <= 1e6 && n.Beats > 0 && n.Beats <= 1e6 && n.MIDI >= 0 && n.MIDI <= 127 && n.Velocity >= 0 && n.Velocity <= 1) {
				return errors.New("audio: invalid MIDI note")
			}
			start := int(math.Round(n.Beat * ppq))
			if start >= end || n.Velocity == 0 {
				continue
			}
			stop := min(end, max(start+1, int(math.Round((n.Beat+n.Beats)*ppq))))
			events = append(events, event{start, byte(n.MIDI), byte(max(1, math.Round(n.Velocity*127)))}, event{stop, byte(n.MIDI), 0})
		}
		sort.SliceStable(events, func(i, j int) bool {
			a, b := events[i], events[j]
			if a.at == b.at {
				return a.velocity < b.velocity
			}
			return a.at < b.at
		})
		last := 0
		for _, e := range events {
			delta(e.at - last)
			track.Write([]byte{144 | byte(ch), e.key, e.velocity})
			last = e.at
		}
		finish(last)
	}
	return output.File(ctx, path, func(f *os.File) error { _, err := file.WriteTo(f); return err })
}
