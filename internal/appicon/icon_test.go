package appicon

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"image/png"
	"testing"
)

func TestRender(t *testing.T) {
	src := []byte(`<svg viewBox="0 0 10 10"><circle cx="5" cy="5" r="3" fill="#ff0000"/></svg>`)
	data, preview, err := Render(src)
	if err != nil {
		t.Fatal(err)
	}
	size := func(b []byte) int { return int(binary.BigEndian.Uint32(b[4:8])) }
	if len(data) < 8 || string(data[:4]) != "icns" || size(data) != len(data) {
		t.Fatal("invalid ICNS header")
	}
	want := map[string]int{"icp4": 16, "icp5": 32, "icp6": 64, "ic07": 128, "ic08": 256, "ic09": 512,
		"ic10": 1024, "ic11": 32, "ic12": 64, "ic13": 256, "ic14": 512}
	for b := data[8:]; len(b) > 0; b = b[size(b):] {
		if len(b) < 8 || size(b) <= 8 || size(b) > len(b) {
			t.Fatal("invalid ICNS entry size")
		}
		tag, payload := string(b[:4]), b[8:size(b)]
		img, err := png.Decode(bytes.NewReader(payload))
		if err != nil {
			t.Fatal(tag, err)
		}
		n := want[tag]
		if n == 0 || img.Bounds().Dx() != n || img.Bounds().Dy() != n {
			t.Fatalf("unexpected %q entry %v", tag, img.Bounds())
		}
		if color.NRGBAModel.Convert(img.At(n/2, n/2)) != (color.NRGBA{R: 255, A: 255}) {
			t.Fatalf("empty or incorrect center in %s", tag)
		}
		if n == 1024 && !bytes.Equal(preview, payload) {
			t.Fatal("runtime PNG differs from 1024px ICNS entry")
		}
		delete(want, tag)
	}
	if len(want) != 0 {
		t.Fatal("missing entries", want)
	}
	for _, src := range []string{"", "<svg><path", `<svg viewBox="0 0 20 20"></svg>`, `<svg viewBox="0 0 0 0"><rect width="8" height="8"/></svg>`} {
		if _, _, err := Render([]byte(src)); err == nil {
			t.Fatal("accepted invalid SVG", src)
		}
	}
}
