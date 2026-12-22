//go:build !unix

package runner

import (
	"os"
	"os/exec"
)

func direct(cmd *exec.Cmd) int {
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil && cmd.ProcessState == nil {
		return commandError(err)
	}
	return cmd.ProcessState.ExitCode()
}
func forward(*os.Process) func()     { return func() {} }
func propagate(*os.ProcessState) int { return 1 }
