package mobilebuild

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Device IDs are accepted verbatim by dev. Offline and unsigned iOS targets
// are reported for diagnostics only. Discovery never boots or installs.
type Device struct {
	Target string `json:"target"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	State  string `json:"state"`
}

func adbInventory(list string) []Device {
	var result []Device
	for _, line := range strings.Split(list, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] == "List" || fields[0] == "*" {
			continue
		}
		name := fields[0]
		for _, value := range fields[2:] {
			if v, ok := strings.CutPrefix(value, "model:"); ok {
				name = strings.ReplaceAll(v, "_", " ")
			}
		}
		result = append(result, Device{"android", fields[0], name, fields[1]})
	}
	return result
}

func simInventory(list string) []Device {
	var result []Device
	ios := false
	for _, line := range strings.Split(list, "\n") {
		text := strings.TrimSpace(line)
		if strings.HasPrefix(text, "--") {
			ios = strings.HasPrefix(text, "-- iOS ")
			continue
		}
		if !ios || strings.Contains(strings.ToLower(text), "unavailable") {
			continue
		}
		m := simulatorUDID.FindStringSubmatch(text)
		if m == nil {
			continue
		}
		name, suffix, _ := strings.Cut(text, m[0])
		state := strings.Trim(strings.TrimSpace(suffix), "()")
		if state != "Booted" && state != "Shutdown" {
			continue
		}
		result = append(result, Device{"ios-simulator", m[1], strings.TrimSpace(name), state})
	}
	return result
}

func iosInventory(data []byte) []Device {
	var doc struct {
		Result struct {
			Devices []struct {
				Identifier           string
				DeviceProperties     struct{ Name string }
				ConnectionProperties struct{ TunnelState string }
				HardwareProperties   struct{ Platform, Reality string }
			}
		}
	}
	if json.Unmarshal(data, &doc) != nil {
		return nil
	}
	var result []Device
	for _, d := range doc.Result.Devices {
		if strings.EqualFold(d.HardwareProperties.Reality, "simulated") || !strings.EqualFold(d.HardwareProperties.Platform, "ios") || d.Identifier == "" {
			continue
		}
		result = append(result, Device{"ios", d.Identifier, d.DeviceProperties.Name, d.ConnectionProperties.TunnelState})
	}
	return result
}

// Devices reports the union of independently available tools. Each query
// is bounded so an unresponsive tool does not prevent other discovery.
func Devices(ctx context.Context) ([]Device, error) {
	result := []Device{}
	var failures []error
	query := func(name string, args ...string) ([]byte, bool) {
		child, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		data, err := exec.CommandContext(child, name, args...).Output()
		if err != nil {
			failures = append(failures, fmt.Errorf("%s %s: %w", name, args[0], err))
		}
		return data, err == nil
	}
	available := false
	if list, ok := query("adb", "devices", "-l"); ok {
		available = true
		result = append(result, adbInventory(string(list))...)
	}
	if runtime.GOOS == "darwin" {
		if list, ok := query("xcrun", "simctl", "list", "devices", "available"); ok {
			available = true
			result = append(result, simInventory(string(list))...)
		}
		if dir, err := os.MkdirTemp("", "omni-device-*"); err == nil {
			defer os.RemoveAll(dir)
			path := filepath.Join(dir, "devices.json")
			if _, ok := query("xcrun", "devicectl", "list", "devices", "--json-output", path); ok {
				if data, err := os.ReadFile(path); err == nil {
					available = true
					result = append(result, iosInventory(data)...)
				}
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !available {
		return nil, errors.Join(failures...)
	}
	return result, nil
}

func selectID(request string, ids []string) (string, error) {
	for _, id := range ids {
		if id == request {
			return id, nil
		}
	}
	return "", fmt.Errorf("mobilebuild: target %q unavailable, see omni mobile devices", request)
}
