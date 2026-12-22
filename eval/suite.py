#!/usr/bin/env python3
"""Run real Promptfoo providers in temporary, isolated homes. No paid keys."""

import argparse
import dataclasses
import hashlib
import json
import os
import shutil
import socketserver
import subprocess
import tempfile
import threading
import time
from pathlib import Path

import tiktoken
from fixtures import cases, install_fixtures

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent
HOME = Path(os.environ.get("PITH_EVAL_HOME", Path.home()))
BINARY = Path(os.environ.get("PITH_EVAL_BINARY", ROOT / "pith")).resolve()
OLD = Path(os.environ.get("PITH_EVAL_LEGACY", HOME / ".pith/bin/pith")).resolve()
ADAPTER = HOME / ".pith/hooks/codex/pre_tool_use_pith.py"
PROMPTFOO = os.environ.get("PROMPTFOO_BIN") or shutil.which("promptfoo")
ARMS = ("raw", "legacy", "v4")


def dump(path, value):
    path.write_text(json.dumps(value, indent=2, sort_keys=True) + "\n")


def clean_env(root):
    # Inherit only executable search paths. In particular, do not forward
    # model credentials, API endpoints, credentials for GH, or agent config.
    return {
        "PATH": os.environ["PATH"],
        "HOME": str(root),
        "LANG": "C.UTF-8",
        "LC_ALL": "C.UTF-8",
        "XDG_CONFIG_HOME": str(root / "config"),
        "XDG_CACHE_HOME": str(root / "cache"),
        "XDG_DATA_HOME": str(root / "data"),
        "RTK_TELEMETRY_DISABLED": "1",
        "DO_NOT_TRACK": "1",
        "PITH_STORAGE_PATH": str(root / "db"),
        "PITH_STORAGE": str(root / "db"),
        "PITH_TEE_DIR": str(root / "tee"),
        "GIT_CONFIG_NOSYSTEM": "1",
        "GIT_PAGER": "cat",
        "PROMPTFOO_CONFIG_DIR": str(root / "promptfoo"),
        "PROMPTFOO_DISABLE_TELEMETRY": "1",
        "PROMPTFOO_DISABLE_UPDATE": "1",
        "PROMPTFOO_DISABLE_REMOTE_GENERATION": "1",
        "PROMPTFOO_DISABLE_SHARE": "1",
        "PITH_EVAL_RUN": str(root),
    }


class Matrix:
    def __init__(self, root, enc, compare_rtk=False):
        self.root = root
        self.cases = {c.id: c for c in cases()}
        self.locks = {key: threading.Lock() for key in self.cases}
        self.bins, self.data = install_fixtures(root)
        self.hooks = {
            "legacy": ["python3", "-I", "-S", ADAPTER, "--pith-binary", OLD],
            "v4": [BINARY, "hook", "codex"],
        }
        self.rtk_metadata = {}
        if compare_rtk:
            from reporters import install_reporters, rtk_info

            binary, self.rtk_metadata = rtk_info(root, clean_env(root))
            self.hooks["rtk"] = [binary, "hook", "codex"]
            install_reporters(self.data)
        self.enc = enc
        self.records = {}
        dump(root / "cases.json", {k: dataclasses.asdict(c) for k, c in self.cases.items()})

    def run(self, ident, arm):
        with self.locks[ident]:
            if arm != "raw" and arm not in self.hooks:
                raise ValueError("unknown arm")
            if (ident, "raw") not in self.records:
                self.records[ident, "raw"] = self.execute(self.cases[ident], "raw")
            if (ident, arm) not in self.records:
                self.records[ident, arm] = self.execute(self.cases[ident], arm)
            return self.records[ident, arm]

    def execute(self, c, arm):
        directory = self.root / c.id
        home = directory / arm
        home.mkdir(parents=True)
        env = clean_env(home)
        env.update(
            PATH=str(self.bins) + ":" + env["PATH"],
            CASE_DATA=str(self.data),
            CASE_ID=c.id,
            CASE_EXIT=str(c.exit),
            PITH_TEE_DIR=str(directory / "tee"),
        )
        tool = {
            "command": c.command,
            "workdir": str(self.root),
            "timeout_ms": 61000,
            "description": "synthetic fixture",
        }
        payload = {
            "tool_name": "Bash",
            "hook_event_name": "PreToolUse",
            "permission_mode": "default",
            "tool_input": tool,
        }
        r = {
            "id": c.id,
            "arm": arm,
            "executed": False,
            "eventValid": True,
            "optionsPreserved": True,
            "wrapped": False,
            "insertions": 0,
            "commandIntact": True,
        }
        command = c.command
        if arm != "raw":
            p = subprocess.run(
                self.hooks[arm],
                cwd=self.root,
                env=env,
                input=json.dumps(payload).encode(),
                capture_output=True,
                check=True,
                timeout=15,
            )
            # RTK signals an unmodified command by returning no JSON.
            reply = {}
            if arm != "rtk" or p.stdout.strip():
                reply = json.loads(p.stdout)["hookSpecificOutput"]
                r["eventValid"] = (
                    reply["hookEventName"] == "PreToolUse" and reply["permissionDecision"] == "allow"
                )
            if "updatedInput" in reply:
                r["wrapped"] = True
                updated = reply["updatedInput"]
                command = updated["command"]
                r["optionsPreserved"] = updated == {**tool, "command": command}
                prefix = str(BINARY) + " exec -- "
                r["insertions"] = command.count(prefix)
                r["commandIntact"] = command.replace(prefix, "") == c.command
        if not c.execute:
            return r
        # The raw and rewritten arms run the exact command returned by the hook.
        p = subprocess.run(
            ["bash", "--noprofile", "--norc", "-c", command],
            check=False,
            cwd=self.root,
            env=env,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            timeout=30,
        )
        (directory / (arm + ".out")).write_bytes(p.stdout)
        if arm == "rtk" and any(
            marker in p.stdout
            for marker in (
                b"missing synthetic capture",
                b"JSON parse failed",
                b"No tests found",
                b"[RTK:PASSTHROUGH]",
            )
        ):
            raise RuntimeError("unsupported runner format for " + c.id)
        raw = (directory / "raw.out").read_bytes()
        count = self.enc.encode_ordinary
        ct, ot = len(count(command)), len(count(p.stdout.decode("utf8")))
        r.update(
            executed=True,
            exit=p.returncode,
            bytes=len(p.stdout),
            rawBytes=len(raw),
            rawLines=len(raw.splitlines()),
            commandTokens=ct,
            outputTokens=ot,
            tokens=ct + ot,
            rawExit=p.returncode if arm == "raw" else self.records[c.id, "raw"]["exit"],
        )
        return r


