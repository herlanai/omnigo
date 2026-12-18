// Package sf2 connects trusted SoundFont banks and standard MIDI files to Motion.
package sf2

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"time"

	"github.com/herlanai/omnigo/omniui/plugins/motion/audio"
	"github.com/sinshu/go-meltysynth/meltysynth"
)

type Bank struct{ font *meltysynth.SoundFont }
type Preset struct {
	Bank, Program int
	Name          string
}
type patch struct {
	font          *meltysynth.SoundFont
	bank, program int
}

// Malformed font tables can trigger bounds panics inside the decoder.
func decoderError(err *error) {
	if v := recover(); v != nil {
		*err = fmt.Errorf("sf2: malformed input: %v", v)
	}
}

// Open parses a local SF2 file once. The resulting bank is read-only.
func Open(path string) (bank *Bank, err error) {
	defer decoderError(&err)
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() < 12 || info.Size() > 512<<20 {
		return nil, errors.New("sf2: invalid bank size")
	}
	sf, err := meltysynth.NewSoundFont(f)
	if err != nil {
		return nil, err
	}
	if len(sf.Presets) == 0 {
		return nil, errors.New("sf2: no presets")
	}
	return &Bank{sf}, nil
}
func (b *Bank) Presets() []Preset {
	presets := make([]Preset, len(b.font.Presets))
	for i, p := range b.font.Presets {
		presets[i] = Preset{int(p.BankNumber), int(p.PatchNumber), p.Name}
	}
	return presets
}
func (b *Bank) Patch(bank, program int) (audio.Patch, error) {
	for _, p := range b.font.Presets {
		if int(p.BankNumber) == bank && int(p.PatchNumber) == program && bank >= 0 && bank <= 255 && program >= 0 && program < 128 {
			return patch{b.font, bank, program}, nil
		}
	}
	return nil, fmt.Errorf("sf2: preset %d/%d unavailable", bank, program)
}
func synth(sf *meltysynth.SoundFont) (*meltysynth.Synthesizer, error) {
	settings := meltysynth.NewSynthesizerSettings(audio.SampleRate)
	settings.BlockSize = 16
	return meltysynth.NewSynthesizer(sf, settings)
}

type event struct{ at, key, velocity int }

func (p patch) Mix(ctx context.Context, out []float32, notes []audio.Event, l, r float64) (err error) {
	defer decoderError(&err)
	s, err := synth(p.font)
	if err != nil {
		return err
	}
	var channel int32
	if p.bank >= 128 {
		channel = 9
	}
	s.ProcessMidiMessage(channel, 0xb0, 0, int32(p.bank%128))
	s.ProcessMidiMessage(channel, 0xc0, int32(p.program), 0)
	events := make([]event, 0, 2*len(notes))
	for _, n := range notes {
		events = append(events, event{n.Start, n.MIDI, max(1, int(math.Round(n.Velocity*127)))}, event{n.End, n.MIDI, 0})
	}
	sort.SliceStable(events, func(i, j int) bool {
		a, b := events[i], events[j]
		if a.at == b.at {
			return a.velocity < b.velocity
		}
		return a.at < b.at
	})
	var left, right [1024]float32
	for pos := 0; pos < len(out)/2; {
		if err := ctx.Err(); err != nil {
			return err
		}
		for len(events) > 0 && events[0].at <= pos {
			e := events[0]
			events = events[1:]
			if e.velocity == 0 {
				s.NoteOff(channel, int32(e.key))
			} else {
				s.NoteOn(channel, int32(e.key), int32(e.velocity))
			}
		}
		end := min(pos+len(left), len(out)/2)
		if len(events) > 0 {
			end = min(end, events[0].at)
		}
		s.Render(left[:end-pos], right[:end-pos])
		for i := range end - pos {
			out[2*(pos+i)] += left[i] * float32(l)
			out[2*(pos+i)+1] += right[i] * float32(r)
		}
		pos = end
	}
	return nil
}

// MIDI renders a standard MIDI file and an optional release tail.
func (b *Bank) MIDI(ctx context.Context, src io.Reader, tail time.Duration) (sound audio.Sound, err error) {
	defer decoderError(&err)
	if err := ctx.Err(); err != nil {
		return audio.Sound{}, err
	}
	mf, err := meltysynth.NewMidiFile(io.LimitReader(src, 32<<20))
	if err != nil {
		return audio.Sound{}, err
	}
	d := mf.GetLength()
	if tail < 0 || tail > time.Minute || d <= 0 || d > 10*time.Minute-tail {
		return audio.Sound{}, errors.New("sf2: invalid MIDI duration")
	}
	s, err := synth(b.font)
	if err != nil {
		return audio.Sound{}, err
	}
	seq := meltysynth.NewMidiFileSequencer(s)
	seq.Play(mf, false)
	n := int((d + tail) * audio.SampleRate / time.Second)
	pcm := make([]float32, n*2)
	var left, right [1024]float32
	for pos := 0; pos < n; pos += len(left) {
		if err := ctx.Err(); err != nil {
			return audio.Sound{}, err
		}
		count := min(len(left), n-pos)
		seq.Render(left[:count], right[:count])
		for i := range count {
			pcm[2*(pos+i)] = left[i]
			pcm[2*(pos+i)+1] = right[i]
		}
	}
	return audio.Sound{Samples: pcm}, nil
}
