//go:build !omnigo_cpu && !ios && (amd64 || arm64)

package host

func openNativeGPU(uintptr) (windowGPU, error) { return openWindowGPU() }
