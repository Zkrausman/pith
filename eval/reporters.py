"""Structured views of the synthetic runner cases for tools that switch reporters."""

import hashlib
import json
import re
import shutil
import subprocess
from pathlib import Path

from fixtures import BROWSER, FAIL, LINT, VITEST


def rtk_info(root, env):
    path = shutil.which("rtk", path=env["PATH"])
    if not path:
        raise RuntimeError("put RTK on PATH for the optional comparison")
    binary = Path(path).resolve()
    version = subprocess.check_output([binary, "--version"], cwd=root, env=env, text=True).strip()
    if not re.fullmatch(r"rtk \d+\.\d+\.\d+", version):
        raise RuntimeError("expected a stable RTK release")
    return binary, {"rtk_version": version, "rtk_sha256": hashlib.sha256(binary.read_bytes()).hexdigest()}


def go_events(text):
    """Use Go's test2json wire format. Preserve log lines and package names."""
    output = []

    def emit(action, test="", line="", **fields):
        event = {"Action": action, "Package": pkg, **fields}
        if test:
            event["Test"] = test
        if line:
            event["Output"] = line + "\n"
        output.append(json.dumps(event))

    for pkg, elapsed in re.findall(r"^ok\s+(\S+)\s+(\d+\.\d+)s$", text, re.MULTILINE):
        emit("start")
        region = re.search(r"region(\d+)", pkg)[1]
        for i in range(21):
            test = f"TestLedger_{region}/posting_{i:02d}"
            emit("run", test)
            emit("output", test, "=== RUN   " + test)
            emit("output", test, f"--- PASS: {test} (0.00s)")
            emit("pass", test, Elapsed=0.0)
        emit("output", line="PASS")
        emit("output", line=f"ok  \t{pkg}\t{elapsed}s")
        emit("pass", Elapsed=float(elapsed))
    if FAIL in text:
        pkg = "example.test/ledger/codec"
        parent, child = "TestRoundTrip", "TestRoundTrip/negative"
        emit("start")
        for test in (parent, child):
            emit("run", test)
            emit("output", test, "=== RUN   " + test)
        for line in FAIL.splitlines()[2:-2]:
            emit("output", parent if line.startswith("--- FAIL") else child, line)
        for test in (child, parent):
            emit("fail", test, Elapsed=0.01)
        for line in FAIL.splitlines()[-2:]:
            emit("output", line=line)
        emit("fail", Elapsed=0.078)
    return "\n".join(output) + "\n"


def vitest_report(text):
    files = []
    for name, count, ms in re.findall(r"✓ (\S+) \((\d+) tests\) (\d+)ms", text):
        tests = [
            {
                "title": f"field {i}",
                "fullName": f"field {i}",
                "status": "passed",
                "ancestorTitles": [],
                "duration": 1,
                "failureMessages": [],
            }
            for i in range(int(count))
        ]
        files.append(
            {
                "name": name,
                "status": "passed",
                "assertionResults": tests,
                "startTime": 0,
                "endTime": int(ms),
            }
        )
    passed = sum(len(f["assertionResults"]) for f in files)
    failed = int(VITEST in text)
    if failed:
        name, unit, title = VITEST.splitlines()[0].split("FAIL")[1].strip().split(" > ")
        location = VITEST.splitlines()[-2].split()[-1]
        test = {
            "title": title,
            "fullName": f"{unit} {title}",
            "ancestorTitles": [unit],
            "status": "failed",
            "duration": 3,
            "failureMessages": [VITEST.splitlines()[1] + "\n    at " + location],
        }
        files.append(
            {"name": name, "status": "failed", "assertionResults": [test], "startTime": 0, "endTime": 3}
        )
    return {
        "success": not failed,
        "numTotalTestSuites": len(files),
        "numPassedTestSuites": len(files) - failed,
        "numFailedTestSuites": failed,
        "numPendingTestSuites": 0,
        "numTotalTests": passed + failed,
        "numPassedTests": passed,
        "numFailedTests": failed,
        "numPendingTests": 0,
        "numTodoTests": 0,
        "testResults": files,
    }


def playwright_report(text):
    suites = {}
    for line in text.splitlines():
        if "[chromium] › " not in line:
            continue
        location, title = line.split("[chromium] › ")[1].split(" › ", 1)
        name, number, column = location.split(":")
        bad = "1)" in line
        result = {
            "status": "failed" if bad else "passed",
            "duration": 5000 if bad else int(re.search(r"\((\d+)ms\)", title)[1]),
            "errors": [],
            "stdout": [],
            "stderr": [],
            "retry": 0,
        }
        if bad:
            message = "\n".join(s.strip() for s in BROWSER.splitlines()[1:-1])
            result["error"] = {"message": message, "stack": message}
            result["errors"].append(result["error"])
        test = {
            "projectName": "chromium",
            "projectId": "chromium",
            "expectedStatus": "passed",
            "results": [result],
            "status": "unexpected" if bad else "expected",
        }
        spec = {
            "title": re.sub(r" \(\d+ms\)$", "", title),
            "file": name,
            "line": int(number),
            "column": int(column),
            "ok": not bad,
            "tests": [test],
        }
        suites.setdefault(name, {"title": name, "file": name, "specs": []})["specs"].append(spec)
    count = sum(len(s["specs"]) for s in suites.values())
    failed = int(BROWSER in text)
    return {
        "suites": list(suites.values()),
        "errors": [],
        "stats": {
            "expected": count - failed,
            "unexpected": failed,
            "skipped": 0,
            "flaky": 0,
            "duration": 6400 if failed else 3800,
        },
    }


def install_reporters(data):
    """Only explicit format flags select these files. Plain output stays identical."""
    for capture in data.glob("*-go"):
        text = capture.read_text()
        if "ok  \t" not in text or capture.name == "go-vet-go":
            continue
        # Go emits build warnings on stderr even when stdout uses -json.
        warnings = "".join(s + "\n" for s in text.splitlines() if s.startswith("warning:"))
        if warnings:
            capture.with_suffix(".json.stderr").write_text(warnings)
        capture.with_suffix(".json").write_text(go_events(text))

    for ident, runner, reporter, alternate in [
        ("vitest-pass", "vitest", vitest_report, "vitest"),
        ("vitest-fail", "npx", vitest_report, "vitest"),
        ("browser-pass", "playwright", playwright_report, "npx"),
        ("browser-fail", "npx", playwright_report, "npx"),
    ]:
        plain = (data / f"{ident}-{runner}").read_text()
        (data / f"{ident}-{alternate}.json").write_text(json.dumps(reporter(plain)) + "\n")

    name, line, column, message = LINT.split(":", 3)
    issue = {
        "FromLinter": "errcheck",
        "Text": message.strip().removesuffix(" (errcheck)"),
        "SourceLines": ["    close()"],
        "Severity": "",
        "Pos": {"Filename": name, "Line": int(line), "Column": int(column), "Offset": 1504},
    }
    (data / "lint-golangci-lint.version").write_text(
        "golangci-lint has version 2.15.0 built with go1.26.8\n"
    )
    (data / "lint-golangci-lint.json").write_text(json.dumps({"Issues": [issue]}) + "\n")
    (data / "pytest-pytest.short").write_text(
        "tests/test_invoice.py " + "." * 96 + "F [100%]\n"
        "=================================== FAILURES ===================================\n"
        "____________________________ TestInvoice.test_empty ____________________________\n"
        "tests/test_invoice.py:71: in test_empty\n"
        "    assert render([]) == 'empty'\n"
        "E   AssertionError: assert 'none' == 'empty'\n"
        "========================= 1 failed, 96 passed in 2.3s =========================\n"
    )
