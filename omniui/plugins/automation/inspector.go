package automation

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// Action invokes an accessible control operation by ID. Value is used by
// the "value" action to replace editable text.
type Action struct {
	ID     string `json:"id"`
	Action string `json:"action"`
	Value  string `json:"value,omitempty"`
}

// Inspector routes commands to caller-owned surfaces. Its zero value is
// usable. Attach, detach and Handle run on the same UI goroutine.
type Inspector struct {
	windows map[string]*target
}

type target struct{ handle Handler }

type command struct {
	Window string          `json:"window"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

// Attach registers a surface until the returned detach function is called.
// Call once after the first mount. Detach before destroying the window.
func (i *Inspector) Attach(name string, surface *ui.Surface, rebuild func() error) (detach func(), err error) {
	if strings.TrimSpace(name) == "" || surface == nil {
		return nil, errors.New("automation: window name and surface required")
	}
	if i.windows[name] != nil {
		return nil, fmt.Errorf("automation: window %q already attached", name)
	}
	if i.windows == nil {
		i.windows = make(map[string]*target)
	}
	t := &target{SurfaceHandler(surface, rebuild)}
	i.windows[name] = t
	return func() {
		if t != nil && i.windows[name] == t {
			delete(i.windows, name)
			t = nil
		}
	}, nil
}

// Handle implements Handler. Unscoped requests require exactly one window.
func (i *Inspector) Handle(r Request) (any, error) {
	switch r.Method {
	case "windows":
		names := make([]string, 0, len(i.windows))
		for name := range i.windows {
			names = append(names, name)
		}
		slices.Sort(names)
		return names, nil
	case "window":
		var c command
		if err := json.Unmarshal(r.Params, &c); err != nil {
			return nil, err
		}
		t := i.windows[c.Window]
		if t == nil {
			return nil, fmt.Errorf("automation: unknown window %q", c.Window)
		}
		return t.handle(Request{ID: r.ID, Method: c.Method, Params: c.Params})
	}
	if len(i.windows) == 1 {
		for _, t := range i.windows {
			return t.handle(r)
		}
	}
	return nil, errors.New("automation: select a window using its registered name")
}
