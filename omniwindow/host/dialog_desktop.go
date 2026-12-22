//go:build (windows || (linux && !android)) && (amd64 || arm64)

package host

import (
	"context"
	"fmt"
	"strings"
)

// Platform panels run independently of the UI dispatch loop. Results return
// through the same control path as cancellation, even when the queue is full.
func (h *Controller) startDesktopDialog(r dialogRequest, finish func(dialogResult)) (func(), error) {
	if m := r.message; m != nil {
		if m.Parent != "" || m.ParentDark || m.CheckboxLabel != "" || m.CheckboxChecked || len(m.DestructiveButtons) > 0 {
			return nil, fmt.Errorf("%w: desktop message panel options", ErrUnsupported)
		}
	} else {
		f := r.file
		if f.Parent != "" || f.ParentDark || f.Message != "" || f.NameFieldLabel != "" || f.ShowHiddenFiles || f.CreateDirectories || f.TreatPackagesAsDirectories {
			return nil, fmt.Errorf("%w: desktop file panel options", ErrUnsupported)
		}
		for _, filter := range f.Filters {
			if len(filter.MIMETypes) > 0 || len(filter.Extensions) == 0 || strings.ContainsAny(filter.Name, "|\r\n\x00") {
				return nil, fmt.Errorf("%w: file filter", ErrUnsupported)
			}
			for _, ext := range filter.Extensions {
				if strings.ContainsAny(ext, " ;?|[]") {
					return nil, fmt.Errorf("%w: file extension", ErrUnsupported)
				}
			}
		}
	}
	ctx, cancel := context.WithCancel(h.ctx)
	go func() {
		defer cancel()
		result := desktopDialog(ctx, r)
		if ctx.Err() == nil {
			h.control(func() { finish(result) })
		}
	}()
	return cancel, nil
}
