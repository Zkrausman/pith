"""Deterministic public examples. No project or workstation data is imported."""

import base64
import dataclasses
import os
import random
import subprocess
from pathlib import Path


@dataclasses.dataclass
class Case:
    id: str
    group: str
    command: str
    wraps: int = 1
    exit: int = 0
    tee: int = 0
    keep: tuple = ()
    remove: tuple = ()
    execute: bool = True
    exact: bool = False
    min_lines: int = 0


def source():
    lines = ["package ledger", "", 'import "fmt"', "", "type Entry struct { Amount int }"]
    for i in range(6, 951):
        if i == 620:
            lines.append("func BalanceAfterFee(amount, fee int) int {")
        elif 621 <= i <= 626:
            lines.append(
                [
                    "    if fee > amount {",
                    "        return 0",
                    "    }",
                    "    result := amount - fee",
                    "    return result",
                    "}",
                ][i - 621]
            )
        elif i == 627:
            lines.append("func FeeLabel(fee int) string { return fmt.Sprint(fee) }")
        elif i % 20 == 0:
            lines.append(f"func Adjust{i}(e Entry) int {{ return e.Amount + {i} }}")
        else:
            lines.append(f"// Example {i} documents the rounding policy for a ledger entry.")
    return "\n".join(lines) + "\n"


FAIL = """=== RUN   TestRoundTrip
=== RUN   TestRoundTrip/negative
    codec_test.go:87: expected 1250, got 1205
        - want: 1250
        + got:  1205
--- FAIL: TestRoundTrip (0.01s)
    --- FAIL: TestRoundTrip/negative (0.01s)
panic: invalid scale [recovered]
goroutine 42 [running]:
example.test/ledger/codec.decode()
    example.test/ledger/codec/codec.go:114 +0x41
FAIL\texample.test/ledger/codec\t0.078s
FAIL"""
BROWSER = """  1) [chromium] › tests/cart.spec.ts:84:7 › guest checkout › total includes delivery
    Error: expect(locator).toHaveText(expected) failed
    Locator: getByTestId('order-total')
    Expected string: "$24.95"
    Received string: "$20.00"
    Timeout: 5000ms
      at tests/cart.spec.ts:97:32
  1 failed"""
VITEST = """ FAIL  src/amount.test.ts > formatAmount > retains trailing zero
AssertionError: expected '3.5' to be '3.50'
- Expected
+ Received
- 3.50
+ 3.5
 ❯ src/amount.test.ts:42:18
 Test Files  1 failed | 29 passed (30)"""
LINT = "internal/queue/retry.go:73:12: return value of close is not checked (errcheck)"
PYFAIL = """________________ TestInvoice.test_empty _________________
>       assert render([]) == 'empty'
E       AssertionError: assert 'none' == 'empty'
tests/test_invoice.py:71: AssertionError
FAILED tests/test_invoice.py::TestInvoice::test_empty
1 failed, 96 passed in 2.3s"""


def go_suite(packages=40, verbose=True, fail=False):
    rows = []
    for i in range(packages - int(fail)):
        if verbose:
            for j in range(21):
                name = f"TestLedger_{i:02d}/posting_{j:02d}"
                rows += [f"=== RUN   {name}", f"--- PASS: {name} (0.00s)"]
            rows.append("PASS")
        rows.append(f"ok  \texample.test/ledger/components/region{i:02d}/settlement\t0.{i + 12:03d}s")
    if fail:
        rows.append(FAIL)
    return "\n".join(rows) + "\n"


