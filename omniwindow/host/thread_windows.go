//go:build windows && (amd64 || arm64)

package host

import "golang.org/x/sys/windows"

func softwareThreadID() uint64 { return uint64(windows.GetCurrentThreadId()) }
