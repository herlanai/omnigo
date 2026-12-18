package audio

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"
)

func TestBand(t *testing.T) {
	for _, style := range []Style{Arpeggio, Ballad, Dance, LoFi, Cinematic, Funk, Jazz} {
		a := Arrangement{Style: style, Seed: 9, Bars: 2, Tempo: 155, Humanize: .7, Swing: .8, Sections: []Section{{Bars: 1, Energy: .5, Fill: true}, {Bars: 1, Energy: 1, Shift: 2}}}
		c, err := Arrange(a)
		if err != nil {
			t.Fatal(err)
		}
		dup, _ := Arrange(a)
		if !reflect.DeepEqual(dup, c) {
			t.Fatal("seed drift")
		}
		keys := map[int]bool{}
		for _, n := range c.Tracks[3].Notes {
			keys[n.MIDI] = true
		}
		if len(keys) < 3 {
			t.Fatal("missing kit", style)
		}
		for _, track := range c.Tracks {
			for _, n := range track.Notes {
				if n.Beat < 0 || n.Beats <= 0 || n.Beat+n.Beats > 8.00001 || n.MIDI < 0 || n.MIDI > 127 {
					t.Fatal(n)
				}
			}
		}
		s, err := Render(t.Context(), c)
		if err != nil || s.Len() == 0 {
			t.Fatal(err)
		}
	}
	if _, err := Arrange(Arrangement{Bars: 2, Sections: []Section{{Bars: 1}}}); err == nil {
		t.Fatal("short sections")
	}
}
func TestSpectrumAndMaster(t *testing.T) {
	s := Sound{Samples: make([]float32, 2*SampleRate)}
	for i := range s.Len() {
		v := float32(math.Sin(2 * math.Pi * 937.5 * float64(i) / SampleRate))
		s.Samples[2*i] = v
		s.Samples[2*i+1] = -v
	}
	var bands [32]float64
	s.Spectrum(time.Second/2, bands[:])
	if bands[16] < .99 || bands[2] > .001 {
		t.Fatal(bands)
	}
	s.Spectrum(time.Second, bands[:])
	if bands != [32]float64{} {
		t.Fatal("past end")
	}
	clear(s.Samples)
	s.Samples[0] = 1
	s.Samples[1] = 1
	m, err := Master(t.Context(), s, MasterSettings{Compression: .4, Peak: .8, Echo: .5, Delay: time.Second / 10, FadeOut: time.Millisecond})
	if err != nil || m.Samples[0] != .8 || m.Samples[9600] == 0 || m.Samples[9601] != 0 || m.Samples[19201] == 0 || s.Samples[0] != 1 {
		t.Fatal(err)
	}
	m, err = Master(t.Context(), s, MasterSettings{Reverb: .3})
	if err != nil || m.Samples[1423*2] == 0 {
		t.Fatal("room", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = Master(ctx, s, MasterSettings{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
