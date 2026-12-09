package omniweb

import (
	"fmt"
	"testing"
)

// Each iteration includes successful delivery and draining the target queue.
// Unrelated subscriptions stay connected for the whole benchmark.
func BenchmarkEventRouting(b *testing.B) {
	for _, unrelated := range []int{0, 31, 127} {
		b.Run(fmt.Sprintf("unrelated_%d", unrelated), func(b *testing.B) {
			e := NewEvents()
			defer e.Close()
			for _, name := range []string{"tick", "other"} {
				if err := e.Register(name, ""); err != nil {
					b.Fatal(err)
				}
			}
			target, _, err := e.subscribe([]string{"tick"}, nil)
			if err != nil {
				b.Fatal(err)
			}
			for range unrelated {
				if _, _, err := e.subscribe([]string{"other"}, nil); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportAllocs()
			for b.Loop() {
				d, err := e.Publish("tick", 42)
				if err != nil || d.Delivered != 1 {
					b.Fatal(d, err)
				}
				<-target.queue
			}
		})
	}
}