class Service(socketserver.ThreadingUnixStreamServer):
    request_queue_size = 32


class Request(socketserver.StreamRequestHandler):
    def handle(self):
        req = json.loads(self.rfile.readline(2048))
        try:
            data = self.server.matrix.run(req["id"], req["arm"])
        except (OSError, ValueError, KeyError, RuntimeError, subprocess.SubprocessError) as e:
            data = {"id": req["id"], "arm": req["arm"], "error": f"{type(e).__name__}: {e}"}
        self.wfile.write(json.dumps(data).encode() + b"\n")


def promptfoo(root, env, ids, providers, assertion, jobs):
    config = {
        "description": "Pith native evaluation",
        "prompts": ["{{caseId}}"],
        "providers": providers,
        "defaultTest": {"assert": [{"type": "javascript", "value": f"file://{HERE / assertion}"}]},
        "tests": [{"description": k, "vars": {"caseId": k}} for k in ids],
    }
    dump(root / "config.json", config)
    result = root / "promptfoo.json"
    proc = subprocess.run(
        [
            PROMPTFOO,
            "eval",
            "--safe-mode",
            "--no-cache",
            "--no-write",
            "--no-progress-bar",
            "--no-table",
            "-j",
            str(jobs),
            "-c",
            root / "config.json",
            "-o",
            result,
        ],
        cwd=HERE,
        check=False,
        env=env,
    )
    if not result.is_file():
        raise RuntimeError(f"Promptfoo failed ({proc.returncode})")
    data = json.loads(result.read_text())["results"]
    for r in data["results"]:
        if not r["success"]:
            print(
                "FAIL",
                r["vars"]["caseId"],
                r["provider"].get("label"),
                str(r.get("error") or r.get("gradingResult", {}).get("reason"))[:450],
                flush=True,
            )
    if (
        data["stats"]["errors"]
        or len(data["results"]) != len(ids) * len(providers)
        or proc.returncode
        and not data["stats"]["failures"]
    ):
        raise RuntimeError("incomplete Promptfoo run")
    return data


