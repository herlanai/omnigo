//go:build !darwin

package baseui

import "golang.org/x/image/font"

func platformSystemFace(family string, weight int, size float64) font.Face { return nil }
