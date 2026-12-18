package player

import (
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/motion/animation"
	"github.com/herlanai/omnigo/omniui/plugins/motion/audio"
	"github.com/herlanai/omnigo/omniui/plugins/motion/timeline"
)

func movie() timeline.Composition {
	return timeline.Composition{Width: 96, Height: 54, FPS: 30, Frames: 30, Draw: func(*ui.Painter, animation.Frame) {}}
}
func TestPlayer(t *testing.T) {
	p, err := New(movie())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	s, err := ui.NewSurface(160, 90, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Mount(Preview("preview", p).Height(90)); err != nil {
		t.Fatal(err)
	}
	advance := func(at time.Duration, want int) {
		t.Helper()
		if err := s.Advance(at); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Render(); err != nil {
			t.Fatal(err)
		}
		if p.Err() != nil || p.Index() != want {
			t.Fatal(p.Index(), want, p.Err())
		}
	}
	p.Play()
	advance(0, 0)
	advance(time.Second/2, 15)
	p.Pause()
	advance(time.Second, 15)
	if err = p.Seek(1); err != nil {
		t.Fatal(err)
	}
	advance(2*time.Second, 1)
	p.Play()
	advance(3*time.Second, 1)
	advance(4*time.Second, 29)
	if p.Playing() {
		t.Fatal("not settled")
	}
	p.Play()
	advance(5*time.Second, 0)
}
func TestDeviceClock(t *testing.T) {
	c := movie()
	c.Sound = audio.Sound{Samples: make([]float32, audio.SampleRate*2)}
	for i := range c.Sound.Len() {
		c.Sound.Samples[2*i] = .25
		c.Sound.Samples[2*i+1] = -.5
	}
	p, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	s, err := ui.NewSurface(96, 54, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Mount(Preview("movie", p)); err != nil {
		t.Fatal(err)
	}
	fill := p.PCM()
	var buf [128]float32
	check := func(on bool) {
		t.Helper()
		fill(buf[:])
		if on && (buf[0] != .25 || buf[1] != -.5) || !on && buf != [128]float32{} {
			t.Fatal(buf[:2])
		}
	}
	check(false)
	p.Play()
	s.Advance(0)
	check(true)
	s.SetActive(false)
	check(false)
	s.SetActive(true)
	s.Advance(time.Second)
	check(true)
	if err = p.Seek(21); err != nil {
		t.Fatal(err)
	}
	check(true)
	p.Pause()
	check(false)
	p.Play()
	s.Advance(2 * time.Second)
	if err = s.Mount(ui.Text("other", "test")); err != nil {
		t.Fatal(err)
	}
	check(false)
	p.Close()
	check(false)
}
