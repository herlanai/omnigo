package state

import "testing"

func TestSubscribeMemoDiamond(t *testing.T) {
	scope := &Scope{}
	value := New(scope, 0)
	calls, notifications, scopeChanges := 0, 0, 0
	scope.Invalidate = func() { scopeChanges++ }
	doubled := Memo(func() int { calls++; return 2 * value.Get() }, value)
	sum := Memo(func() int { return doubled.Get() + value.Get() }, doubled, value, doubled)
	stop := Subscribe(sum, func() { notifications++ })
	scope.Batch(func() { value.Set(1); value.Set(1); value.Set(2) })
	if notifications != 2 || calls != 0 || scopeChanges != 1 || sum.Get() != 6 {
		t.Fatal(notifications, calls, scopeChanges)
	}
	stop()
	stop()
	value.Set(3)
	if len(value.observers) != 0 || notifications != 2 || sum.Get() != 9 {
		t.Fatal("stale observer")
	}
}
