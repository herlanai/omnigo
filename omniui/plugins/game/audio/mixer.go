// Package gameaudio mixes mono 48 kHz PCM into stereo music and effects.
package gameaudio

import (
	"errors"
	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
	"math"
	"sync"
)

const SampleRate = 48000

var ErrUnavailable = errors.New("gameaudio: native output unavailable")

type Sound struct {
	Samples       []float32 // immutable normalized mono PCM
	Gain          float64
	Loop, Spatial bool
	Position      s.Vec3
}
type Voice uint64
type playing struct {
	Sound
	id     Voice
	offset int
}
type Mixer struct {
	mu              sync.Mutex
	next            Voice
	voices          []playing
	listener, right s.Vec3
}

// Listen updates listener position and stereo orientation from a camera.
func (m *Mixer) Listen(c s.Camera) error {
	right, _, _, _, err := c.Basis()
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.listener, m.right = c.Position, right
	return nil
}
func (m *Mixer) Play(sound Sound) (Voice, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.voices) >= 128 || len(sound.Samples) == 0 || !(sound.Gain >= 0 && sound.Gain <= 16) {
		return 0, errors.New("gameaudio: invalid sound or voice limit")
	}
	m.next++
	m.voices = append(m.voices, playing{Sound: sound, id: m.next})
	return m.next, nil
}
func (m *Mixer) Move(id Voice, position s.Vec3) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, v := range m.voices {
		if v.id == id {
			m.voices[i].Position = position
			return
		}
	}
}
func (m *Mixer) Stop(id Voice) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, v := range m.voices {
		if v.id == id {
			copy(m.voices[i:], m.voices[i+1:])
			m.voices[len(m.voices)-1] = playing{}
			m.voices = m.voices[:len(m.voices)-1]
			return
		}
	}
}

// Mix fills interleaved L/R samples and advances playback. Spatial voices
// use inverse-distance attenuation and equal-power stereo panning.
func (m *Mixer) Mix(out []float32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(out)
	live := m.voices[:0]
	for _, v := range m.voices {
		l, r := v.Gain, v.Gain
		if v.Spatial {
			delta := v.Position.Sub(m.listener)
			dist := math.Sqrt(delta.Dot(delta))
			right := m.right
			if right == (s.Vec3{}) {
				right.X = 1
			}
			pan := max(-1, min(1, delta.Dot(right)/max(1e-8, dist)))
			gain := v.Gain / max(1, dist)
			l, r = gain*math.Sqrt(.5*(1-pan)), gain*math.Sqrt(.5*(1+pan))
		}
		for i := 0; i+1 < len(out); i += 2 {
			sample := v.Samples[v.offset]
			out[i] += sample * float32(l)
			out[i+1] += sample * float32(r)
			v.offset++
			if v.offset == len(v.Samples) {
				if !v.Loop {
					break
				}
				v.offset = 0
			}
		}
		if v.offset < len(v.Samples) {
			live = append(live, v)
		}
	}
	clear(m.voices[len(live):])
	m.voices = live
	for i, x := range out {
		if x != x {
			out[i] = 0
		} else {
			out[i] = min(1, max(-1, x))
		}
	}
}

type Output interface {
	Close() error
	Err() error
}
