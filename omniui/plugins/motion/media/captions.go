package media

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Cue struct {
	Start, End time.Duration
	Text       string
}
type Captions []Cue

var timestamp = regexp.MustCompile(`^(?:(\d{2,4}):)?([0-5]\d):([0-5]\d)[.,](\d{3})$`)

func stamp(s string) (time.Duration, bool) {
	m := timestamp.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	var n [4]time.Duration
	for i, part := range m[1:] {
		v, _ := strconv.Atoi(part)
		n[i] = time.Duration(v)
	}
	return n[0]*time.Hour + n[1]*time.Minute + n[2]*time.Second + n[3]*time.Millisecond, true
}

// ParseCaptions reads plain UTF-8 SRT and WebVTT cues. Preserves multiline text
// and inline markup verbatim. Styling, regions and cue settings are ignored.
func ParseCaptions(text string) (Captions, error) {
	lines := strings.Split(strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n"), "\n")
	var cues Captions
	for i := 0; i < len(lines); {
		if strings.TrimSpace(lines[i]) == "" {
			i++
			continue
		}
		first := i
		for i < len(lines) && strings.TrimSpace(lines[i]) != "" {
			i++
		}
		head := strings.Fields(lines[first])[0]
		if head == "WEBVTT" || head == "NOTE" || head == "STYLE" || head == "REGION" {
			continue
		}
		j := first
		if !strings.Contains(lines[j], "-->") {
			j++
		}
		if j+1 >= i {
			return nil, fmt.Errorf("motion: incomplete cue at line %d", first+1)
		}
		fields := strings.Fields(lines[j])
		if len(fields) < 3 || fields[1] != "-->" {
			return nil, fmt.Errorf("motion: invalid cue at line %d", j+1)
		}
		a, ok := stamp(fields[0])
		b, valid := stamp(fields[2])
		if !ok || !valid || b <= a {
			return nil, fmt.Errorf("motion: invalid time at line %d", j+1)
		}
		cues = append(cues, Cue{a, b, strings.Join(lines[j+1:i], "\n")})
	}
	return cues, nil
}

// At returns all active lines. End points are exclusive.
func (c Captions) At(t time.Duration) string {
	var text []string
	for _, cue := range c {
		if cue.Start <= t && t < cue.End {
			text = append(text, cue.Text)
		}
	}
	return strings.Join(text, "\n")
}
