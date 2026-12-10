//go:build !darwin

package pdf

import (
	"errors"
	"image"
)

// RenderPage reports unsupported platforms without silently opening another app.
func RenderPage(path string, index int) (*image.RGBA, int, error) {
	return nil, 0, errors.New("PDF 原生阅读器目前支持 macOS")
}
