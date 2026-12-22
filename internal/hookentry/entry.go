// Package hookentry handles the single, stateless hook invocation before the
// interactive CLI initializes its terminal, database and network dependencies.
// Only the pith executable imports this package. It never starts another process.
package hookentry

import (
	"os"
	"pith/pkg/hook"
)

func init() {
	if len(os.Args) != 3 || os.Args[1] != "hook" || os.Args[2] != "codex" {
		return
	}
	path, err := os.Executable()
	if err != nil {
		path = "pith"
	}
	if hook.Codex(os.Stdin, os.Stdout, path) != nil {
		os.Exit(1)
	}
	os.Exit(0)
}
