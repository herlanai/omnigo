package host

import (
	"context"
	"strings"
	"testing"
)

func TestWindowTask(t *testing.T) {
	for _, stage := range []string{"before", "work", "queued", "apply", "complete", "panic"} {
		t.Run(stage, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			trace := ""
			if stage == "before" {
				cancel()
			}
			err := runWindowTask(ctx, func() func() {
				trace += "work"
				if stage == "panic" {
					panic("failure")
				}
				if stage == "work" {
					cancel()
				}
				return func() {
					trace += "apply"
					if stage == "apply" {
						cancel()
					}
				}
			}, func(_ context.Context, fn func() error) (<-chan error, error) {
				trace += "post"
				if stage == "queued" {
					cancel()
				}
				done := make(chan error, 1)
				done <- fn()
				return done, nil
			}, func() { trace += "paint" })
			if stage == "panic" {
				if err == nil || !strings.Contains(err.Error(), "failure") {
					t.Fatal(err)
				}
				return
			}
			want := map[string]string{"before": "", "work": "work", "queued": "workpost", "apply": "workpostapply", "complete": "workpostapplypaint"}
			if err != nil || trace != want[stage] {
				t.Fatal(trace, err)
			}
		})
	}
}
