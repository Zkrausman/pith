"""Regression checks for denominator, privacy, and completeness failures."""

import copy
import json
import os
import subprocess
import tempfile
import unittest
from pathlib import Path

import report
import reporters
from fixtures import install_fixtures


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

    def test_current_replay_checks_privacy_fingerprints_and_totals(self):
        control = self.d["replay"]
        current = self.d["current_replay"] = copy.deepcopy(control)
        self.assertTrue(report.validate(self.d)["replay"])
        for row, field, bad in [
            ("eligible", "raw", control["eligible"]["raw"] + 1),
            ("validation", "binary_sha256", "0" * 64),
            ("cat", "path", "do-not-publish"),
        ]:
            with self.subTest(field=field):
                current[row][field] = bad
                with self.assertRaises(ValueError):
                    report.validate(self.d)
                current[row] = copy.deepcopy(control[row])

    def test_comparison_cannot_rescue_failing_replay(self):
        control = self.d["replay"]
        self.d["current_replay"] = copy.deepcopy(control)
        for name in ("cat", "eligible", "including_mixed", "all"):
            control[name]["v4"] += control["eligible"]["raw"]
        self.assertFalse(report.validate(self.d)["replay"])

    def test_replay_thresholds_are_inclusive(self):
        for pairs, cost, passed in [(500, 50, True), (499, 50, False), (500, 51, False)]:
            replay = {"all": {"count": pairs}, "eligible": {"raw": 100, "v4": cost}}
            self.assertEqual(report.replay_passes(replay), passed)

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

    def test_comparator_is_optional(self):
        self.d.pop("rtk", None)
        self.d.pop("rtk_latency", None)
        llm = self.d["llm"]
        for key in ("rtk_version", "rtk_sha256"):
            llm.pop(key, None)
        for grades in llm["cases"].values():
            grades.pop("rtk", None)
        llm["scores"].pop("rtk", None)
        llm["missed_fields"].pop("rtk", None)
        llm["failures"] = 2 * llm["pairs"] - sum(llm["scores"].values())
        self.assertTrue(all(report.validate(self.d).values()))
        self.assertNotIn("RTK comparison", report.render(self.d))

    def test_comparison_requires_same_control_and_binary(self):
        if "rtk" not in self.d:
            self.skipTest("receipt has no RTK comparison")
        row = self.d["rtk"]["cases"]["go-debug"]
        for obj, key, replacement in [
            (row["counts"]["raw"], "bytes", 1),
            (row, "eligible", False),
            (row["counts"]["rtk"], "commandTokens", -1),
            (self.d["rtk"], "exit_mismatches", ["unknown"]),
            (self.d["rtk"], "workload_sha256", "0" * 64),
            (self.d["rtk_latency"], "binary_sha256", "0" * 64),
            (self.d["rtk_latency"], "n", 99999),
            (self.d["llm"], "rtk_version", "rtk 0.0.0"),
            (self.d["llm"]["scores"], "rtk", -1),
            (self.d["llm"], "missed_fields", {"rtk": {"go-debug": ["unregistered-field"]}}),
        ]:
            with self.subTest(key=key):
                old, obj[key] = obj[key], replacement
                with self.assertRaises(ValueError):
                    report.validate(self.d)
                obj[key] = old

    def test_structured_reporters_preserve_question_evidence(self):
        with tempfile.TemporaryDirectory() as temp:
            _, data = install_fixtures(Path(temp))
            reporters.install_reporters(data)
            events = [json.loads(s) for s in (data / "go-debug-go.json").read_text().splitlines()]
            packages = [e for e in events if e["Action"] == "start"]
            self.assertEqual(len(packages), 35)
            self.assertTrue(
                any(
                    e["Package"] == "example.test/ledger/codec"
                    and e.get("Test") == "TestRoundTrip/negative"
                    and "codec_test.go:87: expected 1250, got 1205" in e.get("Output", "")
                    for e in events
                )
            )
            self.assertIn("ledger.go:47", (data / "go-warning-go.json.stderr").read_text())
            vitest = json.loads((data / "vitest-fail-vitest.json").read_text())
            self.assertEqual(vitest["numFailedTests"], 1)
            self.assertIn("src/amount.test.ts:42:18", str(vitest["testResults"][-1]))
            self.assertEqual(
                json.loads((data / "vitest-pass-vitest.json").read_text())["numPassedTests"], 480
            )
            browser = json.loads((data / "browser-fail-npx.json").read_text())
            self.assertEqual(browser["stats"]["expected"], 29)
            failure = browser["suites"][-1]["specs"][-1]["tests"][0]
            self.assertEqual(failure["projectName"], "chromium")
            message = failure["results"][0]["error"]["message"]
            for fact in ["getByTestId('order-total')", "$24.95", "$20.00", "tests/cart.spec.ts:97:32"]:
                self.assertIn(fact, message)
            issue = json.loads((data / "lint-golangci-lint.json").read_text())["Issues"][0]
            self.assertEqual(issue["FromLinter"], "errcheck")
            self.assertEqual(issue["Pos"]["Filename"], "internal/queue/retry.go")
            self.assertEqual((issue["Pos"]["Line"], issue["Pos"]["Column"]), (73, 12))
            self.assertIn("tests/test_invoice.py:71:", (data / "pytest-pytest.short").read_text())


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
