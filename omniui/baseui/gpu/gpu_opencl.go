//go:build linux && !android && (amd64 || arm64)

package gpu

func openRenderer() (renderer, error) { return openCL(clGPU) }
