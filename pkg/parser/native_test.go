package parser

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func requireNative(t *testing.T, got string, facts ...string) {
	t.Helper()
	for _, s := range facts {
		if !strings.Contains(got, s) {
			t.Errorf("missing %q from %.200s", s, got)
		}
	}
}

func TestNativeTestsAndWarnings(t *testing.T) {
	noisy := strings.Repeat("=== RUN   TestGreen\n=== PAUSE TestGreen\n=== CONT  TestGreen\n--- PASS: TestGreen (0.01s)\nPASS\nok  example.test/internal/worker  0.024s\n", 40)
	success := noisy + "?   example.test/data  [no test files]\n"
	for i := range 20 {
		success += strings.Repeat(fmt.Sprintf("warning: obsolete option %d\n", i), 2)
	}
	p := Native{Argv: []string{"go", "test", "-race", "-p", "2", "./..."}}
	got := p.Parse(success)
	requireNative(t, got, "40 pkgs passed", "40 tests passed", "1 skipped")
	if strings.Count(got, "warning:") != 15 || strings.Contains(got, "=== RUN") {
		t.Fatalf("unexpected summary %q", got)
	}
	failure := "=== RUN   TestBroken\n    worker_test.go:88: expected 7, got 9\n--- FAIL: TestBroken (0.04s)\n    --- FAIL: TestBroken/sub (0.00s)\n        - want: 7\n        + got: 9\npanic: invalid\n\ngoroutine 4 [running]:\nexample.test/worker()\n\tworker.go:123 +0x50\nFAIL\texample.test/store\t0.412s\nFAIL\n"
	p.Exit = 1
	if diff := p.Parse(noisy + failure); diff != failure {
		t.Fatalf("changed trace: %q", diff)
	}
	for _, argv := range [][]string{{"npx", "vitest", "run"}, {"playwright", "test"}, {"npm", "run", "test:unit"}, {"pytest", "-v"}} {
		p.Argv = argv
		assertion := " FAIL  ./cart.spec.ts\n\x1b[31mExpected: 15\x1b[0m\nReceived: 12\nat cart.spec.ts:27:15\n"
		if got := p.Parse(strings.Repeat(" ✓ src/tests/total.spec.ts (15 tests) 12ms\n", 30) + assertion); got != assertion {
			t.Fatal(argv, got)
		}
	}
}

func TestNativeCatBoundaries(t *testing.T) {
	for _, file := range []string{"source.go", "go.sum", "yarn.lock", "pnpm-lock.yaml", "app.min.css", "x.min.js", "package-lock.json"} {
		p := Native{Argv: []string{"cat", file}}
		small := strings.Repeat(strings.Repeat("é", 500)+"\n", 200)
		if p.Parse(small) != small {
			t.Fatal("changed normal read", file)
		}
		if file != "source.go" {
			got := p.Parse(strings.Repeat("entry\n", 201))
			if strings.Count(got, "entry\n") != 25 {
				t.Fatal("lockfile preview", file, got)
			}
		}
	}
	p := Native{Argv: []string{"cat", "source.go"}}
	long := "header\n" + strings.Repeat("界", 2001) + "\nend\n"
	got := p.Parse(long)
	if !utf8.ValidString(got) || utf8.RuneCountInString(strings.Split(got, "\n")[2]) != 180 {
		t.Fatal("unicode clipping failed")
	}
	var lines []string
	for i := 1; i <= 201; i++ {
		lines = append(lines, fmt.Sprintf("data %d", i))
	}
	for i, word := range []string{"func read()", "type Value struct{}", "class Window", "export const scale", "def lookup():", "# Heading", "## Subheading"} {
		lines[70+i] = word
	}
	got = p.Parse(strings.Join(lines, "\n"))
	requireNative(t, got, "1: data 1\n", "70: data 70\n", "71: func read()", "72: type Value", "73: class Window", "74: export const", "75: def lookup", "76: # Heading", "77: ## Subheading", "162: data 162\n", "201: data 201\n", "sed -n 'START,ENDp' 'source.go'")
	if strings.Contains(got, "161: data") {
		t.Fatal("middle not elided")
	}
	if got := p.Parse("a\x00b\n" + long); got != "a\x00b\n"+long {
		t.Fatal("binary input modified")
	}
}

