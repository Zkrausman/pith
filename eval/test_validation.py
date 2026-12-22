"""Regression checks for denominator, privacy, and completeness failures."""

import json
import os
import subprocess
import tempfile
import unittest
from pathlib import Path

import report


class GateTests(unittest.TestCase):
    def setUp(self):
        self.d = json.loads(report.SUMMARY.read_text())

    def test_published_report(self):
        self.assertTrue(all(report.validate(self.d).values()))
        self.assertEqual(self.d["gates"], report.validate(self.d))
        self.assertEqual(report.REPORT.read_text(), report.render(self.d))

    def test_cross_build_and_safety_drift(self):
        sha = self.d["latency"]["binary_sha256"]
        self.d["latency"]["binary_sha256"] = "0" * 64
        with self.assertRaises(ValueError):
            report.validate(self.d)
        self.d["latency"]["binary_sha256"] = sha
        self.d["fast"]["cases"]["porcelain"]["v4_wrapped"] = True
        with self.assertRaises(ValueError):
            report.validate(self.d)

    def test_replay_block_private_data(self):
        data = self.d["replay"]
        for label in ["cmd", "stdout", "path", "argv", "timestamp"]:
            data["cat"][label] = "do-not-publish"
            with self.assertRaises(ValueError):
                report.validate(self.d)
            del data["cat"][label]
        data["unregistered name"] = data["cat"]
        with self.assertRaises(ValueError):
            report.validate(self.d)

    def test_replay_denominator(self):
        self.d["replay"]["eligible"]["raw"] += 1
        with self.assertRaises(ValueError):
            report.validate(self.d)

    def test_cost_and_sample_bounds(self):
        self.d["llm"]["paid_api_usd"] = 0.01
        self.d["fast"]["seconds"] = 15
        self.d["race"]["passed"] -= 1
        self.d["latency"].update(p95_ms=5, p99_ms=6, p100_ms=7)
        gates = report.validate(self.d)
        for gate in ["parity", "latency", "fidelity", "race"]:
            self.assertFalse(gates[gate])

    def test_scores_are_recomputed(self):
        del self.d["llm"]["cases"]["diff"]["raw"]
        with self.assertRaises(ValueError):
            report.validate(self.d)

    def test_net_charges_commands(self):
        self.d["fast"]["cases"]["outline"]["counts"]["v4"]["commandTokens"] += 1
        with self.assertRaises(ValueError):
            report.validate(self.d)


class PairReaderTests(unittest.TestCase):
    def test_only_complete_static_results(self):
        with tempfile.TemporaryDirectory() as temp:
            directory = Path(temp)
            rows = []

            def add(ident, code, capture, timestamp="2026-01-01T00:00:00Z"):
                for payload in [
                    {"type": "custom_tool_call", "call_id": ident, "name": "exec", "input": code},
                    {
                        "type": "custom_tool_call_output",
                        "call_id": ident,
                        "output": "Script completed\nWall time: 0.2 seconds\nOutput:\n"
                        + json.dumps(capture),
                    },
                ]:
                    rows.append(
                        json.dumps({"type": "response_item", "timestamp": timestamp, "payload": payload})
                    )

            source = """text(await tools.exec_command({cmd:'cat ' + 'sample.go'}))"""
            result = {"exit_code": 1, "output": "sample failure\n"}
            add("valid", source, result)
            add("valid", source, result)
            add("running", source, {**result, "session_id": 3})
            add("dynamic", "tools.exec_command({cmd:compute()})", result)
            add("two", source + "\n" + source, result)
            add("ambiguous", "tools.exec_command({cmd:'cat sample.go', ...opts})", result)
            add("truncated", source, {"exit_code": 0, "output": "400 tokens truncated"})
            add("missing status", source, {"output": "sample"})
            add("late", source, result, "2026-02-02T00:00:00Z")
            add(
                "never-evaluate",
                "throw Error('must not run'); tools.exec_command({cmd:'git status'})",
                {"output": "clean", "exit_code": 0},
            )
            (directory / "rollout-synthetic.jsonl").write_text("\n".join(rows) + "\n")
            reader = report.ROOT / "scripts/rollout_pairs.cjs"
            r, w = os.pipe()
            env = {
                "PITH_REPLAY_FD": str(w),
                "PITH_REPLAY_BEFORE": "2026-02-01T00:00:00Z",
                "NODE_PATH": os.environ.get("NODE_PATH", str(report.HERE / "node_modules")),
                "PATH": os.environ["PATH"],
            }
            try:
                proc = subprocess.run(
                    ["node", reader, directory],
                    env=env,
                    cwd=temp,
                    pass_fds=(w,),
                    capture_output=True,
                    check=True,
                    timeout=15,
                )
            finally:
                os.close(w)
            with os.fdopen(r, "rb") as stream:
                pairs = [json.loads(line) for line in stream]
            self.assertEqual(proc.stdout + proc.stderr, b"")
            self.assertEqual(
                pairs,
                [
                    {"cmd": "cat sample.go", "exit": 1, "output": "sample failure\n"},
                    {"cmd": "git status", "exit": 0, "output": "clean"},
                ],
            )


if __name__ == "__main__":
    unittest.main()
