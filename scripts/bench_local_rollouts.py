#!/usr/bin/env python3
"""Replay completed captures through the selectors, never a recorded command.

The input reader and Go selector communicate over private pipes. Only fixed
family labels and integer totals leave this process. Run locally, outside CI.
"""

import argparse
import collections
import hashlib
import importlib.util
import json
import os
import shlex
import subprocess
import sys
import tempfile
import time
from pathlib import Path

import tiktoken

ROOT = Path(__file__).resolve().parents[1]
sys.dont_write_bytecode = True


def baseline(adapter, binary, installed, command, output, exit_code):
    # Use the installed hook's literal resolver and selector without running
    # its --run mode. The only child here is the pinned transform-only CLI.
    hook = adapter.rewrite_hook_input(
        {"tool_name": "Bash", "tool_input": {"command": command}}, str(installed)
    )["hookSpecificOutput"]
    updated = hook.get("updatedInput", {}).get("command")
    if not updated:
        return command, output
    raw = output.encode()
    if exit_code != 0 or len(raw) > adapter.CAPTURE_LIMIT:
        return updated, output
    argv = adapter._literal_external_argv(command)
    response = adapter._run_transform(
        str(binary),
        shlex.join(argv),
        raw,
        time.monotonic() + adapter.TRANSFORM_SECONDS,
        argv=argv,
        native_status=exit_code,
    )
    selected = adapter._selected_output(raw, response, argv) if response else None
    return updated, selected[0].decode() if selected else output


def run(args, temp):
    scratch = Path(temp)
    shell_path = os.environ["PATH"]
    # Charge both simulated rewrites at the same installed path. The transform
    # runs only the measured v3.5.1 executable, which can be a rollback copy.
    installed = args.installed if os.access(args.installed, os.X_OK) else args.legacy
    env = {
        "PATH": shell_path,
        "HOME": temp,
        "PITH_STORAGE": temp,
        "PITH_STORAGE_PATH": temp,
        "PITH_TEE_DIR": str(scratch / "tee"),
        "PITH_REPLAY_BINARY": str(installed),
        "NODE_PATH": os.environ.get("NODE_PATH", str(ROOT / "eval" / "node_modules")),
    }
    executable = scratch / "selector"

    def digest(path):
        return hashlib.sha256(path.read_bytes()).hexdigest()

    # Tie the offline selector to the same source tree as the measured binary.
    for target, name in [(".", scratch / "candidate"), ("./internal/replay", executable)]:
        subprocess.run(
            [
                "go",
                "build",
                "-mod=readonly",
                "-buildvcs=false",
                "-trimpath",
                "-ldflags=-s -w",
                "-o",
                name,
                target,
            ],
            cwd=ROOT,
            check=True,
            env={**os.environ, "CGO_ENABLED": "0"},
        )
    candidate = Path(os.environ.get("PITH_EVAL_BINARY", ROOT / "pith"))
    if digest(candidate) != digest(scratch / "candidate"):
        raise RuntimeError("rebuild the candidate with the documented flags")
    fingerprint = {
        "binary_sha256": digest(candidate),
        "legacy_sha256": digest(args.legacy),
        "adapter_sha256": digest(args.adapter),
        "tokenizer": "o200k_base",
        "tiktoken": tiktoken.__version__,
    }
    enc = tiktoken.get_encoding("o200k_base")
    spec = importlib.util.spec_from_file_location("pith_legacy", args.adapter)
    legacy = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(legacy)
    os.chdir(temp)
    os.environ.clear()
    os.environ.update(env)
    if (
        subprocess.check_output([args.legacy, "version"], env=env, stderr=subprocess.STDOUT).strip()
        != b"Pith v3.5.1"
    ):
        raise RuntimeError("incorrect legacy version")
    totals = collections.defaultdict(collections.Counter)

    def tokens(s):
        return len(enc.encode_ordinary(s))

    read_fd, write_fd = os.pipe()
    reader_env = {**env, "PITH_REPLAY_FD": str(write_fd), "PITH_REPLAY_BEFORE": args.before or ""}
    directories = [args.sessions]
    if args.archived:
        directories.append(args.archived)
    pairs = subprocess.Popen(
        ["node", ROOT / "scripts/rollout_pairs.cjs", *directories],
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
        env=reader_env,
        pass_fds=(write_fd,),
    )
    os.close(write_fd)
    with (
        pairs,
        os.fdopen(read_fd, "rb") as stream,
        subprocess.Popen(
            [executable],
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            stderr=subprocess.DEVNULL,
            env=env,
        ) as selector,
    ):
        for line in stream:
            row = json.loads(line)
            selector.stdin.write(line)
            selector.stdin.flush()
            r = json.loads(selector.stdout.readline())
            key = r["Family"]
            raw = tokens(row["cmd"]) + tokens(row["output"])
            v4 = tokens(r["Command"]) + tokens(r["Output"])
            old_cmd, old_output = baseline(
                legacy, args.legacy, installed, row["cmd"], row["output"], row["exit"]
            )
            old = tokens(old_cmd) + tokens(old_output)
            inc = {
                "count": 1,
                "raw": raw,
                "legacy": old,
                "v4": v4,
                "reduced": int(r["Reduced"]),
                "output": tokens(row["output"]),
                "delivered": tokens(r["Output"]),
            }
            totals[key].update(inc)
            totals["all"].update(inc)
            if r["Eligible"]:
                totals["eligible"].update(inc)
            if r["Eligible"] or r["Ambiguous"]:
                totals["including_mixed"].update(inc)
        selector.stdin.close()
        if selector.wait() or pairs.wait():
            raise RuntimeError("capture reader failed")
    return dict(totals, validation=fingerprint)


def main():
    ap = argparse.ArgumentParser()
    home = Path(os.environ.get("PITH_EVAL_HOME", Path.home()))
    ap.set_defaults(installed=home / ".pith/bin/pith")
    ap.add_argument("--sessions", type=Path, default=home / ".codex/sessions")
    ap.add_argument(
        "--legacy", type=Path, default=Path(os.environ.get("PITH_EVAL_LEGACY", home / ".pith/bin/pith"))
    )
    ap.add_argument("--adapter", type=Path, default=home / ".pith/hooks/codex/pre_tool_use_pith.py")
    ap.add_argument("--archived", type=Path, default=home / ".codex/archived_sessions")
    ap.add_argument("--before", help="only use pairs completed before this UTC timestamp")
    args = ap.parse_args()
    for attr in ("sessions", "legacy", "adapter", "archived"):
        setattr(args, attr, getattr(args, attr).resolve())
    os.umask(0o077)
    with tempfile.TemporaryDirectory(dir="/tmp", prefix="pith-replay-") as temp:
        result = run(args, temp)
    print(json.dumps(result, sort_keys=True, indent=2))
    if result.get("all", {}).get("count", 0) < 500:
        raise SystemExit("fewer than 500 completed pairs")


if __name__ == "__main__":
    try:
        main()
    except Exception as exc:  # noqa: BLE001 - sanitize every error that might include private text
        # Never echo a command, path, output or decoder context on failure.
        raise SystemExit("private replay failed: " + type(exc).__name__) from None
