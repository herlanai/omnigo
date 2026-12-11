//go:build !darwin || (!arm64 && !amd64)

package gamegpu

func open([]vertex, []byte) (backend, error) { return nil, ErrUnavailable }