func TestNativeGitShowBlob(t *testing.T) {
	src := strings.Repeat("// first\n", 110) + "func Middle() {}\n" + strings.Repeat("// last\n", 110)
	for _, tc := range []struct {
		argv []string
		hint string
	}{
		{[]string{"git", "show", "HEAD:main.go"}, "git show 'HEAD:main.go'"},
		{[]string{"git", "--no-pager", "-C", "repo", "--no-optional-locks", "show", "v1:src/main.go"},
			"git --no-pager -C repo --no-optional-locks show 'v1:src/main.go'"},
		{[]string{"git", "-C", "my repo", "-C", "sub", "show", "HEAD~1:dir/it's $one:two.go"},
			`git -C 'my repo' -C sub show "HEAD~1:dir/it's \$one:two.go"`},
	} {
		p := Native{Argv: tc.argv}
		got := p.Parse(src)
		if p.Name() != "outline" || strings.Contains(got, "110: // first") {
			t.Fatalf("wrong source selection for %q: %s", tc.argv, p.Name())
		}
		requireNative(t, got, "111: func Middle()", "[pith: inspect with "+tc.hint+" | sed -n 'START,ENDp']")
		p.Exit = 128
		if p.Parse(src) != src {
			t.Fatal("changed failed git show output")
		}
	}
	for _, path := range []string{"go.sum", "package-lock.json", "sub/poetry.lock", "client.min.js", "app.min.css"} {
		p := Native{Argv: []string{"git", "-C", "repo", "show", "HEAD:" + path}}
		got := p.Parse(strings.Repeat("entry\n", 201))
		if !strings.HasPrefix(got, "[pith: lockfile/bundle,") || strings.Count(got, "entry\n") != 25 {
			t.Errorf("bundle guard missed %s", path)
		}
	}
}

func TestNativeGitShowNonBlob(t *testing.T) {
	raw := strings.Repeat("unchanged\n", 300)
	for _, args := range [][]string{
		{"HEAD"}, {"HEAD:"}, {":1:main.go"}, {":main.go"}, {"HEAD:one", "HEAD:two"},
		{"HEAD", "--", "dir:main.go"}, {"--", "HEAD:main.go"}, {"--grep=word:word"},
	} {
		p := Native{Argv: append([]string{"git", "show"}, args...)}
		if p.Name() != "diff" || p.Parse(raw) != raw {
			t.Errorf("expected diff for %q", p.Argv)
		}
	}
}

func TestNativeSearchBoundaries(t *testing.T) {
	p := Native{Argv: []string{"rg", "-n", "error"}}
	var b strings.Builder
	for i := 1; i <= 100; i++ {
		fmt.Fprintf(&b, "src/component/ledger.go:%d:error failure fatal\n", i)
	}
	got := p.Parse(b.String())
	requireNative(t, got, "ledger.go (100 matches):", "100:error failure fatal")
	b.WriteString("src/next.go:1:another error\n")
	got = p.Parse(b.String())
	requireNative(t, got, "60:error failure fatal", "41 more matches", "ledger.go (40 matches)", "src/next.go (1 matches)")
	if strings.Contains(got, "61:error") {
		t.Fatal("more than top 60 hits")
	}
	got = p.Parse("src/a.go-2-before\nsrc/a.go:3:failure\nsrc/a.go-4-after\n")
	requireNative(t, got, "src/a.go (1 matches):\n2-before\n3:failure\n4-after\n")
	got = p.Parse("generated.js:1:" + strings.Repeat("x", 2000))
	if strings.Contains(got, strings.Repeat("x", 181)) {
		t.Fatal("minified hit not clipped")
	}
	p.Exit = 2
	if p.Parse(b.String()) != b.String() {
		t.Fatal("search failure changed")
	}
}

func TestNativeDiffBudgets(t *testing.T) {
	var b strings.Builder
	for _, name := range []string{"package-lock.json", "lib/a.go", "lib/b.go", "lib/c.go"} {
		fmt.Fprintf(&b, "diff --git a/%s b/%s\nindex 0123..feed 100644\n--- a/%s\n+++ b/%s\n@@ -1,75 +1,75 @@\n", name, name, name, name)
		for i := range 75 {
			fmt.Fprintf(&b, "-old %s %d\n+new %s %d\n", name, i, name, i)
		}
	}
	raw := b.String()
	for _, argv := range [][]string{{"git", "diff"}, {"git", "show", "HEAD"}, {"git", "show", "HEAD:go.sum"}, {"git", "log", "-p"}} {
		got := (Native{Argv: argv}).Parse(raw)
		requireNative(t, got, "elided lockfile/bundle diff for package-lock.json: +75/-75 lines", "lib/a.go +75/-75", "lib/b.go +75/-75", "lib/c.go +75/-75", "-old lib/a.go 0", "+new lib/a.go 74", "remaining changed files/hunks", "lib/b.go (1 hunks)", "lib/c.go (1 hunks)")
		if strings.Contains(got, "index 0123") || strings.Contains(got, "new package-lock") || strings.Contains(got, "+new lib/c.go") {
			t.Fatal("unexpected hunk")
		}
		if n := strings.Count(got, "\n+") + strings.Count(got, "\n-") + strings.Count(got, "\n@@ "); n != 220 {
			t.Fatalf("kept %d lines", n)
		}
	}
	data := "diff --git a/index.html b/index.html\n@@ -1 +1 @@\n-data\n+data:image/png;base64,x\n@@ -8 +8 @@\n-before\n+after\n"
	requireNative(t, (Native{Argv: []string{"git", "diff"}}).Parse(data), "elided lockfile/bundle diff for index.html: +1/-1 lines", "+after")
}

