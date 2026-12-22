package automation

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
)

// Call sends one local request from a worker. Set a deadline on ctx to bound
// the wait. Cancellation cannot undo input already dispatched to the UI.
// Leave window empty for the original single-surface protocol or "windows".
func Call(ctx context.Context, path, window, method string, params any) (json.RawMessage, error) {
	if ctx == nil || path == "" || method == "" {
		return nil, errors.New("automation: context, socket and method required")
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	if window != "" {
		raw, err = json.Marshal(command{Window: window, Method: method, Params: raw})
		if err != nil {
			return nil, err
		}
		method = "window"
	}
	data, err := json.Marshal(Request{ID: json.RawMessage("1"), Method: method, Params: raw})
	if err != nil {
		return nil, err
	}
	if len(data) >= 1<<20 {
		return nil, errors.New("automation: request exceeds 1 MiB")
	}
	c, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	if _, err = c.Write(append(data, '\n')); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	scanner := bufio.NewScanner(c)
	scanner.Buffer(make([]byte, 4096), 64<<20)
	if !scanner.Scan() {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err := scanner.Err(); err != nil {
			return nil, err
		}
		return nil, errors.New("automation: missing response")
	}
	var reply struct {
		ID     int             `json:"id"`
		Result json.RawMessage `json:"result"`
		Error  string          `json:"error"`
	}
	if err = json.Unmarshal(scanner.Bytes(), &reply); err != nil {
		return nil, err
	}
	if reply.ID != 1 {
		return nil, errors.New("automation: mismatched response ID")
	}
	if reply.Error != "" {
		return nil, errors.New(reply.Error)
	}
	if reply.Result == nil {
		return json.RawMessage("null"), nil
	}
	return reply.Result, nil
}
