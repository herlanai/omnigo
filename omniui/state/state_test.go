package state

import "testing"

func TestBatchAndLazyChain(t *testing.T) {
	calls, updates := 0, 0
	scope := &Scope{Invalidate: func() { updates++ }}
	a, b := New(scope, 1), New(scope, 2)
	sum := Memo(func() int { calls++; return a.Get() + b.Get() }, a, b)
	twice := Memo(func() int { return 2 * sum.Get() }, sum)
	if a.Set(1) || calls != 0 || updates != 0 || twice.Get() != 6 || twice.Get() != 6 || calls != 1 {
		t.Fatal("initial caching")
	}
	scope.Batch(func() {
		a.Set(3)
		scope.Batch(func() { b.Set(4) })
		if updates != 0 || twice.Get() != 14 {
			t.Fatal("stale intermediate read")
		}
		a.Set(5)
	})
	if calls != 2 || updates != 1 || twice.Get() != 18 || calls != 3 {
		t.Fatal(calls, updates)
	}
}
func TestRetryAfterPanic(t *testing.T) {
	s := New(nil, 0)
	m := Memo(func() int { return 6 / s.Get() }, s)
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("expected panic")
			}
		}()
		m.Get()
	}()
	s.Set(2)
	if m.Get() != 3 {
		t.Fatal("stale value")
	}
}
