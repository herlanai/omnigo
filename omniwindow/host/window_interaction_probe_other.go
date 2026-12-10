//go:build !darwin || (!arm64 && !amd64)

package host

func CheckWindowInteractions() error { return ErrUnsupported }
