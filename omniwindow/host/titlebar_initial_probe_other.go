//go:build !darwin || (!arm64 && !amd64)

package host

func CheckInitialWindowButtons() error { return ErrUnsupported }
