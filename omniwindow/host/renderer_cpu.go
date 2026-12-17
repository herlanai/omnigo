//go:build omnigo_cpu || ios || android || (!darwin && !linux && !windows) || (!amd64 && !arm64)

package host

func openWindowGPU() (windowGPU, error) { return nil, nil }

func openNativeGPU(uintptr) (windowGPU, error) { return nil, nil }
