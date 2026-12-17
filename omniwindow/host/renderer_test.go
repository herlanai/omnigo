package host

import (
	"errors"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

type testWindowGPU struct {
	ui.Renderer
	closed int
}

func (d *testWindowGPU) Close() { d.closed++ }

func TestWindowGPUOwnership(t *testing.T) {
	for _, tt := range []struct {
		name                                    string
		disabled, envOff, explicit, unavailable bool
		opens, closes                           int
	}{
		{name: "default", opens: 1, closes: 1},
		{name: "disabled", disabled: true},
		{name: "environment", envOff: true},
		{name: "explicit", explicit: true},
		{name: "unavailable", unavailable: true, opens: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("OMNIGO_GPU", map[bool]string{true: "0"}[tt.envOff])
			s, err := ui.NewSurface(80, 60, ui.NewTheme(false))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			device := &testWindowGPU{}
			opens, closed := 0, 0
			c := ContentWindowOptions{DisableGPU: tt.disabled, Close: func() { closed++ }}
			if tt.explicit {
				c.Renderer = device
			}
			c.configureRenderer(s, func() (windowGPU, error) {
				opens++
				if tt.unavailable {
					return nil, errors.New("no GPU")
				}
				return device, nil
			})
			if tt.unavailable || tt.disabled || tt.envOff {
				if _, err := s.Render(); err != nil {
					t.Fatal(err)
				}
			}
			c.close()
			if opens != tt.opens || device.closed != tt.closes || closed != 1 {
				t.Fatalf("opens=%d releases=%d callbacks=%d", opens, device.closed, closed)
			}
		})
	}
}

type failedGPU struct{ testWindowGPU }

func (*failedGPU) ControlFailure() error { return errors.New("device removed") }

func TestWindowGPURecovery(t *testing.T) {
	t.Setenv("OMNIGO_GPU", "")
	s, err := ui.NewSurface(32, 32, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var c ContentWindowOptions
	first, second := &failedGPU{}, &testWindowGPU{}
	attempts := 0
	r := c.configureRenderer(s, func() (windowGPU, error) {
		attempts++
		switch attempts {
		case 1:
			return first, nil
		case 2:
			return nil, errors.New("resetting")
		default:
			return second, nil
		}
	})
	now := time.Unix(100, 0)
	if !r.failed(now) || first.closed != 1 {
		t.Fatal("failed device was not released")
	}
	if _, err = s.Render(); err != nil {
		t.Fatal(err)
	}
	r.prepare(now.Add(time.Millisecond))
	if attempts != 1 {
		t.Fatal("premature retry")
	}
	r.prepare(now.Add(time.Second))
	if attempts != 2 || r.device != nil {
		t.Fatal("must stay on CPU while resetting")
	}
	r.prepare(now.Add(6 * time.Second))
	if r.device != second || r.failed(now) {
		t.Fatal("device not recovered")
	}
	c.close()
	r.prepare(now.Add(time.Hour))
	if attempts != 3 || second.closed != 1 {
		t.Fatal("closed window reopened GPU")
	}
}
