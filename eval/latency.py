#!/usr/bin/env python3
"""Whole-process PreToolUse latency. No daemon, warm-up or sample exclusions."""

import hashlib
import json
import math
import os
import subprocess
import tempfile
import time
from pathlib import Path

binary = Path(os.environ.get("PITH_EVAL_BINARY", Path(__file__).resolve().parents[1] / "pith")).resolve()
cases = [
    "git status -sb",
    "cd repo && GOTOOLCHAIN=local go test -race ./... && git status -sb",
    "rg -n 'error|WireDecimal' pkg/ && go vet ./...",
    "git status; git diff",
    "cat README.md || grep -n 'fallback' docs.md",
]
samples = []
with tempfile.TemporaryDirectory(prefix="pith-cold-") as tmp:
    env = {
        "HOME": tmp,
        "PATH": os.environ["PATH"],
        "PITH_STORAGE_PATH": tmp + "/storage",
        "PITH_TEE_DIR": tmp + "/tee",
        "LANG": "C.UTF-8",
    }
    for i in range(500):
        command = cases[i % len(cases)]
        payload = json.dumps(
            {
                "hook_event_name": "PreToolUse",
                "tool_name": "Bash",
                "tool_input": {"command": command, "workdir": tmp},
            }
        ).encode()
        start = time.perf_counter_ns()
        p = subprocess.run(
            [binary, "hook", "codex"], input=payload, cwd=tmp, env=env, capture_output=True, check=True
        )
        samples.append((time.perf_counter_ns() - start) / 1_000_000)
        updated = json.loads(p.stdout)["hookSpecificOutput"]["updatedInput"]["command"]
        if " exec -- " not in updated or p.stderr:
            raise SystemExit("unexpected rewrite")
    if list(Path(tmp).iterdir()):
        raise SystemExit("hook wrote to isolated storage")
samples.sort()
latency = {
    "n": len(samples),
    "logical_cpus": len(os.sched_getaffinity(0)) if hasattr(os, "sched_getaffinity") else os.cpu_count(),
    "binary_sha256": hashlib.sha256(binary.read_bytes()).hexdigest(),
}
for q in (50, 95, 99, 100):
    latency[f"p{q}_ms"] = round(samples[math.ceil(q / 100 * len(samples)) - 1], 4)
print(json.dumps(latency))
result = Path(os.environ.get("PITH_EVAL_RESULTS", Path(__file__).with_name("results-summary.json")))
doc = json.loads(result.read_text()) if result.exists() else {}
doc.pop("gates", None)
doc["latency"] = latency
result.write_text(json.dumps(doc, sort_keys=True, indent=2) + "\n")
if latency["p95_ms"] >= 5:
    raise SystemExit(1)
