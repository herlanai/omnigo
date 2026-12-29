package omniweb

import (
	"os"

	"github.com/herlanai/omnigo/internal/codegen"
)

// GenerateTypeScriptIfRequested handles the OMNIGO_GENERATE output path set
// by omni generate. Standalone hosts should call it after registering their
// contracts and before opening assets or listeners. A true result means the
// host must exit, even if generation failed. Events and streams may be nil.
func GenerateTypeScriptIfRequested(router *Router, events *Events, streams *Streams) (bool, error) {
	path := os.Getenv("OMNIGO_GENERATE")
	if path == "" {
		return false, nil
	}
	return true, codegen.WriteTypeScript(path, func() ([]byte, error) {
		return GenerateTypeScriptContracts(router, events, streams)
	})
}
