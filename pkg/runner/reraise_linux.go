package runner

import (
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// signal.Reset alone leaves Go runtime handlers for SIGPIPE and diagnostic
// signals. Restore SIG_DFL at the kernel and deliver to this thread before
// returning to Go. A zero action has no handler, flags, restorer or mask.
func reraise(sig syscall.Signal) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var action [32]uintptr
	if sig != syscall.SIGKILL {
		_, _, _ = unix.RawSyscall6(unix.SYS_RT_SIGACTION, uintptr(sig), uintptr(unsafe.Pointer(&action[0])), 0, 8, 0, 0)
	}
	var mask unix.Sigset_t
	_ = unix.PthreadSigmask(unix.SIG_SETMASK, &mask, nil)
	_ = unix.Tgkill(unix.Getpid(), unix.Gettid(), sig)
}
