package gameaudio

import (
	"context"
	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
	"os"
	"runtime"
	"testing"
	"time"
)

func TestMix(t *testing.T) {
	var m Mixer
	if err := m.Listen(s.DefaultCamera()); err != nil {
		t.Fatal(err)
	}
	music, err := m.Play(Sound{Samples: []float32{.25}, Gain: 1, Loop: true})
	if err != nil {
		t.Fatal(err)
	}
	id, err := m.Play(Sound{Samples: []float32{1, 1}, Gain: 1, Spatial: true, Position: s.Vec3{X: 2, Z: 3}})
	if err != nil {
		t.Fatal(err)
	}
	var out [2]float32
	m.Mix(out[:])
	if out != [2]float32{.25, .75} {
		t.Fatal(out)
	}
	m.Move(id, s.Vec3{X: -2, Z: 3})
	m.Mix(out[:])
	if out != [2]float32{.75, .25} {
		t.Fatal(out)
	}
	m.Stop(music)
	m.Mix(out[:])
	if out != [2]float32{} {
		t.Fatal(out)
	}
}
func TestSilentQueue(t *testing.T) {
	if os.Getenv("OMNIGO_NATIVE_TEST") != "1" || runtime.GOOS != "darwin" {
		t.Skip("native device")
	}
	var m Mixer
	if _, err := m.Play(Sound{Samples: make([]float32, 4096)}); err != nil {
		t.Fatal(err)
	}
	o, err := Open(&m)
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	for {
		m.mu.Lock()
		done := len(m.voices) == 0
		m.mu.Unlock()
		if done {
			break
		}
		if ctx.Err() != nil || o.Err() != nil {
			t.Fatal(ctx.Err(), o.Err())
		}
		runtime.Gosched()
	}
	if err := o.Close(); err != nil {
		t.Fatal(err)
	}
}
