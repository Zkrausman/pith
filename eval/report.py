"""Check every gate and render a public, aggregate-only benchmark report."""

import argparse
import collections
import hashlib
import json
import os
import re
import statistics
import sys
from pathlib import Path

from fixtures import cases
from tasks import TASKS

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent
SUMMARY = HERE / "results-summary.json"
REPORT = ROOT / "BENCHMARK_RESULTS.md"
ARMS = ("raw", "legacy", "v4")
FAMILIES = {
    "go test",
    "go vet",
    "gotestsum",
    "golangci-lint",
    "npm test",
    "pytest",
    "playwright",
    "vitest",
    "rg",
    "grep",
    "cat",
    "du",
    "tree",
    "find",
    "git status",
    "git diff",
    "git show",
    "git log",
    "git branch",
    "gh pr checks",
    "gh pr list",
    "gh pr view",
    "gh run view",
}
BUCKETS = {"all", "other", "mixed", "including_mixed", "eligible"}
FIELDS = {"count", "output", "delivered", "raw", "legacy", "v4", "reduced"}


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def read_replay(replay, fast):
    # Never merge a private file wholesale. No commands, paths, error text,
    # free-form labels or raw output are valid in this schema.
    data = dict(replay)
    require(
        data.pop("validation")
        == {
            key: fast[key]
            for key in ("binary_sha256", "adapter_sha256", "legacy_sha256", "tokenizer", "tiktoken")
        },
        "different selector, tokenizer, or baseline",
    )
    require(data.keys() <= FAMILIES | BUCKETS and BUCKETS <= data.keys(), "unexpected replay buckets")
    for values in data.values():
        require(
            values.keys() == FIELDS and all(type(v) is int and v >= 0 for v in values.values()),
            "only fixed integer counters may be published",
        )
        require(
            values["reduced"] <= values["count"]
            and values["raw"] >= values["output"]
            and values["v4"] >= values["delivered"],
            "invalid replay row",
        )
    families = data.keys() & FAMILIES
    for name, members in [
        ("eligible", families),
        ("including_mixed", families | {"mixed"}),
        ("all", families | {"mixed", "other"}),
    ]:
        require(
            data[name] == {field: sum(data[k][field] for k in members) for field in FIELDS},
            "inconsistent replay totals",
        )
    require(data["eligible"]["raw"] > 0, "missing attributable volume")
    return data


def totals(rows):
    return {arm: sum(r["counts"][arm]["tokens"] for r in rows) for arm in ARMS}


def replay_passes(replay):
    real = replay["eligible"]
    return replay["all"]["count"] >= 500 and real["v4"] * 2 <= real["raw"]


def validate_rtk(d):
    fast, other, llm = d["fast"], d["rtk"], d["llm"]
    require(
        re.fullmatch(r"rtk \d+\.\d+\.\d+", other["rtk_version"])
        and re.fullmatch(r"[0-9a-f]{64}", other["rtk_sha256"])
        and all(other[key] == llm[key] for key in ("rtk_version", "rtk_sha256"))
        and all(
            other[key] == fast[key]
            for key in ("binary_sha256", "workload_sha256", "promptfoo", "tokenizer", "tiktoken")
        )
        and other["cases"].keys() == fast["cases"].keys(),
        "unmatched RTK comparison",
    )
    mismatches = []
    net = {"raw": 0, "rtk": 0}
    for name, row in other["cases"].items():
        control = fast["cases"][name]
        require(
            all(row[key] == control[key] for key in ("eligible", "group", "executed"))
            and type(row["rtk_wrapped"]) is bool,
            "RTK selection drift",
        )
        if not row["executed"]:
            require("counts" not in row, "executed proposal in comparison")
            continue
        counts = row["counts"]
        require(
            counts.keys() == net.keys() and counts["raw"] == control["counts"]["raw"],
            "RTK raw control differs",
        )
        result = counts["rtk"]
        require(
            result.keys() == counts["raw"].keys()
            and all(type(x) is int and x >= 0 for x in result.values())
            and result["tokens"] == result["commandTokens"] + result["outputTokens"]
            and result["exit"] in (0, 1),
            "invalid RTK result",
        )
        if result["exit"] != counts["raw"]["exit"]:
            mismatches.append(name)
        if row["eligible"]:
            for arm in net:
                net[arm] += counts[arm]["tokens"]
    require(
        other["totals"] == net
        and other["exit_mismatches"] == sorted(mismatches)
        and other["failures"] == len(mismatches)
        and other["assertions"] + other["failures"] == 2 * len(other["cases"]),
        "inconsistent RTK totals or failures",
    )


