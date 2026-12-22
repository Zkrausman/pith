#!/usr/bin/env python3
"""Whole-process PreToolUse latency. No daemon, warm-up or sample exclusions."""

import argparse
import hashlib
import json
import math
import os
import subprocess
import tempfile
import time
from pathlib import Path

from reporters import rtk_info

BINARY = Path(os.environ.get("PITH_EVAL_BINARY", Path(__file__).resolve().parents[1] / "pith")).resolve()
CASES = [
    "git status -sb",
    "cd repo && GOTOOLCHAIN=local go test -race ./... && git status -sb",
    "rg -n 'error|WireDecimal' pkg/ && go vet ./...",
    "git status; git diff",
    "cat README.md || grep -n 'fallback' docs.md",
]


def summarize(samples, binary):
    samples.sort()
    latency = {
        "n": len(samples),
        "logical_cpus": len(os.sched_getaffinity(0))
        if hasattr(os, "sched_getaffinity")
        else os.cpu_count(),
        "binary_sha256": hashlib.sha256(binary.read_bytes()).hexdigest(),
    }
    for q in (50, 95, 99, 100):
        latency[f"p{q}_ms"] = round(samples[math.ceil(q / 100 * len(samples)) - 1], 4)
    return latency


def measure(tmp, compare):
    env = {
        "HOME": tmp,
        "PATH": os.environ["PATH"],
        "PITH_STORAGE_PATH": tmp + "/storage",
        "PITH_TEE_DIR": tmp + "/tee",
        "LANG": "C.UTF-8",
        "RTK_TELEMETRY_DISABLED": "1",
        "DO_NOT_TRACK": "1",
    }
    tools = {"latency": BINARY}
    if compare:
        tools["rtk_latency"], _ = rtk_info(tmp, env)
    samples = {key: [] for key in tools}
    for i in range(500):
        payload = json.dumps(
            {
                "hook_event_name": "PreToolUse",
                "permission_mode": "default",
                "tool_name": "Bash",
                "tool_input": {"command": CASES[i % len(CASES)], "workdir": tmp},
            }
        ).encode()
        # Alternate first position on each paired sample to share scheduling effects.
        for key in reversed(tools) if i % 2 else tools:
            start = time.perf_counter_ns()
            p = subprocess.run(
                [tools[key], "hook", "codex"],
                input=payload,
                cwd=tmp,
                env=env,
                capture_output=True,
                check=True,
            )
            samples[key].append((time.perf_counter_ns() - start) / 1_000_000)
            updated = json.loads(p.stdout)["hookSpecificOutput"]["updatedInput"]["command"]
            marker = " exec -- " if key == "latency" else "rtk "
            if marker not in updated or p.stderr:
                raise SystemExit("unexpected rewrite")
    if list(Path(tmp).iterdir()):
        raise SystemExit("hook wrote to isolated storage")
    return {key: summarize(samples[key], binary) for key, binary in tools.items()}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--rtk", action="store_true", help="interleave matching RTK hook timings")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="pith-cold-") as tmp:
        metrics = measure(tmp, args.rtk)
    print(json.dumps(metrics))
    result = Path(os.environ.get("PITH_EVAL_RESULTS", Path(__file__).with_name("results-summary.json")))
    doc = json.loads(result.read_text()) if result.exists() else {}
    doc.pop("gates", None)
    doc.pop("rtk_latency", None)
    doc.update(metrics)
    result.write_text(json.dumps(doc, sort_keys=True, indent=2) + "\n")
    if metrics["latency"]["p95_ms"] >= 5:
        raise SystemExit(1)


if __name__ == "__main__":
    main()