def summarize_fast(matrix, data, arms):
    stats = data["stats"]
    if stats["tokenUsage"]["total"] != 0:
        raise RuntimeError("unexpected model provider in deterministic suite")
    by_case = {}
    exit_mismatches = []
    for item in data["results"]:
        receipt = item["response"]["output"]
        if isinstance(receipt, str):
            receipt = json.loads(receipt)
        ident, arm = receipt["id"], receipt["arm"]
        if (
            receipt != matrix.records.get((ident, arm))
            or arm != item["provider"]["label"]
            or item["vars"]["caseId"] != ident
        ):
            raise RuntimeError("arm/receipt mismatch")
        if "rtk" in arms and not item["success"]:
            # Exit differences are measured outcomes of the comparator. A
            # broken fixture or any other assertion still aborts publication.
            if arm != "rtk" or item["gradingResult"]["reason"] != "exit code mismatch":
                raise RuntimeError("invalid comparison: " + ident)
            exit_mismatches.append(ident)
        by_case.setdefault(ident, {})[arm] = receipt
    rows = {}
    workload = hashlib.sha256()
    for ident, c in matrix.cases.items():
        if set(by_case[ident]) != set(arms):
            raise RuntimeError("missing arm")
        row = {
            "group": c.group,
            "executed": c.execute,
            "eligible": c.execute and c.wraps > 0,
            **{arm + "_wrapped": by_case[ident][arm]["wrapped"] for arm in arms if arm != "raw"},
        }
        workload.update(json.dumps(dataclasses.asdict(c), sort_keys=True).encode())
        if c.execute:
            workload.update(hashlib.sha256((matrix.root / ident / "raw.out").read_bytes()).digest())
            row["counts"] = {
                arm: {
                    k: by_case[ident][arm][k]
                    for k in ("tokens", "commandTokens", "outputTokens", "exit", "bytes")
                }
                for arm in arms
            }
        rows[ident] = row
    totals = {a: sum(r["counts"][a]["tokens"] for r in rows.values() if r["eligible"]) for a in arms}
    result = {
        "cases": rows,
        "workload_sha256": workload.hexdigest(),
        "totals": totals,
        "assertions": stats["successes"],
        "failures": stats["failures"],
    }
    if "legacy" in arms:
        result.update(
            recovered=sum(c.tee for c in matrix.cases.values()) if not stats["failures"] else None,
            legacy_sha256=hashlib.sha256(OLD.read_bytes()).hexdigest(),
            adapter_sha256=hashlib.sha256(ADAPTER.read_bytes()).hexdigest(),
        )
    if "rtk" in arms:
        result["exit_mismatches"] = sorted(exit_mismatches)
    return result


def run(track, root, compare_rtk):
    env = clean_env(root)
    matrix = Matrix(root, tiktoken.get_encoding("o200k_base"), compare_rtk)
    if track in ("fast", "rtk"):
        arms = ("raw", "rtk") if compare_rtk else ARMS
        if track == "fast" and (
            subprocess.check_output([OLD, "version"], cwd=root, env=env, stderr=subprocess.STDOUT).strip()
            != b"Pith v3.5.1"
        ):
            raise RuntimeError("the second arm requires the installed v3.5.1 binary")
        env["PITH_EVAL_SOCKET"] = str(root / "eval.sock")
        with Service(env["PITH_EVAL_SOCKET"], Request) as server:
            server.matrix = matrix
            threading.Thread(target=server.serve_forever, args=(0.03,), daemon=True).start()
            try:
                providers = [
                    {"id": f"file://{HERE / 'provider.cjs'}", "label": a, "config": {"arm": a}}
                    for a in arms
                ]
                data = promptfoo(root, env, matrix.cases, providers, "assert.cjs", 8)
            finally:
                server.shutdown()
        return summarize_fast(matrix, data, arms) | matrix.rtk_metadata
    from tasks import paired_eval

    arms = ("raw", "v4", "rtk") if compare_rtk else ("raw", "v4")
    return paired_eval(matrix, env, HOME, promptfoo, arms) | matrix.rtk_metadata


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("track", choices=("fast", "llm", "rtk"))
    parser.add_argument("--rtk", action="store_true", help="include the optional RTK comprehension arm")
    args = parser.parse_args()
    track = args.track
    if args.rtk and track != "llm":
        parser.error("--rtk applies only to the llm track")
    os.umask(0o077)
    if not PROMPTFOO or not BINARY.is_file():
        raise SystemExit("build ./pith and put Promptfoo 0.128.0 on PATH")
    started = time.monotonic()
    with tempfile.TemporaryDirectory(prefix="pith-eval-", dir="/tmp") as temp:
        root = Path(temp)
        version = None
        for folder in Path(PROMPTFOO).resolve().parents:
            package = folder / "package.json"
            if package.is_file():
                metadata = json.loads(package.read_text())
                if metadata.get("name") == "promptfoo":
                    version = metadata["version"]
                    break
        if not version:
            version = (
                subprocess.check_output([PROMPTFOO, "--version"], env=clean_env(root), cwd=HERE)
                .decode()
                .strip()
            )
        if version != "0.128.0":
            raise SystemExit("expected Promptfoo 0.128.0")
        result = run(track, root, args.rtk or track == "rtk")
        result.update(
            seconds=round(time.monotonic() - started, 3),
            promptfoo=version,
            tokenizer="o200k_base",
            tiktoken=tiktoken.__version__,
            binary_sha256=hashlib.sha256(BINARY.read_bytes()).hexdigest(),
        )
    print(json.dumps({k: v for k, v in result.items() if k != "cases"}, indent=2))
    output = Path(os.environ.get("PITH_EVAL_RESULTS", HERE / "results-summary.json"))
    doc = json.loads(output.read_text()) if output.exists() else {}
    doc.pop("gates", None)
    doc[track] = result
    dump(output, doc)
    if track == "fast" and (result["failures"] or result["seconds"] >= 15):
        raise SystemExit(1)
    if track == "rtk" and result["failures"] != len(result["exit_mismatches"]):
        raise SystemExit(1)
    if track == "llm" and result["scores"]["v4"] < result["scores"]["raw"]:
        raise SystemExit(1)


if __name__ == "__main__":
    main()
