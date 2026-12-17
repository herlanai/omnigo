//go:build !android && (windows || linux) && (amd64 || arm64)

package gpu

import (
	"errors"
	"image"
)

// OpenWindow opens a device for a borrowed live HWND or X11 window.
// Close it on the same locked UI thread before destroying the window.
func OpenWindow(handle uintptr) (*Device, error) {
	if handle == 0 {
		return nil, ErrUnavailable
	}
	r, err := openNative(handle)
	if err != nil {
		d, fallback := Open()
		if fallback != nil {
			return nil, errors.Join(err, fallback)
		}
		return d, nil
	}
	return &Device{backend: r}, nil
}

type windowTarget struct {
	size      image.Point
	presented bool
}

func (t *windowTarget) target() *windowTarget { return t }

// WithWindowFrame scopes native presentation to the final submission.
// A false result means the caller should present the RGBA buffer.
func (d *Device) WithWindowFrame(width, height int, draw func() error) (bool, error) {
	b, ok := d.backend.(interface{ target() *windowTarget })
	if !ok || d.closed {
		return false, draw()
	}
	t := b.target()
	*t = windowTarget{size: image.Pt(width, height)}
	defer func() { *t = windowTarget{} }()
	err := draw()
	return t.presented, err
}
