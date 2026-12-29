//go:build !omnigo_goonly

package baseui

import _ "embed"

//go:embed fonts/inter/Inter-Medium.ttf
var interMedium []byte

//go:embed fonts/inter/Inter-SemiBold.ttf
var interSemiBold []byte

//go:embed fonts/inter/Inter-Italic.ttf
var interItalic []byte

//go:embed fonts/inter/Inter-BoldItalic.ttf
var interBoldItalic []byte

func interBytes(_ int, data []byte) []byte { return data }
