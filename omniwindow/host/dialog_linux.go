//go:build !android && (amd64 || arm64)

package host

import "context"

func desktopDialog(ctx context.Context, r dialogRequest) dialogResult {
	return runZenity(ctx, r)
}
