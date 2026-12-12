//go:build ((linux && !android) || (darwin && !ios)) && (amd64 || arm64)

package gpu

import (
	"github.com/ebitengine/purego"
	"runtime"
)

func loadCL() (func(string) (uintptr, error), func(), error) {
	path := "libOpenCL.so.1"
	if runtime.GOOS == "darwin" {
		path = "/System/Library/Frameworks/OpenCL.framework/OpenCL"
	}
	lib, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, nil, err
	}
	return func(name string) (uintptr, error) { return purego.Dlsym(lib, name) }, func() { _ = purego.Dlclose(lib) }, nil
}