def validate(d):
    fast, llm, race, latency = (d[k] for k in ("fast", "llm", "race", "latency"))
    require(
        all(
            re.fullmatch("[0-9a-f]{64}", fast[k])
            for k in ("binary_sha256", "legacy_sha256", "adapter_sha256", "workload_sha256")
        ),
        "invalid fingerprint",
    )
    for m in (race, llm, latency):
        require(m["binary_sha256"] == fast["binary_sha256"], "mixed candidates")
    for m in (fast, llm):
        require(
            m["promptfoo"] == "0.128.0" and m["tokenizer"] == "o200k_base" and m["tiktoken"] == "0.14.0",
            "different benchmark toolchain",
        )
    expected = {c.id: c for c in cases()}
    require(fast["cases"].keys() == expected.keys(), "incomplete workload")
    groups = collections.Counter(c.group for c in expected.values())
    coverage = all(
        groups[g] >= n for g, n in {"chains": 8, "tests": 8, "reads": 8, "git": 6, "safety": 5}.items()
    )
    for ident, row in fast["cases"].items():
        spec = expected[ident]
        require(
            row["group"] == spec.group
            and row["executed"] == spec.execute
            and row["eligible"] == (spec.execute and spec.wraps > 0)
            and row["v4_wrapped"] == (spec.wraps > 0),
            "unexpected eligibility, execution or safety decision",
        )
        if row["executed"]:
            require(row["counts"].keys() == set(ARMS), "incomplete comparison")
            for m in row["counts"].values():
                require(
                    m["exit"] == spec.exit
                    and m["tokens"] == m["commandTokens"] + m["outputTokens"]
                    and min(m.values()) >= 0,
                    "incorrect exit or token count",
                )
    summed = totals([r for r in fast["cases"].values() if r["eligible"]])
    require(summed == fast["totals"] and summed["raw"] > 0, "inconsistent suite totals")
    require(
        llm["cases"].keys() == TASKS.keys() and len(TASKS) == llm["pairs"], "incomplete paired workload"
    )
    compare = "rtk" in d
    require(compare == ("rtk_latency" in d), "incomplete RTK measurements")
    if compare:
        validate_rtk(d)
    arms = ("raw", "v4", "rtk") if compare else ("raw", "v4")
    for row in llm["cases"].values():
        require(set(row) == set(arms) and all(type(x) is bool for x in row.values()), "unpaired grade")
    scores = {arm: sum(r[arm] for r in llm["cases"].values()) for arm in arms}
    detail = llm["missed_fields"]
    require(set(detail) == {arm for arm in arms if scores[arm] < len(TASKS)}, "missing failure detail")
    for arm, tasks in detail.items():
        require(
            tasks.keys() == {name for name, result in llm["cases"].items() if not result[arm]},
            "wrong failed task",
        )
        for name, fields in tasks.items():
            require(
                fields
                and fields == sorted(set(fields))
                and set(fields) <= TASKS[name][1].keys() | {"schema"},
                "invalid grade field",
            )
    require(
        llm["scores"] == scores and llm["failures"] == len(arms) * len(TASKS) - sum(scores.values()),
        "grade mismatch",
    )
    require(
        llm["auth"] == "ChatGPT" and llm["provider"] == "codex exec --sandbox read-only",
        "invalid provider",
    )
    require(
        all(
            re.fullmatch(r"[A-Za-z0-9. _-]+", s)
            for s in (*llm["models"], llm["cli"], race["go"], race["os"], race["arch"])
        ),
        "invalid tool metadata",
    )
    for name in ("latency", "busy_latency", "pinned_latency", "rtk_latency"):
        if name not in d:
            continue
        x = d[name]
        sha = fast["binary_sha256"]
        if name == "rtk_latency":
            sha = d["rtk"]["rtk_sha256"]
            require(
                x["n"] == latency["n"] and x["logical_cpus"] == latency["logical_cpus"],
                "unmatched timing conditions",
            )
        require(
            x.keys() == {"binary_sha256", "logical_cpus", "n", "p50_ms", "p95_ms", "p99_ms", "p100_ms"}
            and x["binary_sha256"] == sha
            and type(x["logical_cpus"]) is int
            and x["logical_cpus"] >= 1
            and (name != "pinned_latency" or x["logical_cpus"] == 1)
            and x["n"] >= 500
            and 0 < x["p50_ms"] <= x["p95_ms"] <= x["p99_ms"] <= x["p100_ms"],
            "invalid latency sample",
        )
    replay = read_replay(d["replay"], fast)
    if "current_replay" in d:
        current = read_replay(d["current_replay"], fast)
        require(
            all(
                name in current and all(current[name][k] >= row[k] for k in ("count", "raw", "output"))
                for name, row in replay.items()
            ),
            "current archive must include the pre-install workload",
        )
    return {
        "race": race["packages"] >= race["tested"] == race["passed"] >= 6,
        "fidelity": coverage
        and len(expected) >= 35
        and fast["failures"] == 0
        and fast["assertions"] == 3 * len(expected)
        and fast["recovered"] == sum(c.tee for c in expected.values())
        and 0 < fast["seconds"] < 15,
        "savings": summed["v4"] * 100 <= 35 * summed["raw"]
        and summed["legacy"] * 100 > 98 * summed["raw"],
        "replay": replay_passes(replay),
        "parity": len(TASKS) >= 12 and scores["v4"] >= scores["raw"] and llm["paid_api_usd"] == 0,
        "latency": latency["p95_ms"] < 5,
    }


