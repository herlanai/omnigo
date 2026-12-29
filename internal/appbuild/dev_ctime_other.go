//go:build !darwin && !linux

package appbuild

import "io/fs"

// File identity, size and modification time are the portable checks.
func sameChangeTime(a, b fs.FileInfo) bool { return true }
