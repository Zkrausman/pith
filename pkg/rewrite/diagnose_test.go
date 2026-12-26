package rewrite

import "testing"

func TestOfflineDiagnosis(t *testing.T) {
	for cmd, reason := range map[string]string{
		"git diff > patch":              "redirection",
		"cat < input":                   "redirection",
		"git status --short":            "unlisted_flag",
		"git -C demo log --oneline":     "unlisted_flag",
		"gh pr checks --json name":      "unlisted_flag",
		"rg --json pattern .":           "unlisted_flag",
		"go test -json":                 "unlisted_flag",
		"env FOO=1 go test":             "preamble",
		"GOFLAGS=-json go test":         "preamble",
		"set -euo pipefail; git status": "preamble",
		"git() { echo x; }; git status": "preamble",
		"sudo -n git diff":              "preamble",
		"timeout 3 go test":             "preamble",
		"/usr/local/bin/rg q":           "preamble",
		"git diff | head -100":          "pipeline",
		"printf x | rg x":               "pipeline",
		"git diff | grep x":             "pipeline",
		"cat src/*.go":                  "expansion_or_glob",
		"git diff \"$path\"":            "expansion_or_glob",
		"cat $(printf demo)":            "expansion_or_glob",
		"git status && git diff":        "multi_segment_mixed",
		"echo hello; go test -v ./...":  "multi_segment_mixed",
		"git status || printf ok":       "multi_segment_mixed",
	} {
		d := Diagnose(cmd, "pith")
		if d.Blocker != reason || d.Family != "" || d.Argv != nil {
			t.Errorf("%s: %+v", cmd, d)
		}
	}
	for cmd, family := range map[string]string{
		"git -C dir rev-parse HEAD": "git rev-parse", "git fetch origin": "git fetch",
		"go build ./...": "go build", "cargo test -v": "cargo test", "docker logs private": "docker logs",
		"gh pr list --json number": "gh pr list", "gh pr view 42": "gh pr view", "gh run view 9": "gh run view",
		"git -C demo branch -avv": "git branch", "du -sh .": "du",
		"npm run private": "npm run", "ls -lah demo": "ls", "python3 private.py": "python",
		"/private/location/hidden-tool --value confidential": "other", "jq . /private/file": "jq",
		"sed -n '1p' demo": "sed", "cd demo && kubectl get pods": "kubectl get",
		"echo 'git status'": "echo", "printf foo; ls": "shell script",
	} {
		d := Diagnose(cmd, "pith")
		if d.Family != family || d.Blocker != "" || d.Argv != nil {
			t.Errorf("%s: %+v", cmd, d)
		}
	}
	for _, cmd := range []string{"pith exec -- git diff", "rtk git status", "cat ~/.pith/tee/1700000000000-0123abcd.log", "git diff '"} {
		d := Diagnose(cmd, "pith")
		if d.Family != "" || d.Blocker != "" || d.Argv != nil {
			t.Errorf("included %s", cmd)
		}
	}
	for _, cmd := range []string{"cd demo && git status", "go test ./... 2>&1", "cat 'literal *'", "FOO=x rg pattern .", "npx vitest run"} {
		d := Diagnose(cmd, "pith")
		if d.Family == "" || d.Blocker != "" || d.Argv == nil || !KnownFamily(d.Family) {
			t.Errorf("%s: %+v", cmd, d)
		}
	}
}
