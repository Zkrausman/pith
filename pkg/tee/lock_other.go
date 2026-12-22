//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly

package tee

import "os"

// Fall back to native output on platforms without verified private storage.
func lock(*os.File) error    { return os.ErrPermission }
func owned(os.FileInfo) bool { return false }
