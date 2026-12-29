//go:build !omnigo_goonly

package apphost

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/herlanai/omnigo/omniweb"
	"github.com/herlanai/omnigo/omniwindow/host"
)

// Check that ServeWindow wires the call policy to its real loopback server.
// The handler reports the budget it received without delaying the test.
func TestWindowHTTPBudget(t *testing.T) {
	r := omniweb.NewRouter(1, 1024)
	if err := omniweb.Bind(r, "task.check", "", func(ctx context.Context, _ int) (int64, error) {
		deadline, ok := ctx.Deadline()
		if !ok {
			return 0, nil
		}
		return time.Until(deadline).Milliseconds(), nil
	}); err != nil {
		t.Fatal(err)
	}
	web := WebOptions{Assets: fstest.MapFS{"index.html": {Data: []byte("<html></html>")}}, Router: r, Routes: http.NewServeMux()}
	web.Window.URL = "/"
	err := ServeWindow(t.Context(), func(ctx context.Context, opts host.Options) error {
		origin := strings.TrimSuffix(opts.Window.URL, "/")
		client := &http.Client{Timeout: 5 * time.Second}
		defer client.CloseIdleConnections()
		for ms, want := range map[string]int64{"": 600000, "30000": 29000, "90000": 89000} {
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+omniweb.Prefix+"call", strings.NewReader(`{"v":1,"id":"1","method":"task.check","params":1}`))
			if err != nil {
				return err
			}
			req.Header.Set("Origin", origin)
			req.Header.Set("Content-Type", "application/json")
			if ms != "" {
				req.Header.Set("X-OmniWeb-Timeout-Ms", ms)
			}
			res, err := client.Do(req)
			if err != nil {
				return err
			}
			var response omniweb.Response
			err = json.NewDecoder(res.Body).Decode(&response)
			res.Body.Close()
			var budget int64
			if err != nil || res.StatusCode != http.StatusOK || json.Unmarshal(response.Result, &budget) != nil || budget > want || budget < want-client.Timeout.Milliseconds() {
				return fmt.Errorf("timeout %q, status %d, response %+v, error %v", ms, res.StatusCode, response, err)
			}
		}
		return nil
	}, host.Options{}, web)
	if err != nil {
		t.Fatal(err)
	}
}
