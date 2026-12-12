//go:build windows && (amd64 || arm64)

package gpu

import "golang.org/x/sys/windows"

func loadCL() (func(string) (uintptr, error), func(), error) {
	lib, err := windows.LoadLibraryEx("OpenCL.dll", 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if err != nil {
		return nil, nil, err
	}
	return func(name string) (uintptr, error) { return windows.GetProcAddress(lib, name) }, func() { _ = windows.FreeLibrary(lib) }, nil
}
