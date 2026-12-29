//go:build omnigo_goonly

package baseui

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/binary"
	"io"
)

//go:embed fonts/inter/packed/Inter-Medium.ttf.gz
var interMedium []byte

//go:embed fonts/inter/packed/Inter-SemiBold.ttf.gz
var interSemiBold []byte

//go:embed fonts/inter/packed/Inter-Italic.ttf.gz
var interItalic []byte

//go:embed fonts/inter/packed/Inter-BoldItalic.ttf.gz
var interBoldItalic []byte

// Each face is expanded at most once by interFonts. Regular and bold can be
// parsed in place, keeping the common startup path free of decompression.
func interBytes(weight int, data []byte) []byte {
	if weight == 400 || weight == 700 {
		return data
	}
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		panic(err)
	}
	defer r.Close()
	// Use the gzip trailer to allocate once. Read to EOF to verify the CRC.
	size := binary.LittleEndian.Uint32(data[len(data)-4:])
	if size > 1<<20 {
		panic("baseui: invalid embedded Inter size")
	}
	var buf bytes.Buffer
	buf.Grow(int(size) + bytes.MinRead)
	if n, err := buf.ReadFrom(io.LimitReader(r, int64(size)+1)); err != nil || n != int64(size) {
		panic("baseui: corrupt embedded Inter font")
	}
	return buf.Bytes()
}
