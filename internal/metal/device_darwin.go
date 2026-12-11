//go:build darwin && (amd64 || arm64)

// Package metal loads the optional native Metal runtime.
package metal

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var metalOnce sync.Once
var metalError error
var createDevice func() objc.ID

// Load initializes the Metal and Foundation frameworks once.
func Load() error {
	metalOnce.Do(func() {
		_, metalError = purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if metalError != nil {
			return
		}
		var lib uintptr
		lib, metalError = purego.Dlopen("/System/Library/Frameworks/Metal.framework/Metal", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if metalError == nil {
			purego.RegisterLibFunc(&createDevice, lib, "MTLCreateSystemDefaultDevice")
		}
	})
	return metalError
}

// Device returns a retained device after a successful Load, or zero if unavailable.
func Device() objc.ID {
	return createDevice()
}
