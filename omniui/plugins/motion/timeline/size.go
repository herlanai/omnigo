package timeline

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// VideoSize describes physical output pixels, independent of the preview.
type VideoSize struct{ Width, Height int }

func (s VideoSize) String() string { return fmt.Sprintf("%dx%d", s.Width, s.Height) }

func (s VideoSize) valid() bool {
	return s.Width > 0 && s.Height > 0 && s.Width <= 8192 && s.Height <= 8192 && s.Width*s.Height <= 16<<20
}

// Validate checks both the render budget and the even dimensions of YUV 4:2:0.
func (s VideoSize) Validate() error {
	if !s.valid() {
		return errors.New("motion: dimensions must be positive, at most 8192 per side and 16777216 pixels")
	}
	if s.Width%2 != 0 || s.Height%2 != 0 {
		return errors.New("motion: video requires even dimensions")
	}
	return nil
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// Ratio returns the reduced width:height ratio.
func (s VideoSize) Ratio() string {
	if s.Width <= 0 || s.Height <= 0 {
		return ""
	}
	d := gcd(s.Width, s.Height)
	return fmt.Sprintf("%d:%d", s.Width/d, s.Height/d)
}

// AtShortEdge scales an aspect ratio to the nearest pair of even dimensions
// preserving the ratio exactly. Ties round up.
func (s VideoSize) AtShortEdge(edge int) (VideoSize, error) {
	if s.Width <= 0 || s.Height <= 0 || s.Width > 8192 || s.Height > 8192 || edge < 2 || edge > 8192 {
		return VideoSize{}, errors.New("motion: invalid aspect ratio or short edge")
	}
	d := gcd(s.Width, s.Height)
	x, y := s.Width/d, s.Height/d
	unit := min(x, y)
	n := 2 * max(1, (edge+unit)/(2*unit))
	result := VideoSize{x * n, y * n}
	if err := result.Validate(); err != nil {
		return VideoSize{}, err
	}
	return result, nil
}

// ParseVideoSize accepts exact dimensions (1080x1920) or a ratio (9:16).
// Ratio input defaults to a 1080-pixel short edge.
func ParseVideoSize(value string) (VideoSize, error) {
	value = strings.NewReplacer("×", "x", "X", "x", "：", ":").Replace(strings.TrimSpace(value))
	a, b, ratio := strings.Cut(value, ":")
	if !ratio {
		a, b, _ = strings.Cut(value, "x")
	}
	w, e1 := strconv.Atoi(strings.TrimSpace(a))
	h, e2 := strconv.Atoi(strings.TrimSpace(b))
	if e1 != nil || e2 != nil {
		return VideoSize{}, errors.New("motion: expected WIDTHxHEIGHT or W:H")
	}
	s := VideoSize{w, h}
	if ratio {
		return s.AtShortEdge(1080)
	}
	if err := s.Validate(); err != nil {
		return VideoSize{}, err
	}
	return s, nil
}

// Label uses the familiar 21:9 notation for the 7:3 ultrawide preset.
func (s VideoSize) Label() string {
	if s.Ratio() == "7:3" {
		return "21:9"
	}
	return s.Ratio()
}

// VideoPresets returns common publishing canvases. Applications own the
// platform labels, which may change independently of the pixel dimensions.
func VideoPresets() []VideoSize {
	return []VideoSize{{1920, 1080}, {1080, 1920}, {1080, 1440}, {1440, 1080}, {1080, 1080}, {1080, 1350}, {1350, 1080}, {1080, 1620}, {1620, 1080}, {2520, 1080}, {1080, 2160}, {2160, 1080}}
}
