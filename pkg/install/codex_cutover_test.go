//go:build linux || darwin

package install

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewedCutover(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home with 'quotes")
	binary := filepath.Join(home, ".pith", "bin", "pith")
	adapter := filepath.Join(home, ".pith", "hooks", "codex", "pre_tool_use_pith.py")
	hooks := filepath.Join(home, ".codex", "hooks.json")
	rules := filepath.Join(home, ".codex", "rules", "default.rules")
	legacy := []byte("legacy executable")
	candidate := []byte("reviewed executable")
	source := fakeExecutable(t, filepath.Join(t.TempDir(), "pith"), candidate)
	fakeExecutable(t, binary, legacy)
	if err := os.MkdirAll(filepath.Dir(rules), 0700); err != nil {
		t.Fatal(err)
	}
	old := quotePOSIX("/usr/bin/python3") + " -I -S " + quotePOSIX(adapter) + " --pith-binary " + quotePOSIX(binary)
	settings := fmt.Sprintf(`{"hooks":{"PreToolUse":[{"matcher":"^Bash$","hooks":[{"type":"command","statusMessage":%q,"command":%s,"timeout":9},{"type":"command","command":"other"}]}],"Stop":[{"hooks":[]}]},"big":9007199254740993}`, codexHookStatusMessage, mustJSONString(t, old))
	if err := os.WriteFile(hooks, []byte(settings), 0600); err != nil {
		t.Fatal(err)
	}
	policy := "# keep\nprefix_rule(pattern=[\"example\"], decision=\"prompt\")\n"
	var lines []string
	for i := range 26 {
		pattern, _ := json.Marshal([]string{"/usr/bin/python3", "-I", "-S", adapter, "--run", "--pith-binary", binary, "--resolved-executable", "/usr/bin/go", "--", "go", "test", fmt.Sprint(i)})
		lines = append(lines, fmt.Sprintf("prefix_rule(pattern=%s, decision=\"allow\")\n", pattern))
	}
	hash := func(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
	install := func() ([]string, error) { return UpgradeCodex(home, source, hash(candidate), hash(legacy)) }
	for _, bad := range []string{strings.Join(lines[:25], ""), strings.Replace(strings.Join(lines, ""), "allow", "forbidden", 1), strings.Join(lines, "") + lines[0]} {
		if err := os.WriteFile(rules, []byte(policy+bad), 0600); err != nil {
			t.Fatal(err)
		}
		if backups, err := install(); err == nil || len(backups) != 0 {
			t.Fatalf("accepted policy drift: %v", err)
		}
		if string(mustRead(t, rules)) != policy+bad || string(mustRead(t, hooks)) != settings || !bytes.Equal(mustRead(t, binary), legacy) {
			t.Fatal("preflight changed a live fixture")
		}
	}
	oldPolicy := policy + strings.Join(lines, "")
	if err := os.WriteFile(rules, []byte(oldPolicy), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := UpgradeCodex(home, source, "bad hash", hash(legacy)); err == nil {
		t.Fatal("accepted unmeasured artifact")
	}
	backups, err := install()
	if err != nil || len(backups) != 3 {
		t.Fatal(backups, err)
	}
	for i, data := range [][]byte{legacy, []byte(settings), []byte(oldPolicy)} {
		if !bytes.Equal(mustRead(t, backups[i]), data) {
			t.Fatal("bad backup", i)
		}
	}
	if !bytes.Equal(mustRead(t, binary), candidate) {
		t.Fatal("executable not installed")
	}
	expected := policy + fmt.Sprintf("prefix_rule(pattern=[%q, \"exec\"], decision=\"allow\")\n", binary)
	if string(mustRead(t, rules)) != expected {
		t.Fatal("unrelated rules changed")
	}
	var parsed struct {
		Hooks struct {
			PreToolUse []struct {
				Hooks []struct {
					Command string
					Timeout int
				}
			}
			Stop []json.RawMessage
		}
		Big int64
	}
	if err := json.Unmarshal(mustRead(t, hooks), &parsed); err != nil {
		t.Fatal(err)
	}
	handlers := parsed.Hooks.PreToolUse[0].Hooks
	if handlers[0].Command != quotePOSIX(binary)+" hook codex" || handlers[0].Timeout != 9 || handlers[1].Command != "other" || len(parsed.Hooks.Stop) != 1 || parsed.Big != 9007199254740993 {
		t.Fatal("changed user settings")
	}
	if again, err := install(); err != nil || len(again) != 0 {
		t.Fatal("not idempotent", again, err)
	}
	// Replacing the binary must leave even the inode, timestamps and exact
	// whitespace of the trusted settings untouched.
	v4 := candidate
	candidate = []byte("another validated v4 binary")
	if err := os.WriteFile(source, candidate, 0755); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		policy, strings.Replace(expected, "prefix_rule(pattern=[\"", "# prefix_rule(pattern=[\"", 2),
		expected + expected, expected + adapter, strings.Replace(expected, "allow", "prompt", 1),
		expected + fmt.Sprintf("prefix_rule(pattern=[%q], decision=\"allow\")\n", binary),
	} {
		if err := os.WriteFile(rules, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if backups, err := install(); err == nil || len(backups) != 0 || !bytes.Equal(mustRead(t, binary), v4) {
			t.Fatal("accepted drift in v4 policy", backups, err)
		}
	}
	if err := os.WriteFile(rules, []byte(expected), 0600); err != nil {
		t.Fatal(err)
	}
	native := string(mustRead(t, hooks))
	for _, bad := range []string{
		strings.Replace(native, "^Bash$", ".*", 1), strings.Replace(native, " hook codex", " hook other", 1), settings,
	} {
		if err := os.WriteFile(hooks, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if backups, err := install(); err == nil || len(backups) != 0 || !bytes.Equal(mustRead(t, binary), v4) {
			t.Fatal("accepted drift in v4 hooks", backups, err)
		}
	}
	trusted := strings.Replace(native, "{", "{ \n  \"trusted_hash\":\"synthetic\",", 1) + "\n"
	if err := os.WriteFile(hooks, []byte(trusted), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{rules, hooks} {
		before, err := captureFile(path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			ok, err := sameFileSnapshot(path, before)
			after, statErr := os.Stat(path)
			if err != nil || !ok || statErr != nil || !after.ModTime().Equal(before.info.ModTime()) {
				t.Error("v4 update touched configuration", err, statErr)
			}
		}()
	}
	if backups, err := UpgradeCodex(home, source, hash(v4), hash(legacy)); err == nil || len(backups) != 0 {
		t.Fatal("accepted stale receipt")
	}
	backups, err = install()
	if err != nil || len(backups) != 1 || !bytes.Equal(mustRead(t, backups[0]), v4) || !bytes.Equal(mustRead(t, binary), candidate) {
		t.Fatal("binary-only upgrade", backups, err)
	}
	if again, err := install(); err != nil || len(again) != 0 {
		t.Fatal("v4 refresh not idempotent", again, err)
	}
}
