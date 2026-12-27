// Package gamereview replays gameexport scripts on offscreen Go surfaces.
package gamereview

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

const interval = time.Second / 60

type step struct {
	Click       string       `json:",omitempty"`
	Frames      int          `json:",omitempty"`
	Expect      *expectation `json:",omitempty"`
	Capture     string       `json:",omitempty"`
	LightSHA256 string       `json:",omitempty"`
	DarkSHA256  string       `json:",omitempty"`
}

type expectation struct {
	ID                 string
	Value, Description *string `json:",omitempty"`
}

type capture struct {
	File   string
	Frame  int
	SHA256 string
}

type report struct {
	Width, Height int
	StepNS        time.Duration
	Steps         []step
	Captures      []capture
}

var (
	validName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	validHash = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
)

func parse(script []byte, width, height int) ([]step, error) {
	if len(script) > 1<<20 || width < 1 || height < 1 || width > 8192 || height > 8192 {
		return nil, errors.New("review: invalid dimensions or script exceeds 1 MiB")
	}
	var plan struct{ Steps []step }
	dec := json.NewDecoder(bytes.NewReader(script))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&plan); err != nil {
		return nil, fmt.Errorf("review: %w", err)
	}
	if dec.Decode(new(any)) != io.EOF || len(plan.Steps) == 0 || len(plan.Steps) > 256 {
		return nil, errors.New("review: expected one object with 1–256 steps")
	}
	names := make(map[string]bool)
	frames, clicks := 0, 0
	for i, s := range plan.Steps {
		if s.Frames < 0 || s.Frames > 3600-frames || s.Frames == 0 && s.Click == "" && s.Capture == "" && s.Expect == nil {
			return nil, fmt.Errorf("review: step %d empty or outside 3600 frame budget", i+1)
		}
		if e := s.Expect; e != nil && (e.ID == "" || e.Value == nil && e.Description == nil) {
			return nil, fmt.Errorf("review: step %d requires an ID and expected Value or Description", i+1)
		}
		frames += s.Frames
		if s.Click != "" {
			clicks++
		}
		for _, hash := range []string{s.LightSHA256, s.DarkSHA256} {
			if hash != "" && (s.Capture == "" || !validHash.MatchString(hash)) {
				return nil, fmt.Errorf("review: step %d needs a capture and a valid SHA-256", i+1)
			}
		}
		if s.Capture != "" {
			key := strings.ToLower(s.Capture)
			if !validName.MatchString(s.Capture) || names[key] {
				return nil, fmt.Errorf("review: step %d invalid or duplicate capture %q", i+1, s.Capture)
			}
			names[key] = true
		}
	}
	pixels := int64(width) * int64(height)
	if len(names) == 0 || len(names) > 32 {
		return nil, errors.New("review: require 1–32 captures")
	}
	if pixels*int64(1+frames+clicks) > 2_500_000_000 || pixels*int64(len(names)) > 160_000_000 {
		return nil, errors.New("review: exceeding 2500 MP rendered or 160 MP captured per theme")
	}
	return plan.Steps, nil
}

// Run creates an independent player for each theme. The caller owns the empty
// staging directory and publishes it only if Run succeeds.
func Run(newPlayer func() (func() *ui.Element, error), width, height int, script []byte, outDir string) error {
	steps, err := parse(script, width, height)
	if err != nil {
		return err
	}
	if newPlayer == nil {
		return errors.New("review: player factory required")
	}
	r := report{Width: width, Height: height, StepNS: interval, Steps: steps}
	for _, theme := range []string{"light", "dark"} {
		view, err := newPlayer()
		if err != nil {
			return fmt.Errorf("review: %s: %w", theme, err)
		}
		if view == nil {
			return errors.New("review: player returned no view")
		}
		if err := r.replay(view, theme, outDir); err != nil {
			return fmt.Errorf("review: %s: %w", theme, err)
		}
	}
	f, err := os.OpenFile(filepath.Join(outDir, "review.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return errors.Join(enc.Encode(r), f.Close())
}

func (r *report) replay(view func() *ui.Element, theme, dir string) error {
	s, err := ui.NewSurface(r.Width, r.Height, ui.NewTheme(theme == "dark"))
	if err != nil {
		return err
	}
	defer s.Close()
	img := image.NewRGBA(image.Rect(0, 0, r.Width, r.Height))
	draw := func() error {
		if err := s.Mount(view()); err != nil {
			return err
		}
		return s.RenderScaledInto(img, 1, nil)
	}
	if err := draw(); err != nil {
		return err
	}
	frame := 0
	for i, action := range r.Steps {
		if id := action.Click; id != "" {
			if err := click(s, view, id); err != nil {
				return fmt.Errorf("step %d: click %q: %w", i+1, id, err)
			}
			// Paint the click at the current time to initialize any new game loop.
			if err := draw(); err != nil {
				return err
			}
		}
		for range action.Frames {
			frame++
			if err := s.Advance(time.Duration(frame) * interval); err != nil {
				return fmt.Errorf("frame %d: %w", frame, err)
			}
			// Game canvases can advance simulation in their draw callbacks.
			if err := draw(); err != nil {
				return fmt.Errorf("frame %d: %w", frame, err)
			}
		}
		if e := action.Expect; e != nil {
			// A canvas may update the game during paint. Refresh the tree at
			// the same clock instant before inspecting its accessibility state.
			if err := s.Mount(view()); err != nil {
				return err
			}
			node, ok := s.AccessibilityByID(e.ID)
			if !ok {
				return fmt.Errorf("step %d: missing accessible element %q", i+1, e.ID)
			}
			if e.Value != nil && node.Value != *e.Value {
				return fmt.Errorf("step %d: %q value %q, expected %q", i+1, e.ID, node.Value, *e.Value)
			}
			if e.Description != nil && node.Description != *e.Description {
				return fmt.Errorf("step %d: %q description %q, expected %q", i+1, e.ID, node.Description, *e.Description)
			}
		}
		if action.Capture == "" {
			continue
		}
		file := action.Capture + "-" + theme + ".png"
		hash, err := writePNG(filepath.Join(dir, file), img)
		if err != nil {
			return err
		}
		expected := action.LightSHA256
		if theme == "dark" {
			expected = action.DarkSHA256
		}
		if expected != "" && !strings.EqualFold(hash, expected) {
			return fmt.Errorf("%s: SHA-256 %s, expected %s", file, hash, expected)
		}
		r.Captures = append(r.Captures, capture{File: file, Frame: frame, SHA256: hash})
	}
	return nil
}

func click(s *ui.Surface, view func() *ui.Element, id string) error {
	b, ok := s.Bounds(id)
	x, y := b.X+b.W/2, b.Y+b.H/2
	a, _ := s.AccessibilityByID(id)
	if !ok || a.Disabled || a.ReadOnly || s.HitTest(x, y) != id {
		return errors.New("target unavailable at center")
	}
	if err := s.Pointer(ui.PointerEvent{Kind: "down", X: x, Y: y, Clicks: 1}); err != nil {
		return err
	}
	if err := s.Mount(view()); err != nil {
		return err
	}
	return s.Pointer(ui.PointerEvent{Kind: "up", X: x, Y: y, Clicks: 1})
}

func writePNG(path string, img *image.RGBA) (string, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	err = png.Encode(io.MultiWriter(f, h), img)
	return fmt.Sprintf("%x", h.Sum(nil)), errors.Join(err, f.Close())
}
