package sf2

import (
	"bytes"
	"os"
	"testing"
	"time"

	"github.com/herlanai/omnigo/omniui/plugins/motion/audio"
)

func TestGeneralMIDI(t *testing.T) {
	path := os.Getenv("MOTION_SF2")
	if path == "" {
		t.Skip("set MOTION_SF2 to a GM SoundFont")
	}
	bank, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("presets", len(bank.Presets()))
	for i := range 128 {
		if _, err := bank.Patch(0, i); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = bank.Patch(-1, 0); err == nil {
		t.Fatal("missing preset")
	}
	patch, err := bank.Patch(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	c := audio.Composition{Duration: time.Second, Tracks: []audio.Track{{Patch: patch, Gain: 1, Notes: []audio.Note{{MIDI: 60, Velocity: .8, Beats: 1}}}}}
	song, err := audio.Render(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	audible := func(s audio.Sound) {
		t.Helper()
		for _, x := range s.Samples {
			if x > .001 {
				return
			}
		}
		t.Fatal("silent")
	}
	audible(song)
	data := []byte("MThd\x00\x00\x00\x06\x00\x00\x00\x01\x00\x60MTrk\x00\x00\x00\x0c\x00\x90\x3c\x64\x60\x80\x3c\x00\x00\xff\x2f\x00")
	song, err = bank.MIDI(t.Context(), bytes.NewReader(data), 500*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	audible(song)
	if song.Duration() != time.Second {
		t.Fatal(song.Duration())
	}
}

func TestEditableScore(t *testing.T) {
	path := os.Getenv("MOTION_SF2")
	if path == "" {
		t.Skip("requires GM SoundFont")
	}
	bank, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	c, err := audio.Arrange(audio.Arrangement{Style: audio.Funk, Bars: 4, Tempo: 120, Humanize: .4})
	if err != nil {
		t.Fatal(err)
	}
	name := t.TempDir() + "/test.mid"
	if err = audio.MIDI(t.Context(), c, []int{66, 27, 36, 0}, name); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	song, err := bank.MIDI(t.Context(), file, 0)
	if err != nil || song.Duration() < 7999*time.Millisecond || song.Duration() > 8001*time.Millisecond {
		t.Fatal(song.Duration(), err)
	}
	for _, x := range song.Samples {
		if x > .01 {
			return
		}
	}
	t.Fatal("silent")
}
