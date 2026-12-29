//go:build omnigo_goonly

package baseui

import (
	"bytes"
	"os"
	"testing"
)

func TestCompactInterMatchesOriginals(t *testing.T) {
	for _, face := range []struct {
		weight int
		name   string
		data   []byte
	}{
		{400, "Regular", interRegular}, {500, "Medium", interMedium},
		{600, "SemiBold", interSemiBold}, {700, "Bold", interBold},
		{401, "Italic", interItalic}, {701, "BoldItalic", interBoldItalic},
	} {
		original, err := os.ReadFile("fonts/inter/Inter-" + face.name + ".ttf")
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(interBytes(face.weight, face.data), original) {
			t.Errorf("Inter %s differs from the source, run go generate ./omniui/baseui", face.name)
		}
		if interFonts[face.weight]() == nil {
			t.Errorf("failed to parse %s", face.name)
		}
	}
}
