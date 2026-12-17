//go:build !omnigo_cpu && !android && (linux || windows) && (amd64 || arm64)

package host

import "github.com/herlanai/omnigo/omniui/baseui/gpu"

func openNativeGPU(handle uintptr) (windowGPU, error) { return gpu.OpenWindow(handle) }
