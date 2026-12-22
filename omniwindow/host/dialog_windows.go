//go:build amd64 || arm64

package host

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unsafe"

	"github.com/herlanai/omnigo/omniwindow"
	"golang.org/x/sys/windows"
)

var (
	commonDialog  = windows.NewLazySystemDLL("comdlg32.dll")
	openFilePanel = commonDialog.NewProc("GetOpenFileNameW")
	saveFilePanel = commonDialog.NewProc("GetSaveFileNameW")
	panelError    = commonDialog.NewProc("CommDlgExtendedError")
	dialogUser    = windows.NewLazySystemDLL("user32.dll")
	threadWindows = dialogUser.NewProc("EnumThreadWindows")
	windowClass   = dialogUser.NewProc("GetClassNameW")
	postDialog    = dialogUser.NewProc("PostMessageW")
	closePanel    = windows.NewCallback(func(hwnd, unused uintptr) uintptr {
		var name [32]uint16
		windowClass.Call(hwnd, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
		if windows.UTF16ToString(name[:]) == "#32770" {
			postDialog.Call(hwnd, 0x0010, 0, 0) // WM_CLOSE
		}
		return 1
	})
)

// OPENFILENAMEW, including the extended members on 64-bit Windows.
type filePanel struct {
	size                           uint32
	owner, instance                uintptr
	filter, customFilter           *uint16
	customSize, index              uint32
	file                           *uint16
	fileSize                       uint32
	fileTitle                      *uint16
	titleSize                      uint32
	initial, title                 *uint16
	flags                          uint32
	offset, extension              uint16
	defaultExt                     *uint16
	data, hook, template, reserved uintptr
	reservedSize, flagsEx          uint32
}

// A private locked thread keeps a modal system call away from the host's
// dispatch loop. Only the dialog class on that thread can receive WM_CLOSE.
// Cancellation can happen before the dialog has even created its HWND.
func desktopDialog(ctx context.Context, r dialogRequest) dialogResult {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	thread := windows.GetCurrentThreadId()
	finished, stopped := make(chan struct{}), make(chan struct{})
	defer func() { close(finished); <-stopped }()
	go func() {
		defer close(stopped)
		select {
		case <-finished:
			return
		case <-ctx.Done():
		}
		ticker := time.NewTicker(50 * time.Millisecond)
		defer ticker.Stop()
		for {
			threadWindows.Call(uintptr(thread), closePanel, 0)
			select {
			case <-finished:
				return
			case <-ticker.C:
			}
		}
	}()
	if err := ctx.Err(); err != nil {
		return dialogResult{err: err}
	}
	if r.message != nil {
		return winAlert(*r.message)
	}
	return winFile(r.file, r.save)
}

func winAlert(m omniwindow.MessageDialogOptions) dialogResult {
	flags := map[string]uint32{"info": windows.MB_ICONINFORMATION, "warning": windows.MB_ICONWARNING, "question": windows.MB_ICONQUESTION, "error": windows.MB_ICONERROR}[m.Kind]
	switch {
	case slices.Equal(m.Buttons, []string{"OK"}):
		flags |= windows.MB_OK
	case slices.Equal(m.Buttons, []string{"OK", "Cancel"}) && m.CancelButton == 1:
		flags |= windows.MB_OKCANCEL
		if m.DefaultButton == 1 {
			flags |= windows.MB_DEFBUTTON2
		}
	default:
		return dialogResult{err: fmt.Errorf("%w: Windows accepts OK or OK and Cancel", ErrUnsupported)}
	}
	body := m.Message
	if m.Detail != "" {
		body += "\r\n\r\n" + m.Detail
	}
	text, err := windows.UTF16PtrFromString(body)
	if err != nil {
		return dialogResult{err: err}
	}
	title, err := windows.UTF16PtrFromString(m.Title)
	if err != nil {
		return dialogResult{err: err}
	}
	res, err := windows.MessageBox(0, text, title, flags)
	if err != nil {
		return dialogResult{err: err}
	}
	if res != 1 && res != 2 {
		return dialogResult{err: errors.New("host: invalid MessageBox return")}
	}
	return dialogResult{message: omniwindow.MessageDialogResult{Response: int(res - 1)}}
}

func winFile(f omniwindow.FileDialogOptions, save bool) dialogResult {
	if f.Directory || f.ButtonLabel != "" {
		return dialogResult{err: ErrUnsupported}
	}
	var filter []uint16
	for _, group := range f.Filters {
		var patterns []string
		for _, ext := range group.Extensions {
			if ext == "*" {
				patterns = append(patterns, "*.*")
			} else {
				patterns = append(patterns, "*."+ext)
			}
		}
		label := group.Name
		if label == "" {
			label = strings.Join(patterns, ", ")
		}
		for _, value := range []string{label, strings.Join(patterns, ";")} {
			part, err := windows.UTF16FromString(value)
			if err != nil {
				return dialogResult{err: err}
			}
			filter = append(filter, part...)
		}
	}
	title, err := windows.UTF16PtrFromString(f.Title)
	if err != nil {
		return dialogResult{err: err}
	}
	buffer := make([]uint16, 65536)
	if f.DefaultPath != "" {
		initial, err := windows.UTF16FromString(f.DefaultPath)
		if err != nil || len(initial) > len(buffer) {
			return dialogResult{err: errors.New("host: invalid default path")}
		}
		copy(buffer, initial)
	}
	const (
		overwritePrompt = 0x2
		hideReadOnly    = 0x4
		noChangeDir     = 0x8
		allowMulti      = 0x200
		pathMustExist   = 0x800
		fileMustExist   = 0x1000
		explorer        = 0x80000
		noRecent        = 0x2000000
	)
	panel := filePanel{title: title, file: &buffer[0], fileSize: uint32(len(buffer)), flags: hideReadOnly | noChangeDir | pathMustExist | explorer | noRecent}
	panel.size = uint32(unsafe.Sizeof(panel))
	if len(filter) > 0 {
		filter = append(filter, 0)
		panel.filter = &filter[0]
		panel.index = 1
	}
	show := openFilePanel
	if save {
		show = saveFilePanel
		panel.flags |= overwritePrompt
	} else {
		panel.flags |= fileMustExist
	}
	if f.Multiple {
		panel.flags |= allowMulti
	}
	ok, _, _ := show.Call(uintptr(unsafe.Pointer(&panel)))
	if ok == 0 {
		status, _, _ := panelError.Call()
		if status != 0 {
			return dialogResult{err: fmt.Errorf("host: common file panel error %#x", status)}
		}
		return dialogResult{file: omniwindow.FileDialogResult{Canceled: true}}
	}
	first := windows.UTF16ToString(buffer)
	if !filepath.IsAbs(first) {
		return dialogResult{err: errors.New("host: invalid Windows selection")}
	}
	paths := []string{first}
	if f.Multiple && int(panel.offset) > slices.Index(buffer, uint16(0)) {
		paths = nil
		for part := buffer[panel.offset:]; len(part) > 0 && part[0] != 0; {
			n := slices.Index(part, uint16(0))
			if n <= 0 {
				return dialogResult{err: errors.New("host: invalid Windows multiple selection")}
			}
			paths = append(paths, filepath.Join(first, windows.UTF16ToString(part[:n])))
			part = part[n+1:]
		}
		if len(paths) == 0 {
			return dialogResult{err: errors.New("host: empty Windows selection")}
		}
	}
	return dialogResult{file: omniwindow.FileDialogResult{Paths: paths}}
}
