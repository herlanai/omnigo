package mobilekit

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// PowerState is a snapshot. Level is a percentage from 0 to 100 or -1 when
// the platform cannot measure it (for example, an iOS simulator).
type PowerState struct {
	Level              int
	Charging, LowPower bool
}

var power func() (PowerState, error)
var keepScreen func(bool) error
var share func(string) error

// Power queries system battery and power-saving state without requesting
// permission or registering a long-lived observer.
func Power() (PowerState, error) {
	if power == nil {
		return PowerState{Level: -1}, ErrUnsupported
	}
	return power()
}

// KeepScreenOn controls automatic screen sleep while the application is in
// the foreground. Call with false when the activity requiring it ends.
func KeepScreenOn(enabled bool) error {
	if keepScreen == nil {
		return ErrUnsupported
	}
	return keepScreen(enabled)
}

// ShareText requests the system share chooser in response to a user action.
// Returning nil indicates the request was dispatched, never that text was sent.
func ShareText(text string) error {
	if share == nil {
		return ErrUnsupported
	}
	if text == "" || len(text) > 128<<10 || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return errors.New("mobilekit: expected 1 to 131072 bytes of UTF-8 text without NUL")
	}
	return share(text)
}

// Both native drivers encode percent+1 in the low byte, reserving zero
// for unknown battery capacity.
func unpackPower(value int) PowerState {
	level := (value & 255) - 1
	if level > 100 {
		level = -1
	}
	return PowerState{Level: level, Charging: value&256 != 0, LowPower: value&512 != 0}
}
