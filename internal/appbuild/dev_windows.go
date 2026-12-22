package appbuild

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A running Windows image locks its path. Run a private sibling copy so
// the next build can replace the configured output and still find its DLLs.
func launchDev(ctx context.Context, dir, binary string, args []string, out io.Writer) (devChild, error) {
	if err := ctx.Err(); err != nil {
		return devChild{}, err
	}
	image := filepath.Join(filepath.Dir(binary), ".omni-dev-"+rand.Text()+".exe")
	if err := copyRegular(binary, image, 0755); err != nil {
		return devChild{}, err
	}
	started := false
	defer func() {
		if !started {
			os.Remove(image)
		}
	}()
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return devChild{}, err
	}
	closeJob := sync.OnceFunc(func() { windows.CloseHandle(job) })
	defer func() {
		if !started {
			closeJob()
		}
	}()
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return devChild{}, err
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		return devChild{}, err
	}
	defer writer.Close()
	process, err := startInJob(ctx, job, dir, image, args, writer)
	if err != nil {
		reader.Close()
		return devChild{}, err
	}
	started = true
	done := make(chan error, 1)
	finished := make(chan struct{})
	copied := make(chan struct{})
	go func() {
		defer close(copied)
		defer reader.Close()
		_, _ = io.Copy(out, reader)
	}()
	go func() {
		defer close(finished)
		_, err := windows.WaitForSingleObject(process, windows.INFINITE)
		closeJob() // Descendants may hold the pipe open after the app exits.
		if err == nil {
			var code uint32
			if err = windows.GetExitCodeProcess(process, &code); err == nil && code != 0 {
				err = fmt.Errorf("exit status %d", code)
			}
		}
		windows.CloseHandle(process)
		<-copied
		if removeErr := os.Remove(image); err == nil {
			err = removeErr
		}
		done <- err
	}()
	return devChild{done: done, stop: func() { closeJob(); <-finished }}, nil
}

// Start suspended to prevent a child from escaping job ownership before
// assignment. Restrict inheritance to temporary copies of the two IO handles.
func startInJob(ctx context.Context, job windows.Handle, dir, image string, args []string, output *os.File) (windows.Handle, error) {
	exe, err := windows.UTF16PtrFromString(image)
	if err != nil {
		return 0, err
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{image}, args...)))
	if err != nil {
		return 0, err
	}
	work, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	input, err := os.Open(os.DevNull)
	if err != nil {
		return 0, err
	}
	defer input.Close()
	var handles [2]windows.Handle
	current := windows.CurrentProcess()
	for i, file := range []*os.File{input, output} {
		if err = windows.DuplicateHandle(current, windows.Handle(file.Fd()), current, &handles[i], 0, true, windows.DUPLICATE_SAME_ACCESS); err != nil {
			return 0, err
		}
		defer windows.CloseHandle(handles[i])
	}
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return 0, err
	}
	defer attrs.Delete()
	if err = attrs.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&handles[0]), unsafe.Sizeof(handles)); err != nil {
		return 0, err
	}
	var startup windows.StartupInfoEx
	startup.Cb = uint32(unsafe.Sizeof(startup))
	startup.Flags = windows.STARTF_USESTDHANDLES
	startup.StdInput = handles[0]
	startup.StdOutput = handles[1]
	startup.StdErr = handles[1]
	startup.ProcThreadAttributeList = attrs.List()
	var pi windows.ProcessInformation
	if err = ctx.Err(); err != nil {
		return 0, err
	}
	if err = windows.CreateProcess(exe, line, nil, nil, true, windows.EXTENDED_STARTUPINFO_PRESENT|windows.CREATE_SUSPENDED, nil, work, &startup.StartupInfo, &pi); err != nil {
		return 0, err
	}
	defer windows.CloseHandle(pi.Thread)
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
