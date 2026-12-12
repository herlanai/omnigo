//go:build ((linux && !android && !omnigo_webkitgtk) || (windows && !omnigo_webview2)) && (amd64 || arm64)

package host

import (
	"context"
	"fmt"
	"runtime"
)

const Available = true

func runNative(ctx context.Context, o Options) error {
	if o.Window.URL != "" {
		tag := "omnigo_webkitgtk"
		if runtime.GOOS == "windows" {
			tag = "omnigo_webview2"
		}
		return fmt.Errorf("%w: Web main windows require -tags %s and its runtime", ErrUnsupported, tag)
	}
	return runSoftware(ctx, o)
}
