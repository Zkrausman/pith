package rewrite

import (
	"strings"
	"testing"
)

func TestInsertions(t *testing.T) {
	for in, want := range map[string]string{
		"git status":                      "pith exec -- git status",
		"echo 'git() { :; }'; git status": "echo 'git() { :; }'; pith exec -- git status",
		"cd repo && GOTOOLCHAIN=go1.26.1 go test -race ./... && git status -sb": "cd repo && GOTOOLCHAIN=go1.26.1 pith exec -- go test -race ./... && git status -sb",
		"go build ./...; git -C repo status --short || git status":              "go build ./...; git -C repo status --short || pith exec -- git status",
		"git status;\tgit diff ||  go vet ./... 2>&1":                           "pith exec -- git status;\tpith exec -- git diff ||  pith exec -- go vet ./... 2>&1",
		"rg -n 'error|WireDecimal' -g '*.go' pkg/ && cat 'a b' # x":             "pith exec -- rg -n 'error|WireDecimal' -g '*.go' pkg/ && pith exec -- cat 'a b' # x",
		"git diff | grep -n 'TODO'":                                             "git diff | pith exec -- grep -n 'TODO'",
		"git diff | grep -c '^+'; npm run test:unit":                            "git diff | grep -c '^+'; pith exec -- npm run test:unit",
		"git switch dev && git -C dir status; git reset --hard":                 "git switch dev && pith exec -- git -C dir status; git reset --hard",
		"echo 'héllo'\n  cat src.go > out; git log -p":                          "echo 'héllo'\n  cat src.go > out; pith exec -- git log -p",
		"A=1 B='x y' go test -run '^TestA$' -p 2 -count=1 ./...":                "A=1 B='x y' pith exec -- go test -run '^TestA$' -p 2 -count=1 ./...",
	} {
		p := Bash(in, "pith")
		if p.Command != want {
			t.Errorf("%q => %q, want %q", in, p.Command, want)
		}
		if got := Bash(p.Command, "pith"); len(got.Segments) != 0 {
			t.Errorf("not idempotent: %q", got.Command)
		}
	}
}

func TestPreserveShellFunctions(t *testing.T) {
	for _, cmd := range []string{
		`git() { printf 'custom status\n'; }; git status`,
		`function go { return 2; }; go test ./...`,
		`if true; then cat() { echo custom; }; fi; cat sample.txt`,
		`git diff && { function rg() { :; }; }; cat sample.txt | rg pattern`,
	} {
		if p := Bash(cmd, "pith"); p.Command != cmd || len(p.Segments) != 0 || p.SingleOutput {
			t.Errorf("expected unchanged script %q, got %+v", cmd, p)
		}
	}
}

func TestRefuse(t *testing.T) {
	for _, cmd := range []string{
		"go build", "go build ./...", "go build -v ./...", "git status -s", "git status -sb", "git -C repo status -bs", "git status --short", "git status --branch --short",
		"rm -rf /", "chmod 777 x", "mv a b", "cp a b", "dd if=a of=b", "chown user file", "kill 123", "pkill x", "sudo git status",
		"git push --force origin main", "git reset --hard HEAD~1", "git clean -fdx", "git checkout src", "git stash", "git switch dev", "git worktree list --porcelain", "git rev-parse HEAD", "git branch name", "git branch -D old", "git branch -m a b", "git branch --list --delete a",
		"git status --porcelain=v2", "git status --porc", "git status -sbz", "git diff --output=patch", "git log --format=%H", "git diff --name-only", "git show --raw", "git status --porce'la'in",
		"git diff > out.patch", "cat a >> out", "git show &> x", "go test 2> log", "git diff | grep -c '^+'", "rg x | cat -", "cat a | rg x | wc -l",
		"git diff | head -10", "git status &", "echo $(git status)", "(git log)", "cat <(rm file)", "git $action", "$exe status", "git diff \"$flags\"", "cat x && '", "cat - <<< 'text'",
		"sed -n '10,20p' file.go", "git -C repo show 'HEAD:file.go' | sed -n '10,20p'",
		"python3 -m pytest", "node app.js", "bash -c 'git status'", "sh -c 'git status'", "npm install", "npm run compile", "npx playwright install", "npx vitest --update", "go list -json", "go test -json ./...", "go test -c", "go build -o out", "gh pr view --json title", "gh run view --web",
		"find . -delete", "find . -exec rm {} +", "find . -fprint file", "tree -o output", "rg --pre cat text", "rg --json key", "grep -Z x", "golangci-lint run --fix", "go test -exec sh", "PITH_RAW=1 git diff", "cat ~/.pith/tee/1700000000000-0123abcd.log",
		"go test --coverprofile=out", "go test -test.cpuprofile=cpu", "go vet -vettool=some-tool",
		"gotestsum --raw-command -- sh -c x", "gotestsum --post-run-command xyz", "pytest --basetemp .",
		"vitest --reporter json", "npx playwright test --update-snapshots", "go test -o result.test",
		"FOO=$(echo bar) git status", `FOO="$(echo bar)" git status`, "GIT_EXTERNAL_DIFF=helper git diff",
		"GOFLAGS=-json go test", "go test -test.gocoverdir=out", "cat ./custom/1788805123123-9ca18f23.log source.go",
		"git diff --word-d=porcelain", "git log --out=file", "rg --pre=filter pattern",
	} {
		if p := Bash(cmd, "pith"); len(p.Segments) != 0 || p.Command != cmd {
			t.Errorf("rewrote %s", p.Command)
		}
	}
}

func TestRetiredListings(t *testing.T) {
	for cmd, label := range map[string]string{
		"gh pr view 42":                          "gh pr view",
		"gh pr view 42 --json title --jq .title": "gh pr view",
		"gh run view 9":                          "gh run view",
		"gh pr list":                             "gh pr list",
		"du -sh .":                               "du",
		"git branch -avv":                        "git branch",
		"git -C repo branch --list":              "git branch",
	} {
		if family := Family(strings.Fields(cmd)); family != "" || !KnownFamily(label) {
			t.Errorf("%s: active %q, historical label known %v", cmd, family, KnownFamily(label))
		}
		if p := Bash(cmd, "pith"); len(p.Segments) != 0 || p.Command != cmd {
			t.Errorf("rewrote %s", p.Command)
		}
	}
}

func TestFamilies(t *testing.T) {
	for _, cmd := range []string{"go test -race ./...", "go vet ./...", "gotestsum -- ./...", "golangci-lint run ./...", "npm test", "npm run test:unit", "npx vitest run", "npx playwright test", "playwright test --project=chromium", "vitest run", "pytest -q", "rg -n -i -C 2 -g '*.go' -t go 'x|y' .", "grep -in foo ./foo", "cat go.sum", "find . -type f", "tree .", "git status", "git diff --stat", "git show HEAD", "git -C repo show HEAD:ledger.go", "git log -10", "gh pr checks", "gh pr checks 42 --json name --jq .name", "rg -C10 -g'*.go' error pkg/", "pytest -c pytest.ini"} {
		p := Bash(cmd, "a b'c")
		if p.Command != "'a b'\"'\"'c' exec -- "+cmd || !p.SingleOutput {
			t.Errorf("missed %s => %+v", cmd, p)
		}
	}
}
