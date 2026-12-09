package omniweb

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEventPermissionsSnapshotAndOverflow(t *testing.T) {
	e := NewEvents()
	defer e.Close()
	if err := e.Register("progress", "read"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.subscribe([]string{"progress"}, nil); !errors.Is(err, ErrForbidden) {
		t.Fatal(err)
	}
	sub, off, err := e.subscribe([]string{"progress"}, []string{"read"})
	if err != nil {
		t.Fatal(err)
	}
	defer off()
	value := map[string]int{"n": 1}
	e.Publish("progress", value)
	value["n"] = 2
	if string((<-sub.queue).Data) != `{"n":1}` {
		t.Fatal("payload aliased")
	}
	for i := 0; i < 64; i++ {
		if d, err := e.Publish("progress", i); err != nil || d.Delivered != 1 {
			t.Fatal(d, err)
		}
	}
	if d, err := e.Publish("progress", 65); err != nil || d.Disconnected != 1 {
		t.Fatal(d, err)
	}
	if reason := <-sub.end; reason != "overflow" {
		t.Fatal(reason)
	}
	if d, _ := e.Publish("progress", 66); d.Delivered != 0 {
		t.Fatal(d)
	}
}
func TestHTTPEventsReadyDeliveryAndClose(t *testing.T) {
	e := NewEvents()
	e.Register("progress", "read")
	h, err := NewHTTP(NewRouter(1, 1024), HTTPOptions{Events: e, Host: "app.test", Origins: []string{"http://app.test"}, Grants: []string{"read"}})
	if err != nil {
		t.Fatal(err)
	}
	finished := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { defer close(finished); h.ServeHTTP(w, r) }))
	defer server.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "POST", server.URL+Prefix+"events", strings.NewReader(`{"v":1,"topics":["progress"]}`))
	req.Host = "app.test"
	req.Header.Set("Origin", "http://app.test")
	req.Header.Set("Content-Type", "application/json")
	response, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != 200 || response.Header.Get("Content-Type") != "application/x-ndjson" {
		t.Fatal(response.Status)
	}
	decoder := json.NewDecoder(response.Body)
	var frame eventFrame
	if err := decoder.Decode(&frame); err != nil || frame.Kind != "ready" {
		t.Fatal(frame, err)
	}
	e.Publish("progress", 42)
	if err := decoder.Decode(&frame); err != nil || frame.Topic != "progress" || string(frame.Data) != "42" {
		t.Fatal(frame, err)
	}
	e.Close()
	if err := decoder.Decode(&frame); err != nil || frame.Code != "closed" {
		t.Fatal(frame, err)
	}
	<-finished
}
func TestEventHTTPRejectsUntrustedSubscriptions(t *testing.T) {
	e := NewEvents()
	e.Register("private", "read")
	h, _ := NewHTTP(NewRouter(1, 1024), HTTPOptions{Events: e, Host: "app.test", Origins: []string{"http://app.test"}})
	for _, origin := range []string{"http://evil.test", "http://app.test"} {
		r := httptest.NewRequest("POST", "http://app.test"+Prefix+"events", strings.NewReader(`{"v":1,"topics":["private"]}`))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

type eventFlushRecorder struct {
	*httptest.ResponseRecorder
	onFlush func()
}

func (r eventFlushRecorder) Flush() { r.onFlush() }

func TestHTTPEventsFlushQueuedBurst(t *testing.T) {
	e := NewEvents()
	if err := e.Register("progress", ""); err != nil {
		t.Fatal(err)
	}
	h, err := NewHTTP(NewRouter(1, 1024), HTTPOptions{Events: e, Host: "app.test", Origins: []string{"http://app.test"}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := httptest.NewRequestWithContext(ctx, "POST", "http://app.test"+Prefix+"events", strings.NewReader(`{"v":1,"topics":["progress"]}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://app.test")
	response := httptest.NewRecorder()
	flushes := 0
	h.ServeHTTP(eventFlushRecorder{response, func() {
		flushes++
		if flushes == 1 {
			for _, data := range []string{"one", "two", "three"} {
				if d, err := e.Publish("progress", data); err != nil || d.Delivered != 1 {
					t.Fatal(d, err)
				}
			}
			return
		}
		cancel()
	}}, r)
	decoder := json.NewDecoder(response.Body)
	for _, want := range []string{"", `"one"`, `"two"`, `"three"`} {
		var frame eventFrame
		if err := decoder.Decode(&frame); err != nil || string(frame.Data) != want {
			t.Fatalf("expected %q, got %s (%v)", want, frame.Data, err)
		}
	}
}

func TestEventIndexCleanup(t *testing.T) {
	e := NewEvents()
	for _, name := range []string{"a", "b"} {
		if err := e.Register(name, ""); err != nil {
			t.Fatal(err)
		}
	}
	both, off, err := e.subscribe([]string{"a", "b"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	onlyB, offB, err := e.subscribe([]string{"b"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range cap(both.queue) {
		if d, err := e.Publish("a", 1); err != nil || d.Delivered != 1 {
			t.Fatal(d, err)
		}
	}
	if d, err := e.Publish("a", 2); err != nil || d.Disconnected != 1 {
		t.Fatal(d, err)
	}
	if d, err := e.Publish("b", 3); err != nil || d != (EventDelivery{Delivered: 1}) {
		t.Fatal(d, err)
	}
	if frame := <-onlyB.queue; frame.Topic != "b" {
		t.Fatal(frame)
	}
	off()
	off()
	e.Close()
	offB()
	for name, topic := range e.topics {
		if len(topic.listeners) != 0 {
			t.Fatal("stale subscription", name)
		}
	}
}

func TestTypedEventContract(t *testing.T) {
	var e Events
	type progress struct {
		Done int `json:"done"`
	}
	pub, err := RegisterEvent[*progress](&e, "task.progress", "read")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = RegisterEvent[int](&e, "task.progress", ""); err == nil {
		t.Fatal("duplicate registration")
	}
	if _, err = e.Publish("task.progress", 42); !errors.Is(err, ErrInvalidRequest) {
		t.Fatal("untyped publish violated contract", err)
	}
	if _, _, err := e.subscribe([]string{"task.progress"}, nil); !errors.Is(err, ErrForbidden) {
		t.Fatal(err)
	}
	sub, off, err := e.subscribe([]string{"task.progress"}, []string{"read"})
	if err != nil {
		t.Fatal(err)
	}
	defer off()
	if _, err = pub(&progress{3}); err != nil {
		t.Fatal(err)
	}
	if got := string((<-sub.queue).Data); got != `{"done":3}` {
		t.Fatal(got)
	}
	if _, err = pub(nil); err != nil {
		t.Fatal(err)
	}
	if got := string((<-sub.queue).Data); got != "null" {
		t.Fatal(got)
	}
	if err = e.Register("dynamic", ""); err != nil {
		t.Fatal(err)
	}
	r := NewRouter(1, 1024)
	if err := Bind(r, "task.get", "", func(context.Context, struct{}) (progress, error) { return progress{}, nil }); err != nil {
		t.Fatal(err)
	}
	ts, err := GenerateTypeScriptWithEvents(r, &e)
	if err != nil {
		t.Fatal(err)
	}
	for _, pattern := range []string{`export type Events = {`, `"dynamic": unknown;`, `"task.progress": (Wire2 | null);`} {
		if !strings.Contains(string(ts), pattern) {
			t.Fatal(string(ts))
		}
	}
}
