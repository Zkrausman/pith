//go:build unix

package runner

import (
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

func direct(cmd *exec.Cmd) int {
	return commandError(syscall.Exec(cmd.Path, cmd.Args, os.Environ()))
}

func forward(p *os.Process) func() {
	sigs := make(chan os.Signal, 8)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	go func() {
		for sig := range sigs {
			_ = p.Signal(sig)
		}
	}()
	return func() { signal.Stop(sigs); close(sigs) }
}

// The parent must see WIFSIGNALED, not an ordinary exit with code 128+signal.
func propagate(state *os.ProcessState) int {
	sig := state.Sys().(syscall.WaitStatus).Signal()
	signal.Reset(sig)
	reraise(sig)
	return 128 + int(sig)
}