func TestNativeStatusLog(t *testing.T) {
	raw := "On branch main\nChanges to be committed:\n  (use \"git restore\" to unstage)\n\trenamed:   old.go -> new.go\nChanges not staged for commit:\n\tmodified:  cli.go\nUntracked files:\n\t(use \"git fake\")\n"
	got := (Native{Argv: []string{"git", "status"}}).Parse(raw)
	requireNative(t, got, "On branch main", "Staged:", "old.go -> new.go", "Modified:", "cli.go", "Untracked:", "(use \"git fake\")")
	if strings.Contains(got, "to unstage") {
		t.Fatal("boilerplate retained")
	}
	log := "commit 1234567890123456789012345678901234567890\nAuthor: Alex Example <alex@example.test>\nDate:   2026-01-12\n\n    First subject\n"
	got = (Native{Argv: []string{"git", "log"}}).Parse(log)
	if got != "12345678 | 2026-01-12 | Alex Example | First subject\n" {
		t.Fatal(got)
	}
	if (Native{Argv: []string{"git", "log", "--stat"}}).Parse(log) != log {
		t.Fatal("stat changed")
	}
}

func TestNativeSpecRowsAreNotTestCounts(t *testing.T) {
	raw := strings.Repeat(" ✓ src/ledger.test.ts (16 tests) 12ms\n", 30) + " Test Files  30 passed (30)\n Tests 480 passed (480)\n"
	for _, argv := range [][]string{{"vitest", "run"}, {"npm", "test"}, {"npx", "vitest", "run"}} {
		got := (Native{Argv: argv}).Parse(raw)
		requireNative(t, got, "Test Files  30 passed (30)", "Tests 480 passed (480)")
		if strings.Contains(got, "30 tests passed") || strings.Contains(got, "ledger.test.ts") {
			t.Fatalf("miscounted files as tests: %q", got)
		}
	}
}

func TestNativeAmbiguousOutput(t *testing.T) {
	read := Native{Argv: []string{"cat", "captures/1741350044000-89abcdef.log"}}
	text := strings.Repeat("retrying batch\n", 500)
	if read.Parse(text) != text {
		t.Fatal("condensed the recovery file again")
	}
	goTest := Native{Argv: []string{"go", "test", "-v", "-count=2"}, Exit: 1}
	trace := "=== RUN   TestRepeat\n    case_test.go:21: got\n        ok  wrong.package  0.046s\n        PASS\n        ✓ selected\n        ...\n--- FAIL: TestRepeat (0.21s)\nFAIL\texample.test/amount\t1.230s\n"
	output := goTest.Parse(trace + "=== RUN   TestRepeat\n--- PASS: TestRepeat (0.10s)\nPASS\nok  example.test/names  0.123s\n")
	requireNative(t, output, trace)
	if strings.Contains(output, "--- PASS: TestRepeat") {
		t.Fatal("did not remove green progress")
	}
	patch := Native{Argv: []string{"git", "log", "-p"}}
	commit := func(digit, msg string) string {
		return "commit " + strings.Repeat(digit, 40) + "\nAuthor: Alex Example\nDate:   2026-01-12\n\n    " + msg + "\n\n"
	}
	raw := commit("1", "Refresh lockfile") + "diff --git a/go.sum b/go.sum\n@@ -1 +1 @@\n-old\n+new\n" +
		commit("2", "Check balance") + "diff --git a/app.go b/app.go\n@@ -1 +1 @@\n-before\n+after\n" +
		commit("3", "Empty checkpoint")
	requireNative(t, patch.Parse(raw), "Refresh lockfile", "go.sum: +1/-1 lines", "Check balance", "+after", "Empty checkpoint")
}
