//go:build !darwin || ios || (!amd64 && !arm64)

package gameaudio

func Open(*Mixer) (Output, error) { return nil, ErrUnavailable }
