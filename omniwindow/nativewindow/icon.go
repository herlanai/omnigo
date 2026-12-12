package nativewindow

import (
	"errors"
	"image"

	"golang.org/x/image/draw"
)

func (w *Window) ready() error {
	if icon := w.options.Icon; icon != nil {
		b := icon.Bounds()
		if b.Empty() || b.Dx() > 4096 || b.Dy() > 4096 {
			return errors.New("nativewindow: invalid icon dimensions")
		}
		driver, ok := w.driver.(interface{ setIcon(image.Image) error })
		if !ok {
			return errors.New("nativewindow: driver does not support window icons")
		}
		if err := driver.setIcon(icon); err != nil {
			return err
		}
		w.options.Icon = nil
	}
	if w.options.Ready != nil {
		if err := w.options.Ready(w); err != nil {
			return err
		}
	}
	if d, ok := w.driver.(interface{ initialResize() Event }); ok {
		if e := d.initialResize(); e.DPI != 0 {
			_, err := w.handleEvent(e)
			return err
		}
	}
	return nil
}

// Fit an icon into a square without distorting its aspect ratio. Transparent
// margins keep non-square artwork centered at every system icon size.
func iconAt(src image.Image, size int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	b := src.Bounds()
	longest := max(b.Dx(), b.Dy())
	width := max(1, (b.Dx()*size+longest/2)/longest)
	height := max(1, (b.Dy()*size+longest/2)/longest)
	left, top := (size-width)/2, (size-height)/2
	draw.CatmullRom.Scale(out, image.Rect(left, top, left+width, top+height), src, b, draw.Src, nil)
	return out
}
