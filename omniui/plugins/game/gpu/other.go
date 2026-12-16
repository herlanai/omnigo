//go:build !darwin || (!arm64 && !amd64)

package gamegpu

import "image"

func open([]vertex, []byte, image.Rectangle, string) (backend, error) { return nil, ErrUnavailable }
