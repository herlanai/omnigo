//go:build !ios && !android

package host

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/herlanai/omnigo/omniwindow"
)

// Kept portable for argument and result tests on non-Linux builders.
func zenityOptions(r dialogRequest) ([]string, error) {
	if m := r.message; m != nil {
		if len(m.Buttons) > 2 || m.DefaultButton != 0 || (len(m.Buttons) == 2 && m.CancelButton != 1) {
			return nil, fmt.Errorf("%w: zenity supports one or two buttons with the first as default", ErrUnsupported)
		}
		text := m.Message
		if m.Detail != "" {
			text += "\n\n" + m.Detail
		}
		mode := m.Kind
		if mode == "" {
			mode = "info"
		}
		args := []string{"--no-markup", "--title=" + m.Title, "--text=" + text, "--ok-label=" + m.Buttons[0]}
		if len(m.Buttons) == 2 {
			if mode != "info" && mode != "question" {
				return nil, ErrUnsupported
			}
			mode = "question"
			args = append(args, "--cancel-label="+m.Buttons[1])
		} else if mode == "question" {
			return nil, ErrUnsupported
		}
		return append([]string{"--" + mode}, args...), nil
	}
	f := r.file
	// Zenity cannot distinguish filename delimiters from multiple selections.
	if f.Multiple || (f.Directory && len(f.Filters) > 0) {
		return nil, ErrUnsupported
	}
	args := []string{"--file-selection", "--title=" + f.Title}
	if f.Directory {
		args = append(args, "--directory")
	}
	if r.save {
		args = append(args, "--save", "--confirm-overwrite")
	}
	if f.DefaultPath != "" {
		args = append(args, "--filename="+f.DefaultPath)
	}
	if f.ButtonLabel != "" {
		args = append(args, "--ok-label="+f.ButtonLabel)
	}
	for _, filter := range f.Filters {
		patterns := []string{}
		for _, ext := range filter.Extensions {
			if ext == "*" {
				patterns = append(patterns, "*")
			} else {
				patterns = append(patterns, "*."+ext)
			}
		}
		name := filter.Name
		if name == "" {
			name = strings.Join(patterns, ", ")
		}
		args = append(args, "--file-filter="+name+" | "+strings.Join(patterns, " "))
	}
	return args, nil
}

func runZenity(ctx context.Context, r dialogRequest) dialogResult {
	args, err := zenityOptions(r)
	if err != nil {
		return dialogResult{err: err}
	}
	tool, err := exec.LookPath("zenity")
	if err != nil {
		return dialogResult{err: fmt.Errorf("%w: zenity unavailable", ErrUnsupported)}
	}
	body, err := exec.CommandContext(ctx, tool, args...).Output()
	if ctx.Err() != nil {
		return dialogResult{err: ctx.Err()}
	}
	var exit *exec.ExitError
	canceled := errors.As(err, &exit) && exit.ExitCode() == 1 && len(exit.Stderr) == 0
	if err != nil && !canceled {
		return dialogResult{err: fmt.Errorf("host: zenity: %w", err)}
	}
	return zenityResult(r, body, canceled)
}

func zenityResult(r dialogRequest, body []byte, canceled bool) dialogResult {
	if m := r.message; m != nil {
		index := 0
		if canceled {
			index = m.CancelButton
		}
		return dialogResult{message: omniwindow.MessageDialogResult{Response: index}}
	}
	if canceled {
		return dialogResult{file: omniwindow.FileDialogResult{Canceled: true}}
	}
	path := strings.TrimSuffix(string(body), "\n")
	if !filepath.IsAbs(path) || strings.ContainsRune(path, 0) {
		return dialogResult{err: errors.New("host: invalid file selection")}
	}
	return dialogResult{file: omniwindow.FileDialogResult{Paths: []string{path}}}
}
