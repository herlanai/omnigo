//go:build amd64 || arm64

package terminal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Only the waiter closes HPCON, serializing the transition with Resize.
// Close may independently break blocked reads and writes on the host pipes.
type conPTY struct {
	mu            sync.Mutex
	console       windows.Handle
	input, output *os.File
	closeJob      func()
	closePipes    sync.Once
	closed        atomic.Bool
	done          chan struct{}
	err           error
}

func start(ctx context.Context, o Options) (backend, error) {
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	for _, name := range []string{"CreatePseudoConsole", "ResizePseudoConsole", "ClosePseudoConsole"} {
		if err := kernel.NewProc(name).Find(); err != nil {
			return nil, fmt.Errorf("%w: %s missing", ErrUnsupported, name)
		}
	}

	// ConPTY requires synchronous handles. The console receives the read
	// end of its input and write end of its output, both non-inheritable.
	var inR, inW, outR, outW windows.Handle
	if err := windows.CreatePipe(&inR, &inW, nil, 0); err != nil {
		return nil, err
	}
	defer windows.CloseHandle(inR)
	if err := windows.CreatePipe(&outR, &outW, nil, 0); err != nil {
		windows.CloseHandle(inW)
		return nil, err
	}
	defer windows.CloseHandle(outW)
	p := &conPTY{input: os.NewFile(uintptr(inW), "conpty-input"), output: os.NewFile(uintptr(outR), "conpty-output"), done: make(chan struct{})}
	started := false
	defer func() {
		if !started {
			p.output.Close()
			p.input.Close()
			if p.console != 0 {
				windows.ClosePseudoConsole(p.console)
			}
		}
	}()
	size := windows.Coord{X: int16(o.Columns), Y: int16(o.Rows)}
	if err := windows.CreatePseudoConsole(size, inR, outW, 0, &p.console); err != nil {
		return nil, err
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	p.closeJob = sync.OnceFunc(func() { windows.CloseHandle(job) })
	defer func() {
		if !started {
			p.closeJob()
		}
	}()
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return nil, err
	}
	child, err := startConsoleProcess(ctx, o, p.console, job, kernel)
	if err != nil {
		return nil, err
	}
	started = true
	stop := context.AfterFunc(ctx, func() { _ = p.Close() })
	go func() {
		defer stop()
		defer close(p.done)
		_, p.err = windows.WaitForSingleObject(child, windows.INFINITE)
		if p.err == nil {
			var code uint32
			if p.err = windows.GetExitCodeProcess(child, &code); p.err == nil && code != 0 {
				p.err = fmt.Errorf("terminal: exit status %d", code)
			}
		}
		windows.CloseHandle(child)
		if ctx.Err() != nil {
			p.err = ctx.Err()
		}
		p.closeJob()
		p.mu.Lock()
		h := p.console
		p.console = 0
		p.mu.Unlock()
		// On older Windows versions this call can wait for the final output
		// to drain. Leave the reader usable and keep cancellation active.
		windows.ClosePseudoConsole(h)
	}()
	return p, nil
}

func startConsoleProcess(ctx context.Context, o Options, console, job windows.Handle, kernel *windows.LazyDLL) (windows.Handle, error) {
	path := o.Command
	if !filepath.IsAbs(path) && filepath.Base(path) != path {
		path = filepath.Join(o.Dir, path)
		var err error
		if path, err = filepath.Abs(path); err != nil {
			return 0, err
		}
	}
	cmd := exec.Command(path, o.Args...)
	if cmd.Err != nil {
		return 0, cmd.Err
	}
	app, err := windows.UTF16PtrFromString(cmd.Path)
	if err != nil {
		return 0, err
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(cmd.Args))
	if err != nil {
		return 0, err
	}
	var dir *uint16
	if o.Dir != "" {
		dir, err = windows.UTF16PtrFromString(o.Dir)
		if err != nil {
			return 0, err
		}
	}
	var env []uint16
	if len(o.Env) > 0 {
		for _, v := range o.Env {
			if strings.IndexByte(v, '=') <= 0 || strings.IndexByte(v, 0) >= 0 {
				return 0, errors.New("terminal: invalid environment entry")
			}
		}
		cmd.Env = append(os.Environ(), o.Env...)
		entries := cmd.Environ() // Match os/exec case-insensitive overrides.
		slices.SortFunc(entries, func(a, b string) int { return strings.Compare(strings.ToUpper(a), strings.ToUpper(b)) })
		for _, v := range entries {
			part, err := windows.UTF16FromString(v)
			if err != nil {
				return 0, err
			}
			env = append(env, part...)
		}
		env = append(env, 0)
	}
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return 0, err
	}
	defer attrs.Delete()
	// This attribute expects the opaque handle itself as lpValue, unlike
	// ordinary attributes that take the address of a Go variable.
	update := kernel.NewProc("UpdateProcThreadAttribute")
	ok, _, err := update.Call(uintptr(unsafe.Pointer(attrs.List())), 0, windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, uintptr(console), unsafe.Sizeof(console), 0, 0)
	if ok == 0 {
		return 0, err
	}
	var startup windows.StartupInfoEx
	// A GUI launcher or a test harness may have redirected standard handles.
	// Pass an explicitly empty set so the console supplies the child's handles.
	startup.Flags = windows.STARTF_USESTDHANDLES
	startup.Cb = uint32(unsafe.Sizeof(startup))
	startup.ProcThreadAttributeList = attrs.List()
	flags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_UNICODE_ENVIRONMENT | windows.CREATE_SUSPENDED)
	var pi windows.ProcessInformation
	if err = ctx.Err(); err != nil {
		return 0, err
	}
	if err = windows.CreateProcess(app, line, nil, nil, false, flags, unsafe.SliceData(env), dir, &startup.StartupInfo, &pi); err != nil {
		return 0, err
	}
	defer windows.CloseHandle(pi.Thread)
	// Attach before allowing any user code or descendants to run.
	if err = windows.AssignProcessToJobObject(job, pi.Process); err == nil {
		if err = ctx.Err(); err == nil {
			_, err = windows.ResumeThread(pi.Thread)
		}
	}
	if err != nil {
		windows.TerminateProcess(pi.Process, 1)
		windows.WaitForSingleObject(pi.Process, windows.INFINITE)
		windows.CloseHandle(pi.Process)
		return 0, err
	}
	return pi.Process, nil
}

func (p *conPTY) Read(b []byte) (int, error)  { return p.output.Read(b) }
func (p *conPTY) Write(b []byte) (int, error) { return p.input.Write(b) }
func (p *conPTY) Wait() error                 { <-p.done; return p.err }
func (p *conPTY) Resize(columns, rows int) error {
	if !validSize(columns, rows) {
		return errors.New("terminal: invalid size")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.console == 0 || p.closed.Load() {
		return os.ErrClosed
	}
	return windows.ResizePseudoConsole(p.console, windows.Coord{X: int16(columns), Y: int16(rows)})
}
func (p *conPTY) Close() error {
	var err error
	p.closePipes.Do(func() {
		p.closed.Store(true)
		p.closeJob()
		// Older conhost versions flush terminal escape sequences as they
		// exit. Closing the last reader before that flush can block
		// ClosePseudoConsole indefinitely. Drain even if the caller has
		// stopped reading. The normal Wait path preserves output until Close.
		err = p.input.Close()
		select {
		case <-p.done:
			err = errors.Join(err, p.output.Close())
		default:
			go func() {
				_, _ = io.Copy(io.Discard, p.output)
				_ = p.output.Close()
			}()
		}
	})
	return err
}
