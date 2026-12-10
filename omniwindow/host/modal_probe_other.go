//go:build !darwin || (!arm64 && !amd64)

package host

func CheckModalDialogs() error { return ErrUnsupported }
