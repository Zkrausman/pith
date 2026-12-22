//go:build unix && !linux

package runner

import (
	"os"
	"syscall"
	"time"
)

func reraise(sig syscall.Signal) {
	if syscall.Kill(os.Getpid(), sig) == nil {
		time.Sleep(100 * time.Millisecond)
	}
}
