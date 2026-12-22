package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pith/pkg/telemetry"
)

func nativeCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := NewRootCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return buf.String(), err
}

func TestNativeAccountingCLI(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "store")
	t.Setenv("PITH_STORAGE", "")
	t.Setenv("PITH_STORAGE_PATH", dir)
	if err := telemetry.RecordNative([]string{"cat", "SENSITIVE_INPUT"}, telemetry.NativeTotals{Parser: "outline", Reason: "unchanged", RewriteTokens: 8}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"gain"}, {"gain", "--by-harness"}, {"stats"}, {"discover"}} {
		out, err := nativeCLI(t, args...)
		if err != nil {
			t.Fatal(err)
		}
		line := strings.Join(strings.Fields(out), " ")
		if !strings.Contains(line, "cat outline unchanged 1 0 8 -8") || strings.Contains(line, "SENSITIVE") || strings.Contains(line, "No telemetry") || strings.Contains(line, "NaN") || strings.Contains(line, "Inf") {
			t.Errorf("%v: %s", args, line)
		}
		if args[0] != "discover" && (!strings.Contains(line, "Delivered: 8 (includes 8 native rewrite tokens)") || !strings.Contains(line, "Tokens Saved: -8 (n/a)")) {
			t.Error(line)
		}
	}
	if err := telemetry.RecordNative([]string{"cat", "SENSITIVE_INPUT"}, telemetry.NativeTotals{Parser: "outline", Reason: "reduced", InputTokens: 50, OutputTokens: 20, RewriteTokens: 8}); err != nil {
		t.Fatal(err)
	}
	out, err := nativeCLI(t, "gain")
	line := strings.Join(strings.Fields(out), " ")
	if err != nil || !strings.Contains(line, "Tokens Saved: 14 (28.00%)") || !strings.Contains(line, "cat outline unchanged 1 0 8 -8") {
		t.Fatal(line, err)
	}
}

func TestRolloutCLIReadOnly(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PITH_STORAGE", "")
	t.Setenv("PITH_STORAGE_PATH", filepath.Join(home, "store"))
	t.Setenv("PITH_TEE_DIR", filepath.Join(home, "tee"))
	for _, args := range [][]string{{"--days", "1"}, {"--rollouts", "--days", "0"}, {"--rollouts", "--days", "-1"}, {"--rollouts", "--details", "git"}, {"--rollouts", "--limit", "0"}} {
		if _, err := nativeCLI(t, append([]string{"discover"}, args...)...); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	out, err := nativeCLI(t, "discover", "--rollouts", "--days", "7")
	if err != nil || !strings.Contains(out, "calls 0") || strings.Count(out, "(none)") != 3 {
		t.Fatal(out, err)
	}
	if files, err := os.ReadDir(home); err != nil || len(files) > 0 {
		t.Fatal("offline lookup created files", files, err)
	}
	dir := filepath.Join(home, ".codex", "sessions", "example")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	input := `{"type":"response_item","timestamp":"2001-01-01T00:00:00Z","payload":{"type":"function_call","name":"exec_command","call_id":"id","arguments":"{\"cmd\":\"ls confidential\"}"}}
{"type":"response_item","payload":{"type":"function_call_output","call_id":"id","output":"{\"exit_code\":3,\"output\":\"private\"}"}}`
	if err := os.WriteFile(filepath.Join(dir, "rollout-example.jsonl"), []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	out, err = nativeCLI(t, "discover", "--rollouts")
	if err != nil || strings.Contains(out, "confidential") || strings.Contains(out, "private") || !strings.Contains(strings.Join(strings.Fields(out), " "), "ls 1 1 1 1 0") {
		t.Fatal(out, err)
	}
	out, err = nativeCLI(t, "discover", "--rollouts", "--days", "7")
	if err != nil || !strings.Contains(out, "calls 0") {
		t.Fatal(out, err)
	}
	if files, err := os.ReadDir(home); err != nil || len(files) != 1 || files[0].Name() != ".codex" {
		t.Fatal("scanner wrote files", files, err)
	}
}