def saved(row, arm="v4"):
    return f"{100 * (row['raw'] - row[arm]) / row['raw']:.2f}%" if row["raw"] else "n/a"


def table_row(label, count, values):
    return (
        f"| {label} | {count:,} | {values['raw']:,} | {values['legacy']:,} | {saved(values, 'legacy')} "
        f"| {values['v4']:,} | {saved(values)} |"
    )


HEADER = """| Workload | Cases | Raw | v3.5.1 | v3.5.1 saved | v4 | v4 saved |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |"""


def render_comparison(d, workloads):
    if "rtk" not in d:
        return ""
    other, llm = d["rtk"], d["llm"]
    version = other["rtk_version"].split()[1]
    records = other["cases"]
    joint = {
        key: row["counts"] | records[key]["counts"]
        for key, row in d["fast"]["cases"].items()
        if row["eligible"]
    }
    rows = [
        "| Workload | Cases | Raw | RTK | RTK saved | Pith v4 | v4 saved |",
        "| --- | ---: | ---: | ---: | ---: | ---: | ---: |",
    ]
    for label, names in workloads:
        values = {arm: sum(joint[name][arm]["tokens"] for name in names) for arm in ("raw", "rtk", "v4")}
        rows.append(
            f"| {label} | {len(names)} | {values['raw']:,} | {values['rtk']:,} | {saved(values, 'rtk')} "
            f"| {values['v4']:,} | {saved(values)} |"
        )
    cheaper = {
        arm: sum(r[arm]["tokens"] < r[peer]["tokens"] for r in joint.values())
        for arm, peer in [("rtk", "v4"), ("v4", "rtk")]
    }
    median = {
        arm: statistics.median(1 - r[arm]["tokens"] / r["raw"]["tokens"] for r in joint.values())
        for arm in cheaper
    }
    executed = sum(row["executed"] for row in records.values())
    proposals = [key for key, row in records.items() if not row["executed"]]
    changed = sorted(key for key in proposals if records[key]["rtk_wrapped"])
    misses = [
        f"`{name}` ({', '.join(fields)})"
        for name, fields in sorted(llm["missed_fields"].get("rtk", {}).items())
    ]
    mismatches = other["exit_mismatches"]
    differences = [
        f"`{name}` ({records[name]['counts']['raw']['exit']} → {records[name]['counts']['rtk']['exit']})"
        for name in mismatches
    ]
    return f"""
## RTK comparison

The [RTK {version} release](https://github.com/rtk-ai/rtk/releases/tag/v{version}) ran with default settings and an isolated home. Each hook received `permission_mode=default`. The extra Promptfoo run repeated the raw control for every case. Both runs had identical SHA-256 digests over the fixture definitions and raw outputs, with matching exit statuses and token counts. All totals include the actual rewritten commands. RTK used the short `rtk` executable name. Pith used its absolute path. Both tools paid for any recovery footer.

{chr(10).join(rows)}

RTK used fewer tokens on **{cheaper["rtk"]} of {len(joint)}** individual cases. Pith used fewer on **{cheaper["v4"]}**. The median per-case saving was {median["rtk"]:.2%} for RTK and {median["v4"]:.2%} for Pith. Large file reads dominate the volume-weighted totals. The sensitivity rows show the impact of excluding those inputs.

RTK matched {executed - len(mismatches)}/{executed} exit codes. Differences from the raw control occurred in {", ".join(differences) or "no cases"}. The comparison retains every eligible case, including exit differences and unchanged outputs. The extra Promptfoo run passed {other["assertions"]}/{other["assertions"] + other["failures"]} protocol, execution and accounting checks. Pith's recovery and output-format assertions apply only to Pith.

Pith left every proposal-only command untouched. RTK proposed changes on {len(changed)}/{len(proposals)} of them ({", ".join("`" + k + "`" for k in changed) or "none"}). These are [fixture IDs](eval/fixtures.py). The benchmark never ran these commands and makes no inference about subsequent Codex approvals.

On the same {llm["pairs"]} questions, RTK scored **{llm["scores"]["rtk"]}/{llm["pairs"]}**. The grader found field mismatches in {", ".join(misses) or "no tasks"}. All three arms answered from the delivered text alone. No arm could make follow-up calls to recover omitted material.

RTK selects alternate runner formats. The [reporter fixtures](eval/reporters.py) supply equivalent Go test events, Vitest, Playwright and lint JSON, and short pytest output when requested. Git, file and search commands use native tools. These are synthetic comparisons on Pith's target workloads. RTK received no private rollout data. Its binary SHA-256 was `{other["rtk_sha256"]}`.

"""