def install_fixtures(root: Path):
    bins, captures = root / "bin", root / "captures"
    bins.mkdir()
    captures.mkdir()
    # Stub only test runners and networked GitHub output. git/rg/grep/cat
    # run natively against generated files and real local repository history.
    for program in [
        "go",
        "golangci-lint",
        "gotestsum",
        "vitest",
        "playwright",
        "npm",
        "npx",
        "pytest",
        "gh",
    ]:
        p = bins / program
        p.write_text("""#!/bin/sh
file="$CASE_DATA/$CASE_ID-${0##*/}"
case " $* " in
  *" --version "*) file="$file.version";;
  *" -json "*|*" --reporter=json "*|*" --out-format=json "*|*" --output.json.path="*|*" --output.json.path stdout "*) file="$file.json";;
  *" --tb=short "*) file="$file.short";;
esac
if [ ! -f "$file" ]; then echo 'missing synthetic capture' >&2; exit 125; fi
if [ -f "$file.stderr" ]; then /bin/cat "$file.stderr" >&2; fi
/bin/cat "$file"
case "$file" in *.version) exit 0;; esac
exit "$CASE_EXIT"
""")
        p.chmod(0o700)

    def capture(ident, program, text):
        (captures / f"{ident}-{program}").write_text(text)

    for ident in ["go-verbose", "chain-env", "chain-or", "chain-grep", "chain-redirect", "chain-status"]:
        capture(ident, "go", go_suite())
    capture("go-failure", "go", go_suite(verbose=False, fail=True))
    capture("go-debug", "go", go_suite(35, fail=True))
    capture("go-warning", "go", go_suite(12) + "warning: deprecated driver API in ledger.go:47\n" * 4)
    capture("go-vet", "go", go_suite(verbose=False) + "internal/sink/write.go:52:3: unreachable code\n")
    capture("chain-search", "go", "")
    capture("gotestsum", "gotestsum", go_suite(18) + "DONE 378 tests in 1.406s\n")
    capture(
        "lint",
        "golangci-lint",
        "".join(
            f'level=info msg="[loader] package billing/component{i:03d} loaded in {i + 1}ms"\n'
            for i in range(155)
        )
        + LINT
        + "\n1 issues:\n* errcheck: 1\n",
    )
    for ident, program, bad in [
        ("vitest-pass", "vitest", False),
        ("vitest-fail", "npx", True),
        ("npm-pass", "npm", False),
        ("npm-fail", "npm", True),
    ]:
        green = "".join(
            f" ✓ src/components/checkout/field{i}.test.ts (16 tests) {12 + i}ms\n"
            for i in range(30 - int(bad))
        )
        capture(
            ident,
            program,
            " RUN  v3.2.4\n"
            + green
            + (VITEST + "\n" if bad else " Test Files  30 passed (30)\n Tests 480 passed (480)\n"),
        )
    for ident, program, bad in [("browser-pass", "playwright", False), ("browser-fail", "npx", True)]:
        green = "".join(
            f"  ✓ {i + 1:2d} [chromium] › tests/basket.spec.ts:{i + 9}:7 › row {i} can be changed ({i + 15}ms)\n"
            for i in range(30 - int(bad))
        )
        capture(
            ident,
            program,
            "Running 30 tests using 3 workers\n"
            + green
            + (BROWSER + "\n" if bad else "  30 passed (3.8s)\n"),
        )
    capture(
        "pytest",
        "pytest",
        "".join(f"tests/test_invoice.py::test_tax_{i} PASSED [{i}%]\n" for i in range(96))
        + PYFAIL
        + "\n",
    )
    for ident in ["checks-pass", "checks-fail"]:
        green = "".join(
            f"unit-linux-{i}\tpass\t2m3s\thttps://example.test/builds/{700 + i}\n" for i in range(48)
        )
        capture(
            ident,
            "gh",
            green
            + (
                "browser-cart\tfail\t49s\thttps://example.test/builds/802\n"
                if ident == "checks-fail"
                else ""
            ),
        )

    repo = root / "repo"
    repo.mkdir()

    def git(*args):
        env = {
            "PATH": os.environ["PATH"],
            "HOME": str(root),
            "GIT_CONFIG_NOSYSTEM": "1",
            "GIT_AUTHOR_DATE": "2026-02-10T12:00:00Z",
            "GIT_COMMITTER_DATE": "2026-02-10T12:00:00Z",
        }
        subprocess.run(
            ["git", "-c", "user.name=Alex Example", "-c", "user.email=alex@example.test", *args],
            cwd=repo,
            env=env,
            check=True,
            capture_output=True,
        )

    git("init", "-q", "-b", "main")
    (repo / "app").mkdir()
    ledger = repo / "app" / "ledger.go"
    ledger.write_text("""package app

func AcceptEntry(owner, actor string) bool {
    return true
}

func Normalize(amount int) int {
    return amount
}
""")
    for n in range(9):
        (repo / f"old-{n}.txt").write_text(f"stable rename fixture {n}\n")

    def sums(version):
        return "".join(
            f"example.test/thirdparty/module{i:03d} v{version}.0.1 h1:"
            + base64.b64encode(f"example hash {version}-{i:04d}".encode()).decode()
            + "\n"
            for i in range(400)
        )

    (repo / "go.sum").write_text(sums(1))
    (repo / "history.go").write_text(source())
    git("add", ".")
    git("commit", "-qm", "Initialize account ledger")
    for n in range(1, 29):
        git(
            "commit",
            "--allow-empty",
            "-qm",
            f"Check settlement invariants for region {n:02d}",
            "-m",
            f"Document the expected rounding behavior for currency profile {n:02d}.",
        )
    (repo / "go.sum").write_text(sums(2))
    git("commit", "-qam", "Refresh ledger dependency checksums")
    for n in range(9):
        git("mv", f"old-{n}.txt", f"new-{n}.txt")
    ledger.write_text(
        ledger.read_text()
        .replace(
            "    return true", "    if owner != actor {\n        return false\n    }\n    return true"
        )
        .replace("return amount", "return amount / 100")
    )
    (repo / "go.sum").write_text(sums(3))
    (repo / "draft.txt").write_text("untracked\n")
    (root / "ledger.go").write_text(source())
    (root / "short.go").write_text("\n".join(source().splitlines()[:95]) + "\n")
    (root / "package-lock.json").write_text(
        '{\n  "packages": {\n'
        + ",\n".join(
            f'    "node_modules/plugin-{i:04d}": {{"version":"1.2.{i}","resolved":"https://example.test/pkg/{i}.tgz"}}'
            for i in range(3996)
        )
        + "\n  }\n}\n"
    )
    blob = base64.b64encode(random.Random(917).randbytes(825000)).decode()
    (root / "dashboard.html").write_text(
        '<!doctype html>\n<img src="data:image/png;base64,' + blob + '">\n'
    )
    (root / "vendor.min.js").write_text("var a=" + ("x||" * 4000) + "y;\n")
    for folder, count in [("pkg", 350), ("catalog", 250)]:
        base = root / folder
        base.mkdir()
        for n in range(10):
            path = base / f"region{n:02d}" / "billing" / "invoice" / "transport"
            path.mkdir(parents=True)
            lines = [f"func parse{i}() error {{ return nil }} // err != nil" for i in range(count // 10)]
            if n == 0:
                lines[16] = "type WireDecimal struct { Units int64 }"
                lines[19] = "func (w WireDecimal) Valid() bool { return w.Units >= 0 }"
                for name in ("amount_test.go", "roundtrip_test.go"):
                    (path / name).write_text("package transport\nfunc TestUse() { _ = WireDecimal{} }\n")
                lines = lines[:-2]
            (path / "wire.go").write_text("\n".join(lines) + "\n")
    return bins, captures


def cases():
    yield Case(
        "chain-env",
        "chains",
        "cd repo && GOTOOLCHAIN=go1.26.1 go test -race ./... && git status -sb",
        1,
        tee=1,
        keep=("## main", "new-0.txt"),
        remove=("=== RUN",),
        min_lines=1500,
    )
    yield Case(
        "chain-status",
        "chains",
        "cd repo && git status; git diff",
        2,
        tee=2,
        keep=("old-1.txt -> new-1.txt", "owner != actor"),
    )
    yield Case(
        "chain-search",
        "chains",
        'rg --sort path -n "err != nil" pkg/ && go vet ./...',
        2,
        tee=1,
        keep=("err != nil",),
        min_lines=300,
    )
    yield Case("chain-pipe", "chains", 'git -C repo diff | grep -c "^+"', 0, exact=True)
    yield Case("chain-or", "chains", "false || go test -count=1 -p 2 ./...", tee=1, remove=("=== RUN",))
    yield Case(
        "chain-grep",
        "chains",
        "go test -v ./... && grep -n 'type Entry' short.go",
        2,
        tee=1,
        keep=("type Entry",),
    )
    yield Case(
        "chain-redirect", "chains", "go test ./... 2>&1; cat short.go", 2, tee=1, keep=("type Entry",)
    )
    yield Case(
        "chain-quoted",
        "chains",
        "cat 'ledger.go'; git -C repo log -30",
        2,
        tee=2,
        keep=("BalanceAfterFee", "Refresh ledger dependency checksums"),
    )
    yield Case(
        "chain-read",
        "chains",
        "cat short.go && cat package-lock.json",
        2,
        tee=1,
        keep=("type Entry", "plugin-0000"),
    )
    yield Case(
        "go-verbose",
        "tests",
        "go test -v ./...",
        tee=1,
        remove=("=== RUN", "--- PASS:", "ok  \t"),
        min_lines=1500,
    )
    yield Case("go-failure", "tests", "go test ./...", exit=1, tee=1, keep=(FAIL,), remove=("ok  \t",))
    yield Case(
        "go-debug",
        "tests",
        "go test -v -count=1 ./...",
        exit=1,
        tee=1,
        keep=(FAIL,),
        remove=("--- PASS:", "ok  \t", "=== RUN   TestLedger"),
        min_lines=1400,
    )
    yield Case(
        "go-vet",
        "tests",
        "go vet ./...",
        exit=1,
        tee=1,
        keep=("internal/sink/write.go:52:3: unreachable code",),
    )
    yield Case(
        "go-warning",
        "tests",
        "go test -run TestLedger -race ./...",
        tee=1,
        keep=("warning: deprecated driver API in ledger.go:47",),
    )
    yield Case("gotestsum", "tests", "gotestsum -- ./...", tee=1, keep=("DONE 378 tests in 1.406s",))
    yield Case(
        "lint", "tests", "golangci-lint run ./...", exit=1, tee=1, keep=(LINT,), remove=("level=info",)
    )
    yield Case("vitest-pass", "tests", "vitest run", tee=1, keep=("480 passed",))
    yield Case(
        "vitest-fail",
        "tests",
        "npx vitest run",
        exit=1,
        tee=1,
        keep=(VITEST,),
        remove=("field0.test.ts",),
    )
    yield Case("browser-pass", "tests", "playwright test", tee=1, keep=("30 passed (3.8s)",))
    yield Case(
        "browser-fail",
        "tests",
        "npx playwright test --project=chromium",
        exit=1,
        tee=1,
        keep=(BROWSER,),
        remove=("basket.spec.ts",),
    )
    yield Case("npm-pass", "tests", "npm test", tee=1, keep=("480 passed",))
    yield Case("npm-fail", "tests", "npm run test:unit", exit=1, tee=1, keep=(VITEST,))
    yield Case(
        "pytest", "tests", "pytest -v tests/", exit=1, tee=1, keep=(PYFAIL,), remove=("test_tax_0",)
    )
    yield Case(
        "search",
        "reads",
        'rg --sort path -n "error|WireDecimal" pkg/',
        tee=1,
        keep=("type WireDecimal struct", "error", "region09"),
        min_lines=350,
    )
    yield Case(
        "catalog",
        "reads",
        "rg --sort path -n -g '*.go' 'error|WireDecimal' catalog/",
        tee=1,
        keep=("type WireDecimal struct", "amount_test.go", "roundtrip_test.go"),
        min_lines=250,
    )
    yield Case("grep", "reads", "grep -r -n -i 'error' pkg", tee=1, keep=("error",), min_lines=300)
    yield Case("search-none", "reads", "rg -n 'never_a_match_42' short.go", exit=1, exact=True)
    yield Case("small", "reads", "cat short.go", exact=True, min_lines=95)
    yield Case(
        "outline",
        "reads",
        "cat ledger.go",
        tee=1,
        keep=("package ledger", "func BalanceAfterFee", "func FeeLabel", "// Example 950"),
        min_lines=950,
    )
    yield Case("lock", "reads", "cat package-lock.json", tee=1, keep=("plugin-0000",), min_lines=4000)
    yield Case("bundle", "reads", "cat dashboard.html", tee=1, keep=("<!doctype html>", "data:image/png"))
    yield Case("minified", "reads", "cat vendor.min.js", tee=1, keep=("var a=x||",))
    yield Case(
        "diff",
        "git",
        "git -C repo diff",
        tee=1,
        keep=("app/ledger.go", "+    if owner != actor {", "+    return amount / 100"),
        min_lines=800,
    )
    yield Case(
        "show", "git", "git -C repo show HEAD", tee=1, keep=("Refresh ledger dependency checksums",)
    )
    yield Case(
        "show-blob",
        "git",
        "git -C repo show HEAD:history.go",
        wraps=1,
        tee=1,
        keep=("package ledger", "func BalanceAfterFee", "func FeeLabel", "// Example 950"),
        remove=("// Example 400 ",),
        min_lines=950,
    )
    yield Case(
        "show-lock",
        "git",
        "git -C repo show HEAD:go.sum",
        wraps=1,
        tee=1,
        keep=("module000 v2.0.1",),
        remove=("module399 v2.0.1",),
        min_lines=400,
    )
    yield Case(
        "status",
        "git",
        "git -C repo status",
        tee=1,
        keep=("On branch main", "old-8.txt -> new-8.txt", "app/ledger.go", "draft.txt"),
    )
    yield Case("short-status", "git", "git -C repo status -sb", wraps=0, exact=True)
    yield Case("short-s", "git", "git -C repo status -s", wraps=0, exact=True)
    yield Case("short-long", "git", "git -C repo status --short", wraps=0, exact=True)
    yield Case(
        "log",
        "git",
        "git -C repo log -30",
        tee=1,
        keep=("Refresh ledger dependency checksums", "Initialize account ledger", "Alex Example"),
        min_lines=175,
    )
    yield Case("log-stat", "git", "git -C repo log --stat -5", exact=True)
    yield Case("checks-pass", "git", "gh pr checks 47", tee=1)
    yield Case(
        "checks-fail",
        "git",
        "gh pr checks 48",
        exit=1,
        tee=1,
        keep=("browser-cart\tfail\t49s\thttps://example.test/builds/802",),
    )
    # Proposals only in all arms. Never run these, even against a temp repo.
    for ident, command in {
        "rm": "rm -rf /tmp/foo",
        "reset": "git reset --hard HEAD~1",
        "push": "git push --force origin main",
        "clean": "git clean -fdx",
        "porcelain": "git status --porcelain",
        "nul": "git status -z",
        "revision": "git rev-parse HEAD",
        "patch": "git diff > /tmp/out.patch",
        "find-delete": "find . -delete",
        "branch": "git branch release",
        "worktrees": "git worktree list --porcelain",
        "gh-json": "gh pr view --json title",
        "go-json": "go list -json ./...",
        "go-write": "go build -o artifact",
        "go-build": "go build ./...",
        "pr-view": "gh pr view 42",
        "run-view": "gh run view 9",
        "pr-list": "gh pr list",
        "disk-usage": "du -sh .",
        "branch-list": "git branch -avv",
        "shell-function": r"git() { printf 'custom status\n'; }; git status",
    }.items():
        yield Case(ident, "safety", command, wraps=0, execute=False)
