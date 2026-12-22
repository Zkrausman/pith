package install

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// UpgradeCodex is only invoked by the reviewable cutover tool. Unlike a fresh
// install it must recognize exactly one existing managed Bash handler and the
// exact v3 or v4 rule shape. Unexpected configuration is left for manual review.
func UpgradeCodex(home, source, digest, legacyDigest string) (backups []string, resultErr error) {
	if !filepath.IsAbs(home) || !filepath.IsAbs(source) {
		return nil, errors.New("absolute cutover paths required")
	}
	bin := filepath.Join(home, ".pith", "bin", "pith")
	adapter := filepath.Join(home, ".pith", "hooks", "codex", "pre_tool_use_pith.py")
	settings := filepath.Join(home, ".codex", "hooks.json")
	rules := filepath.Join(home, ".codex", "rules", "default.rules")
	artifact, err := captureFile(source)
	if err != nil || !artifact.exists || artifact.info.Mode().Perm()&0111 == 0 || fmt.Sprintf("%x", sha256.Sum256(artifact.data)) != digest {
		return nil, errors.New("candidate is not the executable that passed validation")
	}
	lock, err := acquireCodexHookLock(settings + ".pith.lock")
	if err != nil {
		return nil, err
	}
	defer func() { resultErr = errors.Join(resultErr, lock.release()) }()
	previous, err := captureFile(bin)
	if err != nil || !previous.exists || previous.info.Mode().Perm()&0111 == 0 {
		return nil, errors.New("missing or unsafe installed binary")
	}
	policy, err := captureFile(rules)
	if err != nil || !policy.exists {
		return nil, errors.New("missing or unsafe default rules")
	}
	root, oldJSON, err := readCodexHookConfig(settings)
	if err != nil || !oldJSON.exists {
		return nil, errors.New("missing or malformed hooks file")
	}
	command := quotePOSIX(bin) + " hook codex"
	var config struct {
		Hooks struct {
			PreToolUse []struct {
				Matcher string
				Hooks   []struct{ Type, Command, StatusMessage string }
			}
		}
	}
	if err := json.Unmarshal(oldJSON.data, &config); err != nil {
		return nil, err
	}
	managed := 0
	var current string
	for _, g := range config.Hooks.PreToolUse {
		for _, h := range g.Hooks {
			if h.StatusMessage != codexHookStatusMessage && !strings.Contains(h.Command, quotePOSIX(adapter)) && !strings.Contains(h.Command, quotePOSIX(bin)) && !strings.Contains(h.Command, bin) && !strings.Contains(h.Command, adapter) {
				continue
			}
			if h.StatusMessage != codexHookStatusMessage || h.Type != "command" || g.Matcher != "^Bash$" || !isManagedCodexCommand(h.Command, adapter, bin) {
				return nil, errors.New("unrecognized Pith handler, refusing to change hooks")
			}
			managed++
			current = h.Command
		}
	}
	if managed != 1 {
		return nil, fmt.Errorf("expected one managed Bash hook, found %d", managed)
	}
	targetRule := fmt.Sprintf(`prefix_rule(pattern=[%q, "exec"], decision="allow")`, bin)
	legacy := fmt.Sprintf("%x", sha256.Sum256(previous.data)) == legacyDigest
	if current == command {
		if legacy || !validNativeRules(policy.data, bin, adapter, targetRule) {
			return nil, errors.New("unexpected installed version or partial v4 configuration")
		}
		if bytes.Equal(previous.data, artifact.data) {
			return nil, nil
		}
		// Codex pins the handler's trusted_hash. Keep both configuration files
		// outside the write set, even for a semantically identical JSON update.
		return applyFileTransactionWithHook([]desiredFile{
			{path: bin, data: artifact.data, mode: 0755, snapshot: &previous},
		}, func(string) error {
			for path, snapshot := range map[string]fileSnapshot{settings: oldJSON, rules: policy} {
				if ok, err := sameFileSnapshot(path, snapshot); err != nil || !ok {
					return errors.New("Codex configuration changed during binary update")
				}
			}
			return nil
		})
	}
	if !legacy {
		return nil, errors.New("unexpected installed version or partial cutover")
	}
	suffix := " -I -S " + quotePOSIX(adapter) + " --pith-binary " + quotePOSIX(bin)
	interpreter, ok := unquotePOSIX(strings.TrimSuffix(current, suffix))
	if !ok || !filepath.IsAbs(interpreter) || !strings.HasPrefix(filepath.Base(interpreter), "python3") {
		return nil, errors.New("unexpected legacy interpreter")
	}
	nextRules, err := replaceLegacyRules(policy.data, interpreter, adapter, bin, targetRule)
	if err != nil {
		return nil, err
	}
	nextJSON, err := withCodexPreToolUseHook(root, command, adapter, bin)
	if err != nil {
		return nil, err
	}
	return applyFileTransaction([]desiredFile{
		{path: bin, data: artifact.data, mode: 0755, snapshot: &previous},
		{path: settings, data: nextJSON, mode: oldJSON.info.Mode().Perm(), snapshot: &oldJSON},
		{path: rules, data: nextRules, mode: policy.info.Mode().Perm(), snapshot: &policy},
	})
}

func validNativeRules(data []byte, bin, adapter, target string) bool {
	found := false
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.Contains(line, adapter) {
			return false
		}
		if strings.TrimSpace(line) == target {
			if found {
				return false
			}
			found = true
		} else if strings.Contains(line, bin) {
			return false
		}
	}
	return found
}

func replaceLegacyRules(data []byte, interpreter, adapter, bin, target string) ([]byte, error) {
	var out strings.Builder
	count := 0
	for line := range strings.SplitAfterSeq(string(data), "\n") {
		if !strings.Contains(line, adapter) {
			if strings.Contains(line, bin) && strings.Contains(line, `"exec"`) {
				return nil, errors.New("existing exec rule requires review")
			}
			out.WriteString(line)
			continue
		}
		const prefix = "prefix_rule(pattern="
		const suffix = `, decision="allow")`
		body := strings.TrimSpace(line)
		var argv []string
		if !strings.HasPrefix(body, prefix) || !strings.HasSuffix(body, suffix) ||
			json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimPrefix(body, prefix), suffix)), &argv) != nil ||
			len(argv) < 11 || argv[0] != interpreter || argv[1] != "-I" || argv[2] != "-S" || argv[3] != adapter ||
			argv[4] != "--run" || argv[5] != "--pith-binary" || argv[6] != bin || argv[7] != "--resolved-executable" ||
			!filepath.IsAbs(argv[8]) || argv[9] != "--" {
			return nil, errors.New("unrecognized legacy rule, refusing to edit policy")
		}
		count++
		if count == 1 {
			out.WriteString(target + "\n")
		}
	}
	if count != 26 {
		return nil, fmt.Errorf("expected 26 managed legacy allow rules, found %d", count)
	}
	return []byte(out.String()), nil
}
