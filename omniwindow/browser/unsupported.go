//go:build !js || !wasm

package browser

import (
	"context"
	"errors"
)

func Run(context.Context, Options) error {
	return errors.New("browser: build with GOOS=js GOARCH=wasm")
}
