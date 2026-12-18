package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"testing"
	"time"
)

func TestScore(t *testing.T) {
	c := Composition{Tempo: 120, Bars: 2, Tracks: []Track{{Gain: 1, Pan: -1, Instrument: Bell}}, Compose: func(bar int, add func(int, Note)) { add(0, Note{MIDI: 60 + bar, Beats: 1, Velocity: 1}) }}
	a, err := Render(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Render(t.Context(), c)
	if err != nil || !slices.Equal(a.Samples, b.Samples) || a.Duration() != 4*time.Second {
		t.Fatal(err, a.Duration())
	}
	if a.Samples[100] == 0 || a.Samples[101] != 0 || a.Samples[SampleRate*4+100] == 0 || a.Samples[SampleRate*2] != 0 {
		t.Fatal("bar timing or panning")
	}
	var buf bytes.Buffer
	if err = a.WriteWAV(t.Context(), &buf); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != 44+4*a.Len() || binary.LittleEndian.Uint32(buf.Bytes()[24:]) != SampleRate || string(buf.Bytes()[36:40]) != "data" {
		t.Fatal("wav")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = Render(ctx, c); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
func TestRecording(t *testing.T) {
	c := Composition{Duration: time.Second, Clips: []Clip{{Sound: Sound{[]float32{.2, .4}}, Start: time.Second / 2, Duration: time.Second / 4, Loop: true, Gain: 1}}}
	s, err := Render(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	if s.Samples[47999] != 0 || s.Samples[48000] != .2 || s.Samples[71999] != .4 || s.Samples[72000] != 0 {
		t.Fatal("clip alignment")
	}
	c.Clips[0].Gain = math.NaN()
	if _, err = Render(t.Context(), c); err == nil {
		t.Fatal("bad gain")
	}
}

func TestSamplerOctave(t *testing.T) {
	sample := Sound{Samples: make([]float32, 2000)}
	sample.Samples[120], sample.Samples[121] = .25, .5
	c := Composition{Bars: 1, Tracks: []Track{{Gain: 1, Sample: sample, RootMIDI: 60, Notes: []Note{{MIDI: 72, Beats: 1, Velocity: 1}}}}}
	out, err := Render(t.Context(), c)
	if err != nil || out.Samples[60] != .25 || out.Samples[61] != .5 || out.Samples[120] != 0 {
		t.Fatal("transposition", err)
	}
}