def replay_table(replay):
    rows = [HEADER.replace("Workload | Cases", "Family | Pairs")]
    for k in sorted(replay.keys() & FAMILIES, key=lambda k: (-replay[k]["raw"], k)):
        rows.append(table_row(f"`{k}`", replay[k]["count"], replay[k]))
    for k, label in [
        ("eligible", "**Attributable and eligible**"),
        ("mixed", "Mixed captures"),
        ("including_mixed", "Attributable plus mixed"),
        ("other", "No eligible segment"),
        ("all", "**All completed pairs**"),
    ]:
        rows.append(table_row(label, replay[k]["count"], replay[k]))
    return "\n".join(rows)


def render(d):
    f, llm, race, timing, replay = (d[k] for k in ("fast", "llm", "race", "latency", "replay"))
    real, all_pairs, mixed = replay["eligible"], replay["all"], replay["mixed"]
    groups = collections.Counter(c["group"] for c in f["cases"].values())
    eligible = {k: r for k, r in f["cases"].items() if r["eligible"]}
    n, raw, v4 = llm["pairs"], llm["scores"]["raw"], llm["scores"]["v4"]
    ft = f["totals"]
    workloads = []
    for key, label in [
        ("chains", "Compound commands"),
        ("tests", "Tests and lint"),
        ("reads", "Search and reads"),
        ("git", "Git and GitHub"),
    ]:
        workloads.append((label, [name for name, row in eligible.items() if row["group"] == key]))
    workloads.append(("**All eligible**", list(eligible)))
    for label, omit in [
        ("Without the HTML bundle", {"bundle"}),
        (
            "Without bundle, minified or lockfile reads",
            {"bundle", "minified", "lock", "show-lock", "chain-read"},
        ),
        (
            "Without those reads or dependency patches",
            {"bundle", "minified", "lock", "show-lock", "chain-read", "diff", "show", "chain-status"},
        ),
    ]:
        workloads.append((label, [name for name in eligible if name not in omit]))
    rows = [HEADER]
    for label, names in workloads:
        rows.append(table_row(label, len(names), totals([eligible[name] for name in names])))
    breakdown = []
    labels = {"raw": "Raw", "legacy": "v3.5.1", "v4": "v4"}
    for arm in ARMS:
        cmd = sum(r["counts"][arm]["commandTokens"] for r in eligible.values())
        breakdown.append(
            f"| {labels[arm]} | {cmd:,} | {ft[arm] - cmd:,} | {ft[arm]:,} | {ft['raw'] - ft[arm]:,} |"
        )
    replay_label, archive_summary, archive_table = "Local replay", "", ""
    replay_measure = f"{all_pairs['count']:,} pairs, {real['count']:,} attributable and eligible, {saved(real)} saved"
    replay_result = "Pass"
    if "current_replay" in d:
        current = d["current_replay"]
        eligible_now = current["eligible"]
        passed = replay_passes(current)
        verdict = "met" if passed else "missed"
        replay_label = "Pre-v4 replay"
        replay_measure = (
            f"Pre-v4 control {saved(real)} ({real['count']:,} eligible of {all_pairs['count']:,}). "
            f"Full archive {saved(eligible_now)} ({eligible_now['count']:,} eligible of {current['all']['count']:,})"
        )
        replay_result = "Control passes. Full archive " + ("passes" if passed else "**fails**")
        archive_summary = (
            f"\n\nThe raw control ends at the first v4 installation. The full archive through evaluation "
            f"start **{verdict} the 50% target** with **{saved(eligible_now)}** net savings on "
            f"{eligible_now['count']:,} eligible captures out of {current['all']['count']:,} completed pairs."
        )
        archive_table = f"""
### Full archive through evaluation start

The archive includes the pre-v4 control and later captures. Some later outputs already contain Pith summaries, so replay measures a second pass on those bytes. Both runs use the same selector, costs and eligibility rules. The full archive {verdict} the replay target. The two workloads overlap and their totals must not be added.

{replay_table(current)}

"""
    timing_rows = [
        "| Run | CPUs available | Starts | Median | p95 | p99 | Maximum |",
        "| --- | ---: | ---: | ---: | ---: | ---: | ---: |",
    ]
    for key, label in [
        ("latency", "Pith gate measurement"),
        ("rtk_latency", "RTK paired measurement"),
        ("pinned_latency", "Pinned to one CPU"),
        ("busy_latency", "Unpinned under contention"),
    ]:
        if key in d:
            x = d[key]
            timing_rows.append(
                f"| {label} | {x['logical_cpus']} | {x['n']} | {x['p50_ms']:.4f} | {x['p95_ms']:.4f} | {x['p99_ms']:.4f} | {x['p100_ms']:.4f} |"
            )
    busy = ""
    if "busy_latency" in d:
        b = d["busy_latency"]
        busy = f" The separate unpinned run during CPU contention measured {b['p95_ms']:.4f} ms p95. The 5 ms target is sensitive to host load."
    affinity = " with one CPU available" if timing["logical_cpus"] == 1 else " without CPU pinning"
    paired = (
        " Pith and RTK alternated first position on each matched pair of starts." if "rtk" in d else ""
    )
    return f"""# Pith v4 benchmark results

Pith v4.2.0 saved **{ft["raw"] - ft["v4"]:,} tokens ({saved(ft)})** on {len(eligible)} eligible synthetic cases. The synthetic mix overweights large generated files. The {replay_label.lower()} saved **{saved(real)}** on attributable eligible commands and **{saved(all_pairs)}** across all {all_pairs["count"]:,} completed pairs.{archive_summary}

## Acceptance gates

| Gate | Required | Measured | Result |
| --- | --- | --- | --- |
| Go race suite | All packages | `go test -race ./...` passed all {race["passed"]} packages with tests out of {race["packages"]} packages, uncached | Pass |
| Promptfoo fidelity and safety | ≥35 cases, 100%, under 15 s | {len(f["cases"])} cases × 3 arms, {f["assertions"]}/{3 * len(f["cases"])} passed in {f["seconds"]:.3f} s, {f["recovered"]}/{f["recovered"]} recovery files verified | Pass |
| Net tokens, synthetic | v4 ≥65%, v3.5.1 <2% | {saved(ft)} vs {saved(ft, "legacy")} | Pass |
| Local replay | ≥500 completed pairs, ≥50% on eligible volume | {replay_measure} | {replay_result} |
| Paired comprehension | ≥12 pairs, v4 ≥ raw, $0 paid API | Raw {raw}/{n}, v4 {v4}/{n}, $0.00 paid API | Pass |
| Cold process | p95 <5 ms | {timing["p95_ms"]:.4f} ms over {timing["n"]} processes{affinity} | Pass |

## Track 1 · Raw, v3.5.1 and v4

{chr(10).join(rows)}

The last three rows are sensitivity checks, each calculated from the full eligible set. All percentages use the ratio of token totals. Each arm pays for the complete command string plus its delivered output, including wrapper paths and recovery footers. The counter is `tiktoken {f["tiktoken"]}` with `o200k_base` over the full text. Runtime footer and SQLite estimates are independent of this calculation.

| Arm | Command tokens | Output tokens | Net tokens | Tokens saved |
| --- | ---: | ---: | ---: | ---: |
{chr(10).join(breakdown)}

Promptfoo {f["promptfoo"]} ran {groups["chains"]} chains, {groups["tests"]} test and lint cases, {groups["reads"]} search and file reads, {groups["git"]} Git and GitHub cases, and {groups["safety"]} proposal-only safety checks. The hook received real PreToolUse JSON. Bash ran each executable proposal with the inputs returned by that arm. Native Git, rg, grep and cat operated on generated files and a local 30-commit repository. Deterministic executables supplied synthetic test-runner and GitHub output. All workloads and ground truths are in [eval](eval/README.md).

The `git show` source fixture retained symbols and a `git -C repo show` pipeline for reading a line range. The `go.sum` blob triggered the lockfile preview. The commit view still summarized the dependency patch. Recovery checks verified permissions, name digests and SHA-256 equality with the control, including whole-chain reconstruction. Pith preserved exit codes and required failure traces.

The hook left `gh pr view`, `gh run view`, `gh pr list`, `du` and `git branch` untouched. Those five proposals, `go build` and the mutating, porcelain, machine-output and artifact-writing checks ran only through hook inspection. The unwrapped pipeline counted 406 additions in all arms. Short Git status (`-s`, `-sb` and `--short`) stayed unwrapped and byte-exact. The eligible denominator excludes standalone bypasses and proposal-only cases. The chain with Go tests still includes its short status output. Small eligible reads and empty matches still pay their rewrite cost.

## Track 2 · Paired debugging and navigation

Promptfoo ran {len(llm["scores"]) * n} independent calls through `{llm["provider"]}` using {llm["cli"]} and the ChatGPT login. The CLI reported `{", ".join(llm["models"])}`. The provider used an environment allowlist, disabled hooks and shell tools, and passed only the synthetic question, schema and evidence. A deterministic JavaScript grader required the exact fields, types and values. No paid provider or model judge was used.

The {n} pairs cover Go failure diagnosis and warnings, a code change among dependency edits, symbol and caller lookup, a precise source range and recovery path, Playwright, Vitest, lint, pytest, GitHub checks, status and commit history. Raw scored **{raw}/{n}** and v4 scored **{v4}/{n}**. This is a single evaluation of these tasks. It cannot establish parity on arbitrary future tasks.

{render_comparison(d, workloads).lstrip()}## {replay_label}

{replay_table(replay)}

The local reader matched completed command/output pairs by call ID before benchmark collection, discarded duplicates, and required a single static invocation, numeric completion status and untruncated output. It never executed a recorded command. The v3.5.1 adapter and a verified copy of its transform-only binary provided the baseline. Both replay arms charged the same installation path. The candidate used its production rewrite and output selection logic in memory and charged the recovery footer without writing private bytes to a tee or database. The separate `discover --rollouts` report can also attribute multiple commands in one JavaScript block and accepts some captures with unknown status. Its coverage differs from this fixed evaluation.

A capture is attributable when exactly one eligible command can own its output, allowing a silent directory change or inline environment assignment. This includes {real["count"] - real["reduced"]} unchanged results. The {mixed["count"]} mixed captures have no reliable segment boundaries, so they keep their raw output and pay the entire rewrite cost. Including those lowers savings to **{saved(replay["including_mixed"])}**. The remaining {replay["other"]["count"]} pairs had no eligible segment. No command text, arguments, host paths, or outputs from the replay appear in this repository.

{archive_table.lstrip()}## Startup and reproduction

All times below are in milliseconds. Each sample includes process creation, stdin, AST rewriting, JSON output and exit. Five command forms rotated across fresh processes. There was no warm-up, sample exclusion or baseline subtraction. A cold process does not imply an empty operating-system page cache.

{chr(10).join(timing_rows)}

The gate run measured the executable{affinity}.{paired}{busy}

The measured executable was built with {race["go"]} on {race["os"]}/{race["arch"]} and `CGO_ENABLED=0`. Race instrumentation uses the Go race runtime separately. The candidate SHA-256 is `{f["binary_sha256"]}`. See the [machine-readable measurements](eval/results-summary.json) and [reproduction steps](eval/README.md). Paths and timestamps in generated footers can shift token counts slightly.

Validation leaves the live hook unchanged. The [manual cutover script](scripts/cutover_codex_hook.sh) verifies the recorded candidate and backs up the files it replaces. Review [recovery-file privacy](PRIVACY.md) before installation.
"""


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--replay", type=Path, help="aggregate-only replay JSON outside the checkout")
    ap.add_argument("--current-replay", type=Path, help="full archive comparison for a pre-v4 control")
    ap.add_argument(
        "--latency", type=Path, help="gate measurement if latency ran in a separate temporary directory"
    )
    ap.add_argument("--pinned", type=Path, help="optional separate CPU-pinned measurement")
    ap.add_argument("--busy", type=Path, help="optional independent latency receipt from a busy host")
    ap.add_argument(
        "--check",
        action="store_true",
        help="check published totals and Markdown without running any providers",
    )
    args = ap.parse_args()
    source = SUMMARY if args.check else Path(os.environ.get("PITH_EVAL_RESULTS", SUMMARY))
    doc = json.loads(source.read_text())
    if args.check:
        require(
            not any((args.replay, args.current_replay, args.busy, args.pinned, args.latency)),
            "check mode uses the published evidence",
        )
    else:
        require(args.replay is not None, "supply --replay with aggregate counts")
        if args.latency:
            timings = json.loads(args.latency.read_text())
            doc.pop("rtk_latency", None)
            for key in ("latency", "rtk_latency"):
                if key in timings:
                    doc[key] = timings[key]
        doc = {k: doc[k] for k in ("fast", "llm", "latency", "race", "rtk", "rtk_latency") if k in doc}
        doc["replay"] = json.loads(args.replay.read_text())
        if args.current_replay:
            doc["current_replay"] = json.loads(args.current_replay.read_text())
        if args.pinned:
            doc["pinned_latency"] = json.loads(args.pinned.read_text())["latency"]
        if args.busy:
            doc["busy_latency"] = json.loads(args.busy.read_text())["latency"]
        binary = Path(os.environ.get("PITH_EVAL_BINARY", ROOT / "pith"))
        require(
            hashlib.sha256(binary.read_bytes()).hexdigest() == doc["fast"]["binary_sha256"],
            "rebuild or rerun evaluation",
        )
    gates = validate(doc)
    if "current_replay" in doc:
        current = doc["current_replay"]
        passed = replay_passes(current)
        print(
            f"Pre-v4 replay gate {saved(doc['replay']['eligible'])}. "
            f"Full archive {saved(current['eligible'])} ({'pass' if passed else 'fail'}).",
            file=sys.stderr,
        )
        if args.check:
            require(doc.get("current_replay_passed") is passed, "stale current archive verdict")
        doc["current_replay_passed"] = passed
    print(json.dumps(gates, sort_keys=True))
    if not all(gates.values()):
        raise SystemExit("Unmet gates. No report published.")
    if args.check:
        require(doc.get("gates") == gates and REPORT.read_text() == render(doc), "stale report or gates")
        return
    doc["gates"] = gates
    REPORT.write_text(render(doc))
    SUMMARY.write_text(json.dumps(doc, sort_keys=True, indent=2) + "\n")


if __name__ == "__main__":
    main()
