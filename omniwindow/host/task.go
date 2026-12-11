package host

import (
	"context"
	"fmt"
	"log"
	"runtime/debug"
)

// runWindowTask runs on a worker. Cancellation is checked both before work
// and at delivery, including when a completion is already queued.
func runWindowTask(ctx context.Context, work func() func(), post func(context.Context, func() error) (<-chan error, error), repaint func()) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("worker panic: %v\n%s", p, debug.Stack())
		}
	}()
	if ctx.Err() != nil || work == nil {
		return nil
	}
	apply := work()
	if ctx.Err() != nil {
		return nil
	}
	done, err := post(ctx, func() error {
		if ctx.Err() != nil {
			return nil
		}
		if apply != nil {
			apply()
		}
		if ctx.Err() == nil {
			repaint()
		}
		return nil
	})
	if err != nil {
		return err
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return nil
	}
}

func (h *Controller) taskRunner(ctx context.Context, repaint func()) func(func() func()) {
	return func(work func() func()) {
		go func() {
			if err := runWindowTask(ctx, work, h.post, repaint); err != nil && ctx.Err() == nil {
				log.Printf("host background task: %v", err)
			}
		}()
	}
}
