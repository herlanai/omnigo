// Package appicon rasterizes an SVG into PNG-backed macOS icon entries.
package appicon

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/png"
	"math"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

// Render returns the complete ICNS and its 1024px runtime PNG. Each size
// is rasterized once, even when both standard and Retina tags use it.
func Render(data []byte) (icns, preview []byte, err error) {
	svg, err := oksvg.ReadIconStream(bytes.NewReader(data), oksvg.StrictErrorMode)
	if err != nil {
		return nil, nil, err
	}
	if !(svg.ViewBox.W > 0 && svg.ViewBox.H > 0) || math.IsInf(svg.ViewBox.W+svg.ViewBox.H, 0) || len(svg.SVGPaths) == 0 {
		return nil, nil, errors.New("appicon: SVG requires positive dimensions and drawable paths")
	}
	images := make(map[int][]byte)
	icns = []byte("icns\x00\x00\x00\x00")
	for _, entry := range []struct {
		tag  string
		size int
	}{{"icp4", 16}, {"icp5", 32}, {"icp6", 64}, {"ic07", 128}, {"ic08", 256}, {"ic09", 512}, {"ic10", 1024}, {"ic11", 32}, {"ic12", 64}, {"ic13", 256}, {"ic14", 512}} {
		size := entry.size
		if images[size] == nil {
			img := image.NewRGBA(image.Rect(0, 0, size, size))
			svg.SetTarget(0, 0, float64(size), float64(size))
			svg.Draw(rasterx.NewDasher(size, size, rasterx.NewScannerGV(size, size, img, img.Bounds())), 1)
			var encoded bytes.Buffer
			if err := png.Encode(&encoded, img); err != nil {
				return nil, nil, err
			}
			images[size] = encoded.Bytes()
		}
		icns = append(icns, entry.tag...)
		icns = binary.BigEndian.AppendUint32(icns, uint32(len(images[size])+8))
		icns = append(icns, images[size]...)
	}
	binary.BigEndian.PutUint32(icns[4:], uint32(len(icns)))
	return icns, images[1024], nil
}
