//go:build (windows || (linux && !android)) && (amd64 || arm64)

package host

// OnUIThread reports ownership of the running Go content event loop.
func OnUIThread() bool {
	id := softwareThread.Load()
	return id != 0 && id == softwareThreadID()
}

// ActiveNativeWindow returns the borrowed handle for the focused Go window.
func ActiveNativeWindow() uintptr {
	if !OnUIThread() {
		return 0
	}
	return uintptr(softwareActive.Load())
}
