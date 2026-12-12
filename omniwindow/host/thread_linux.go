//go:build linux && !android && (amd64 || arm64)

package host

import "golang.org/x/sys/unix"

func softwareThreadID() uint64 { return uint64(unix.Gettid()) }
