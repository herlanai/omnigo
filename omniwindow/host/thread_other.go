//go:build (!darwin && !windows && (!linux || android)) || (!arm64 && !amd64)

package host

func OnUIThread() bool            { return false }
func ActiveNativeWindow() uintptr { return 0 }
