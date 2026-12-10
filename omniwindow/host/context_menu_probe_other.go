//go:build !darwin || (!arm64 && !amd64)

package host

func CheckNativeContextMenus() error { return ErrUnsupported }
