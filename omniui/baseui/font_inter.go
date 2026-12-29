package baseui

import (
	_ "embed"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
)

//go:generate go run ./fonts/inter/pack.go

// Parse the immutable embedded bytes directly. FS.ReadFile would retain
// a second, heap-allocated copy of every weight used by the application.
//
//go:embed fonts/inter/Inter-Regular.ttf
var interRegular []byte

//go:embed fonts/inter/Inter-Bold.ttf
var interBold []byte

var interFonts = func() map[int]func() *opentype.Font {
	result := map[int]func() *opentype.Font{}
	for weight, data := range map[int][]byte{400: interRegular, 500: interMedium, 600: interSemiBold, 700: interBold, 401: interItalic, 701: interBoldItalic} {
		result[weight] = sync.OnceValue(func() *opentype.Font {
			parsed, err := opentype.Parse(interBytes(weight, data))
			if err != nil {
				panic(err)
			}
			return parsed
		})
	}
	return result
}()

func weightedFace(weight int, mono bool, size float64) font.Face {
	if mono {
		style := 4
		if weight >= 600 {
			style = 5
		}
		return richFace(style, size)
	}
	if weight < 400 {
		weight = 400
	}
	f, err := opentype.NewFace(interfaceFont(weight), &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		panic(err)
	}
	return withSystemFallback(f, size)
}
func textWeight(e *Element) int {
	if e.fontWeight <= 400 {
		return 0
	}
	return e.fontWeight
}
