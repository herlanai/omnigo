package baseui

import (
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"os"
	"runtime"
	"strings"
	"sync"
)

var systemControlFont struct {
	sync.Once
	face *opentype.Font
}

// controlFontFace resolves an explicitly selected UI family without changing
// the framework's bundled default. system-ui opts into platform typography.
func controlFontFace(family string, weight int, size float64) font.Face {
	if native := platformSystemFace(family, weight, size); native != nil {
		return native
	}
	var selected *opentype.Font
	if strings.EqualFold(family, "system-ui") {
		systemControlFont.Do(func() {
			var paths []string
			switch runtime.GOOS {
			case "darwin":
				paths = []string{"/System/Library/Fonts/SFNS.ttf"}
			case "windows":
				paths = []string{os.Getenv("WINDIR") + "/Fonts/segoeui.ttf"}
			default:
				paths = []string{"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"}
			}
			for _, path := range paths {
				if data, err := os.ReadFile(path); err == nil {
					if f, err := opentype.Parse(data); err == nil {
						systemControlFont.face = f
						break
					}
				}
			}
		})
		selected = systemControlFont.face
	} else {
		if weight >= 600 {
			selected = codeFamily(family + " Bold")
		}
		if selected == nil {
			selected = codeFamily(family)
		}
	}
	if selected != nil {
		if face, err := opentype.NewFace(selected, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone}); err == nil {
			return withSystemFallback(face, size)
		}
	}
	return weightedFace(weight, false, size)
}
