package timeline

import "testing"

func TestVideoSizes(t *testing.T) {
	for text, want := range map[string]VideoSize{
		"16:9": {1920, 1080}, "9：16": {1080, 1920}, "3:4": {1080, 1440}, "4:3": {1440, 1080},
		"1:1": {1080, 1080}, "4:5": {1080, 1350}, "21:9": {2520, 1080},
		" 1200 × 628 ": {1200, 628}, "720X1280": {720, 1280}, "3840x2160": {3840, 2160},
	} {
		got, err := ParseVideoSize(text)
		if err != nil || got != want {
			t.Errorf("%q: got %v, %v", text, got, err)
		}
	}
	for _, s := range VideoPresets() {
		got, err := ParseVideoSize(s.Label())
		if err != nil || got != s {
			t.Errorf("%v: got %v, %v", s, got, err)
		}
		for _, edge := range []int{360, 720, 1080, 1440, 2160} {
			scaled, err := s.AtShortEdge(edge)
			if err != nil || scaled.Ratio() != s.Ratio() || min(scaled.Width, scaled.Height) != edge {
				t.Error(s, edge, scaled, err)
			}
		}
	}
	for _, text := range []string{"0x0", "0:1", "9:0", "-1:2", "wide", "4:3:2", "1x2", "721x1280", "8192x8192", "8194x2", "999999999999999999999:2"} {
		if _, err := ParseVideoSize(text); err == nil {
			t.Errorf("accepted %q", text)
		}
	}
}
