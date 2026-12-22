package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestNativeEntrypoint(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "pith")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("pure Go build failed: %v %s", err, out)
	}
	t.Setenv("HOME", dir)
	t.Setenv("PITH_STORAGE_PATH", filepath.Join(dir, "storage"))
	t.Setenv("PITH_TEE_DIR", filepath.Join(dir, "tee"))
	t.Setenv("PITH_RAW", "")
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	args := []string{"exec", "--", "go", "test", "-run", "Test A|B", "./..."}
	native := filepath.Join(dir, "go")
	script := func(s string) {
		t.Helper()
		if err := os.WriteFile(native, []byte("#!/bin/sh\n"+s+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	line := "cd . && GOMAXPROCS=2 go test -run 'Test A|B' ./... 2>&1"
	diagnostic, err := exec.Command(bin, "rewrite", "--", line).Output()
	if err != nil || string(diagnostic) != "cd . && GOMAXPROCS=2 "+bin+" exec -- go test -run 'Test A|B' ./... 2>&1\n" {
		t.Fatalf("rewrite stdout %q %v", diagnostic, err)
	}
	input, _ := json.Marshal(map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": line}})
	cmd := exec.Command(bin, "hook", "codex")
	cmd.Stdin = bytes.NewReader(input)
	output, err := cmd.Output()
	var result struct {
		Hook struct {
			Input struct{ Command string } `json:"updatedInput"`
		} `json:"hookSpecificOutput"`
	}
	if err != nil || json.Unmarshal(output, &result) != nil || result.Hook.Input.Command != strings.TrimSuffix(string(diagnostic), "\n") {
		t.Fatalf("hook %s %v", output, err)
	}
	if _, err := os.Stat(os.Getenv("PITH_STORAGE_PATH")); !os.IsNotExist(err) {
		t.Fatal("hook touched storage")
	}

	script(`printf '%s' "$3"; printf ':stderr' >&2; exit 37`)
	for _, raw := range []string{"", "1"} {
		t.Setenv("PITH_RAW", raw)
		cmd := exec.Command(bin, args...)
		stdout, err := cmd.Output()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 37 {
			t.Fatalf("native status %v", err)
		}
		if raw == "1" {
			if string(stdout) != "Test A|B" || string(exit.Stderr) != ":stderr" {
				t.Fatal("raw stream separation")
			}
		} else if string(stdout) != "Test A|B:stderr" {
			t.Fatalf("combined stream %q", stdout)
		}
	}
	t.Setenv("PITH_RAW", "")
	for name, sig := range map[string]syscall.Signal{"TERM": syscall.SIGTERM, "INT": syscall.SIGINT, "HUP": syscall.SIGHUP, "PIPE": syscall.SIGPIPE, "KILL": syscall.SIGKILL} {
		script("printf 'partial'; kill -" + name + " $$")
		cmd := exec.Command(bin, args...)
		data, err := cmd.Output()
		if err == nil || string(data) != "partial" || cmd.ProcessState.Sys().(syscall.WaitStatus).Signal() != sig {
			t.Errorf("%s: %s %v", name, data, err)
		}
	}
	script(`printf 'ready\n' > "$HOME/ready"; while :; do sleep 0.05; done`)
	cmd = exec.Command(bin, args...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(dir, "ready")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("child failed to start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil || cmd.ProcessState.Sys().(syscall.WaitStatus).Signal() != syscall.SIGTERM {
		t.Fatal("did not forward SIGTERM")
	}
	script(`for i in $(seq 1 80); do printf 'ok  example.test/worker%s  0.002s\n' "$i"; done; printf 'file.go:14:3: broken\n' >&2; exit 12`)
	raw, _ := exec.Command(native).CombinedOutput()
	d := exec.Command(bin, args...)
	data, err := d.Output()
	if err == nil || d.ProcessState.ExitCode() != 12 || !bytes.Contains(data, []byte("file.go:14:3: broken")) {
		t.Fatalf("failed child %v %s", err, data)
	}
	names, _ := filepath.Glob(filepath.Join(dir, "tee", "*.log"))
	if len(names) != 1 {
		t.Fatal("missing recovery", names)
	}
	recovered, err := os.ReadFile(names[0])
	if err != nil || !bytes.Equal(recovered, raw) {
		t.Fatal("recovery differs from native combined output")
	}
	for _, unsafe := range [][]string{{"exec", "--", "git", "reset", "--hard"}, {"exec", "--", "sh", "-c", "exit 0"}, {"exec", "--", "go", "test", "-exec", "sh"}, {"exec", "--", "find", ".", "-delete"}} {
		// A harmless marker program stands in for each forbidden executable.
		if err := os.WriteFile(filepath.Join(dir, unsafe[2]), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
			t.Fatal(err)
		}
		c := exec.Command(bin, unsafe...)
		if err := c.Run(); err == nil || c.ProcessState.ExitCode() != 126 {
			t.Fatal("accepted forbidden argv", unsafe)
		}
	}
}
