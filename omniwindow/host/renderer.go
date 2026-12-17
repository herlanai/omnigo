package host

import (
	"log"
	"os"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

type windowGPU interface {
	ui.Renderer
	Close()
}

// Only automatic devices are managed. All transitions run on the UI thread.
type rendererSession struct {
	surface *ui.Surface
	open    func() (windowGPU, error)
	device  windowGPU
	retry   time.Time
	closed  bool
}

func (c *ContentWindowOptions) configureRenderer(s *ui.Surface, open func() (windowGPU, error)) *rendererSession {
	if c.Renderer != nil || c.DisableGPU || os.Getenv("OMNIGO_GPU") == "0" {
		s.SetRenderer(c.Renderer)
		return nil
	}
	r := &rendererSession{surface: s, open: open}
	r.prepare(time.Now())
	if r.device == nil && r.retry.IsZero() {
		return nil
	}
	prev := c.Close
	c.Close = func() {
		r.closed = true
		defer r.release()
		if prev != nil {
			prev()
		}
	}
	return r
}

func (r *rendererSession) prepare(now time.Time) {
	if r == nil || r.closed || r.device != nil || now.Before(r.retry) {
		return
	}
	device, err := r.open()
	if err != nil {
		log.Printf("omnigo: GPU unavailable, using CPU: %v", err)
		r.retry = now.Add(5 * time.Second)
		return
	}
	r.device = device
	r.retry = time.Time{}
	r.surface.SetRenderer(device)
}

func (r *rendererSession) release() {
	if r != nil && r.device != nil {
		r.surface.SetRenderer(nil)
		r.device.Close()
		r.device = nil
	}
}

// Do not re-run Canvas in the failing frame. Request a fresh CPU frame,
// then retry hardware on a later paint after the driver has had time to reset.
func (r *rendererSession) failed(now time.Time) bool {
	if r == nil || r.closed {
		return false
	}
	d, ok := r.device.(interface{ ControlFailure() error })
	if !ok || d.ControlFailure() == nil {
		return false
	}
	log.Printf("omnigo: GPU submission failed, switching to CPU: %v", d.ControlFailure())
	r.release()
	r.retry = now.Add(time.Second)
	return true
}

const rendererIdleDelay = 30 * time.Second

func (r *rendererSession) trim() {
	if d, ok := r.device.(interface{ Trim() }); ok {
		d.Trim()
	}
}
