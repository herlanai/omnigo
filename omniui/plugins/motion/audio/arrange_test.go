package audio

import (
	"reflect"
	"testing"
	"time"
)

func TestArrange(t *testing.T) {
	for _, style := range []Style{Arpeggio, Dance, Ballad} {
		a := Arrangement{Bars: 4, Minor: true, Style: style, Seed: 6}
		score, err := Arrange(a)
		if err != nil {
			t.Fatal(err)
		}
		repeat, _ := Arrange(a)
		if !reflect.DeepEqual(score, repeat) {
			t.Fatal("nondeterministic")
		}
		a.Seed++
		changed, _ := Arrange(a)
		if reflect.DeepEqual(score, changed) {
			t.Fatal("seed")
		}
		song, err := Render(t.Context(), score)
		if err != nil || song.Duration() != 8*time.Second {
			t.Fatal(err, song.Duration())
		}
	}
	if _, err := Arrange(Arrangement{Bars: 1, Progression: []int{0}}); err == nil {
		t.Fatal("invalid progression")
	}
}
