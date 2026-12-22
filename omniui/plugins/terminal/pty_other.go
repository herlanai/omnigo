//go:build !darwin && !linux && !(windows && (amd64 || arm64))

package terminal

import "context"

func start(context.Context, Options) (backend, error) { return nil, ErrUnsupported }
