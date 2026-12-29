package omniweb

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type deadlineRecorder struct {
	*httptest.ResponseRecorder
	writes []time.Time
}

func (w *deadlineRecorder) SetWriteDeadline(deadline time.Time) error {
	w.writes = append(w.writes, deadline)
	return nil
}

func TestCallBudget(t *testing.T) {
	for _, tc := range []struct {
		header []string
		want   time.Duration
	}{
		{nil, time.Minute},
		{[]string{"30000"}, 29 * time.Second},
		{[]string{"100"}, 95 * time.Millisecond},
		{[]string{"600000"}, time.Minute},
		{[]string{"0"}, 0},
		{[]string{"-3"}, 0},
		{[]string{"600001"}, 0},
		{[]string{"333", "222"}, 0},
		{[]string{"invalid"}, 0},
	} {
		h := http.Header{}
		for _, v := range tc.header {
			h.Add("X-OmniWeb-Timeout-Ms", v)
		}
		if got, ok := callBudget(h, time.Minute); got != tc.want || ok != (tc.want > 0) {
			t.Fatalf("header %v: got %v %v, want %v", tc.header, got, ok, tc.want)
		}
	}
}

func TestHTTPDeadlineAndBatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		h := host(t, &calls)
		h.options.MaxCallDuration = 10 * time.Minute
		var budget time.Duration
		if err := Bind(h.router, "slow", "", func(ctx context.Context, _ struct{}) (int, error) {
			deadline, _ := ctx.Deadline()
			budget = time.Until(deadline)
			<-ctx.Done()
			return 0, ctx.Err()
		}); err != nil {
			t.Fatal(err)
		}
		first := `{"v":1,"id":"slow","method":"slow","params":{}}`
		req := request("batch", "["+first+","+valid+"]")
		req.Header.Set("X-OmniWeb-Timeout-Ms", "30000")
		w := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
		start := time.Now()
		h.ServeHTTP(w, req)
		if budget != 29*time.Second || calls != 0 || w.Code != 200 || strings.Count(w.Body.String(), `"code":"deadline"`) != 2 {
			t.Fatalf("budget %v, calls %d, body %s", budget, calls, w.Body.String())
		}
		if len(w.writes) != 2 || w.writes[0] != start.Add(29*time.Second+responseWriteBudget) || w.writes[1] != time.Now().Add(responseWriteBudget) {
			t.Fatal(w.writes)
		}
	})
}

func TestLongHTTPCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := host(t, new(int))
		h.options.MaxCallDuration = 10 * time.Minute
		if err := Bind(h.router, "work", "", func(ctx context.Context, _ struct{}) (string, error) {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(21 * time.Second):
				return "done", nil
			}
		}); err != nil {
			t.Fatal(err)
		}
		req := request("call", `{"v":1,"id":"one","method":"work","params":{}}`)
		req.Header.Set("X-OmniWeb-Timeout-Ms", "30000")
		w := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
		h.ServeHTTP(w, req)
		if len(w.writes) < 1 || !w.writes[0].After(time.Now()) || w.Code != 200 || !strings.Contains(w.Body.String(), `"result":"done"`) {
			t.Fatal(w.writes, w.Code, w.Body.String())
		}
	})
}

func TestHTTPDeadlinePolicy(t *testing.T) {
	calls := 0
	h := host(t, &calls)
	h.options.MaxCallDuration = -1
	if _, err := NewHTTP(h.router, h.options); err == nil {
		t.Fatal("accepted a negative call duration")
	}
	h.options.MaxCallDuration = time.Minute
	bad := request("call", valid)
	bad.Header.Set("X-OmniWeb-Timeout-Ms", "0")
	w := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	h.ServeHTTP(w, bad)
	if calls != 0 || w.Code != 400 || len(w.writes) > 0 {
		t.Fatal(w.Code, w.writes, calls)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w = &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	h.ServeHTTP(w, request("call", valid).WithContext(ctx))
	if calls != 0 || !strings.Contains(w.Body.String(), `"code":"canceled"`) {
		t.Fatal(calls, w.Body.String())
	}
	w = &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	h.ServeHTTP(w, request("call", valid))
	if calls != 1 || len(w.writes) != 2 || w.writes[1].After(w.writes[0]) {
		t.Fatal(calls, w.writes)
	}
	h.options.MaxCallDuration = 0
	w = &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	h.ServeHTTP(w, request("call", valid))
	if calls != 2 || len(w.writes) != 0 {
		t.Fatal(calls, w.writes)
	}
}
