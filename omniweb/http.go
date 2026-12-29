package omniweb

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/herlanai/omnigo/internal/runtime/rpc"
)

// HTTPOptions is host configuration, never deserialized from a client message.
// Host is the exact backend authority, including port. Origins are exact browser
// origins; no wildcards, credentials, paths or opaque/null origins are accepted.
type HTTPOptions struct {
	Streams          *Streams
	Events           *Events
	Host             string
	Origins          []string
	Grants           []string
	MaxRequestBytes  int64
	MaxResponseBytes int
	MaxBatch         int
	// MaxCallDuration bounds the entire validated unary or batch request.
	// A positive duration gives calls their own socket write deadline and
	// lets clients shorten the handler budget. Zero keeps the host policy.
	MaxCallDuration time.Duration
}

type HTTP struct {
	source  *RequestSource
	router  *rpc.Router
	options HTTPOptions
	origins map[string]bool
}

func NewHTTP(router *Router, o HTTPOptions) (*HTTP, error) {
	if o.MaxCallDuration < 0 {
		return nil, errors.New("omniweb: negative call duration")
	}
	if router == nil || o.Host == "" || len(o.Origins) == 0 {
		return nil, errors.New("omniweb: router, host and origins required")
	}
	u, err := url.Parse("http://" + o.Host)
	if err != nil || u.Host != o.Host || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("omniweb: invalid host")
	}
	if o.MaxRequestBytes <= 0 {
		o.MaxRequestBytes = 1 << 20
	}
	if o.MaxResponseBytes <= 0 {
		o.MaxResponseBytes = 4 << 20
	}
	if o.MaxBatch <= 0 {
		o.MaxBatch = 64
	}
	o.Grants = append([]string(nil), o.Grants...)
	o.Origins = append([]string(nil), o.Origins...)
	h := &HTTP{source: &RequestSource{}, router: router, options: o, origins: make(map[string]bool)}
	for _, origin := range o.Origins {
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.String() != origin {
			return nil, errors.New("omniweb: invalid origin")
		}
		h.origins[origin] = true
	}
	return h, nil
}

func (h *HTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fail := func(status int, code string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(Fault{Code: code, Message: http.StatusText(status)})
	}
	if r.Host != h.options.Host {
		fail(http.StatusForbidden, "host")
		return
	}
	if r.URL.Path != Prefix+"call" && r.URL.Path != Prefix+"batch" && r.URL.Path != Prefix+"events" && r.URL.Path != Prefix+"stream" && r.URL.Path != Prefix+"stream/ack" {
		fail(http.StatusNotFound, "path")
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		fail(http.StatusMethodNotAllowed, "method")
		return
	}
	if !h.origins[r.Header.Get("Origin")] {
		fail(http.StatusForbidden, "origin")
		return
	}
	// Requests use a same-origin host or dev proxy. Deliberately no permissive CORS.
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		fail(http.StatusUnsupportedMediaType, "content_type")
		return
	}
	if r.Header.Get("Content-Encoding") != "" {
		fail(http.StatusUnsupportedMediaType, "content_encoding")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, h.options.MaxRequestBytes)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			fail(http.StatusRequestEntityTooLarge, "too_large")
		} else {
			fail(http.StatusBadRequest, "body")
		}
		return
	}
	r = r.WithContext(context.WithValue(r.Context(), sourceKey{}, h.source))
	if r.URL.Path == Prefix+"stream/ack" {
		h.streamAck(w, r, raw)
		return
	}
	if r.URL.Path == Prefix+"stream" {
		h.stream(w, r, raw)
		return
	}
	if r.URL.Path == Prefix+"events" {
		h.events(w, r, raw)
		return
	}
	var requests []Request
	batch := r.URL.Path == Prefix+"batch"
	if batch {
		err = decode(raw, &requests)
	} else {
		var request Request
		err = decode(raw, &request)
		requests = []Request{request}
	}
	if err != nil || len(requests) == 0 || len(requests) > h.options.MaxBatch {
		fail(http.StatusBadRequest, "invalid_request")
		return
	}
	seen := make(map[string]bool, len(requests))
	// Validate the entire batch before any service side effect. Execution itself
	// is sequential and non-transactional, preserving caller order and limits.
	for _, request := range requests {
		if validate(request) != nil || seen[request.ID] {
			fail(http.StatusBadRequest, "invalid_request")
			return
		}
		seen[request.ID] = true
	}
	ctx := r.Context()
	if limit := h.options.MaxCallDuration; limit > 0 {
		budget, ok := callBudget(r.Header, limit)
		if !ok {
			fail(http.StatusBadRequest, "invalid_timeout")
			return
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, budget)
		defer cancel()
		deadline, _ := ctx.Deadline()
		// Server.WriteTimeout starts before dispatch. Give a cooperative
		// handler time to return a structured deadline error as well.
		err := http.NewResponseController(w).SetWriteDeadline(deadline.Add(responseWriteBudget))
		if err != nil && !errors.Is(err, http.ErrNotSupported) {
			fail(http.StatusInternalServerError, "write_deadline")
			return
		}
	}
	responses := make([]Response, 0, len(requests))
	for _, request := range requests {
		responses = append(responses, execute(ctx, h.router, request, h.options.Grants))
	}
	var value any = responses
	if !batch {
		value = responses[0]
	}
	encoded, err := json.Marshal(value)
	if h.options.MaxCallDuration > 0 {
		// A quick method must not leave a slow reader the whole call budget.
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(responseWriteBudget))
	}
	if err != nil {
		fail(http.StatusInternalServerError, "encoding")
		return
	}
	if len(encoded) > h.options.MaxResponseBytes {
		fail(http.StatusInternalServerError, "response_too_large")
		return
	}
	_, _ = w.Write(encoded)
}

const responseWriteBudget = 10 * time.Second

// The SDK timeout covers the entire round trip. Reserve up to a second
// for encoding and delivery, without ever extending a host-supplied limit.
func callBudget(header http.Header, limit time.Duration) (time.Duration, bool) {
	values := header.Values("X-OmniWeb-Timeout-Ms")
	if len(values) == 0 {
		return limit, true
	}
	ms, err := strconv.ParseUint(values[0], 10, 32)
	if len(values) != 1 || err != nil || ms == 0 || ms > 600_000 {
		return 0, false
	}
	timeout := time.Duration(ms) * time.Millisecond
	return min(limit, timeout-min(time.Second, timeout/20)), true
}
