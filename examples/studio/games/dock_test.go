package games

import (
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestDockDeliveryAndEndings(t *testing.T) {
	s := newDock()
	s.step(849 * time.Millisecond)
	if s.active.y != 0 {
		t.Fatal("early descent")
	}
	s.step(time.Millisecond)
	if s.active.y != 1 {
		t.Fatal("gravity")
	}
	s.active = s.landing()
	s.lock()
	if s.rows != 1 || s.beacons != 1 || s.closed {
		t.Fatal("opening delivery")
	}
	for _, line := range s.deck {
		for _, cell := range line {
			if cell.tint != 0 {
				t.Fatal("row failed to clear")
			}
		}
	}
	s = newDock()
	s.beacons = beaconGoal - 1
	s.active = s.landing()
	s.lock()
	if !s.closed || s.beacons != beaconGoal {
		t.Fatal("beacon goal")
	}
	s = newDock()
	s.active = s.landing()
	s.deck[1][dockWidth/2] = cargoCell{tint: 1}
	s.deck[0][dockWidth/2] = cargoCell{tint: 1}
	s.lock()
	if !s.closed {
		t.Fatal("blocked arrival")
	}
}

func TestDockWallRotationAndMultirow(t *testing.T) {
	s := newDock()
	s.rotate()
	for s.move(-1, 0) {
	}
	s.rotate()
	if !s.fits(s.active) {
		t.Fatal("invalid wall rotation")
	}
	s = newDock()
	for y := dockHeight - 2; y < dockHeight; y++ {
		for x := range dockWidth {
			s.deck[y][x] = cargoCell{tint: 1, beacon: x == 0}
		}
		s.deck[y][4] = cargoCell{}
	}
	s.active = newShipment(2, false)
	s.rotate()
	s.active = s.landing()
	s.lock()
	if s.rows != 2 || s.beacons != 2 {
		t.Fatal(s.rows, s.beacons)
	}
}

func TestDockKeyboardPause(t *testing.T) {
	view := tidalDock()
	s, err := ui.NewSurface(640, 600, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Mount(view()); err != nil {
		t.Fatal(err)
	}
	if !s.Focus("stage") || !s.NeedsAnimation() {
		t.Fatal("field inactive")
	}
	for _, key := range []string{"Left", "Up", "Down", "Space", "Enter"} {
		if err = s.Key(ui.KeyEvent{Key: key}); err != nil {
			t.Fatal(err)
		}
	}
	if s.NeedsAnimation() {
		t.Fatal("paused clock still scheduled")
	}
	if err = s.Key(ui.KeyEvent{Key: "Enter"}); err != nil || !s.NeedsAnimation() {
		t.Fatal("resume", err)
	}
}
