//go:build !omnigo_cpu && !ios && !android && (darwin || linux || windows) && (amd64 || arm64)

package host

import "github.com/herlanai/omnigo/omniui/baseui/gpu"

func openWindowGPU() (windowGPU, error) { return gpu.Open() }
