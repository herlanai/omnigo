package demos

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestMotionTransportAndExport(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	d := New("plugin/motion")
	defer d.Close()
	var pending func() func()
	d.RunTask = func(task func() func()) { pending = task }
	s, err := ui.NewSurface(760, 820, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	mount := func() {
		t.Helper()
		if err := s.Mount(d.View()); err != nil {
			t.Fatal(err)
		}
	}
	press := func(id string) {
		t.Helper()
		if !s.Focus(id) {
			t.Fatal("cannot focus", id)
		}
		if err := s.Key(ui.KeyEvent{Key: "Enter"}); err != nil {
			t.Fatal(err)
		}
		mount()
	}
	mount()
	m := d.plugins.motion
	press("motion/play")
	for _, at := range []time.Duration{0, time.Second} {
		if err := s.Advance(at); err != nil {
			t.Fatal(err)
		}
		mount()
	}
	press("motion/play")
	if m.player.Playing() || m.player.Index() != 30 {
		t.Fatal("pause", m.player.Index())
	}
	press("motion/play")
	if err := s.Advance(time.Second); err != nil {
		t.Fatal(err)
	}
	mount()
	if err := s.Advance(9 * time.Second); err != nil {
		t.Fatal(err)
	}
	if !s.NeedsAnimation() || m.player.Playing() {
		t.Fatal("missing final transport refresh")
	}
	mount()
	if s.NeedsAnimation() {
		t.Fatal("preview did not stop")
	}
	press("motion/PNG")
	if pending == nil {
		t.Fatal("missing worker")
	}
	pending()()
	file, err := os.Open(d.Message)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	img, err := png.DecodeConfig(file)
	if err != nil || img.Width != 640 || img.Height != 360 {
		t.Fatal(img, err)
	}
	mount()
	press("motion/reset")
	if m.player.Index() != 0 {
		t.Fatal("reset")
	}
	press("motion/WAV")
	press("motion/cancel")
	pending()()
	dirs, err := os.ReadDir(filepath.Join(home, "Downloads"))
	if err != nil || len(dirs) != 1 || m.cancel != nil {
		t.Fatal("cancel", len(dirs), err)
	}
}

func TestMotionEditing(t *testing.T) {
	d := New("plugin/motion")
	defer d.Close()
	d.motionWide = true
	d.RunTask = func(task func() func()) { task()() }
	s, err := ui.NewSurface(1080, 820, ui.NewTheme(true))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	mount := func() {
		t.Helper()
		if err := s.Mount(d.View()); err != nil {
			t.Fatal(err)
		}
	}
	press := func(id string) {
		t.Helper()
		if !s.Focus(id) {
			t.Fatal(id)
		}
		if err := s.Key(ui.KeyEvent{Key: "Enter"}); err != nil {
			t.Fatal(err)
		}
		mount()
	}
	mount()
	m := d.plugins.motion
	m.tab = 1
	mount()
	name := filepath.Join(t.TempDir(), "titles.srt")
	if err := os.WriteFile(name, []byte("1\n00:00:00,000 --> 00:00:01,000\nOmni Motion\n"), 0600); err != nil {
		t.Fatal(err)
	}
	m.path.Set(name)
	press("motion/import")
	if len(m.comp.Layers) != 1 || m.track != 1 || m.captions.At(0) != "Omni Motion" {
		t.Fatal(d.Message)
	}
	m.starts[1], m.ends[1] = 20, 40
	press("motion/title/apply")
	if layer := m.comp.Layers[0]; layer.Start != 20 || layer.Frames != 20 {
		t.Fatal(layer.Start, layer.Frames)
	}
	press("motion/remove")
	if len(m.comp.Layers) != 0 {
		t.Fatal("subtitle still present")
	}
	m.tab = 2
	mount()
	before := m.comp.Sound.Samples
	press("motion/arrange")
	if m.seed != 1 || m.comp.Sound.Len() != 8*48000 || &before[0] == &m.comp.Sound.Samples[0] {
		t.Fatal(d.Message)
	}
	img, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("OMNIGO_MOTION_PREVIEW"); path != "" {
		out, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer out.Close()
		if err = png.Encode(out, img); err != nil {
			t.Fatal(err)
		}
	}
}
