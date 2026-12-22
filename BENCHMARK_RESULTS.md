# Pith v4 benchmark results

Pith v4.1.0 saved **1,317,812 tokens (98.41%)** on 38 eligible synthetic cases. The local replay saved **63.31%** where command output could be attributed and **12.78%** across all 1,405 completed pairs. The synthetic mix overweights large generated files.

## Acceptance gates

| Gate | Required | Measured | Result |
| --- | --- | --- | --- |
| Go race suite | All packages | `go test -race ./...` passed all 15 packages with tests out of 18 packages, uncached | Pass |
| Promptfoo fidelity and safety | ≥35 cases, 100%, under 15 s | 58 cases × 3 arms, 174/174 passed in 6.804 s, 37/37 recovery files verified | Pass |
| Net tokens, synthetic | v4 ≥65%, v3.5.1 <2% | 98.41% vs 0.45% | Pass |
| Local replay | ≥500 completed pairs, ≥50% on eligible volume | 1,405 pairs, 78 attributable and eligible, 63.31% saved | Pass |
| Paired comprehension | ≥12 pairs, v4 ≥ raw, $0 paid API | Raw 12/12, v4 12/12, $0.00 paid API | Pass |
| Cold process | p95 <5 ms | 2.8811 ms over 500 processes without CPU pinning | Pass |

## Track 1 · Raw, v3.5.1 and v4

| Workload | Cases | Raw | v3.5.1 | v3.5.1 saved | v4 | v4 saved |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Compound commands | 8 | 279,870 | 279,870 | 0.00% | 8,760 | 96.87% |
| Tests and lint | 14 | 75,978 | 76,941 | -1.27% | 1,736 | 97.72% |
| Search and reads | 9 | 925,934 | 918,472 | 0.81% | 8,510 | 99.08% |
| Git and GitHub | 7 | 57,282 | 57,715 | -0.76% | 2,246 | 96.08% |
| **All eligible** | 38 | 1,339,064 | 1,332,998 | 0.45% | 21,252 | 98.41% |
| Without the HTML bundle | 37 | 588,010 | 581,884 | 1.04% | 21,056 | 96.42% |
| Without bundle, minified or lockfile reads | 34 | 327,122 | 328,874 | -0.54% | 18,175 | 94.44% |
| Without those reads or dependency patches | 31 | 248,265 | 249,899 | -0.66% | 17,430 | 92.98% |

The last three rows are sensitivity checks, each calculated from the full eligible set. All percentages use the ratio of token totals. Each arm pays for the complete command string plus its delivered output, including wrapper paths and recovery footers. The counter is `tiktoken 0.14.0` with `o200k_base` over the full text. Runtime footer and SQLite estimates are independent of this calculation.

| Arm | Command tokens | Output tokens | Net tokens | Tokens saved |
| --- | ---: | ---: | ---: | ---: |
| Raw | 308 | 1,338,756 | 1,339,064 | 0 |
| v3.5.1 | 2,240 | 1,330,758 | 1,332,998 | 6,066 |
| v4 | 888 | 20,364 | 21,252 | 1,317,812 |

Promptfoo 0.128.0 ran 9 chains, 14 test and lint cases, 9 search and file reads, 10 Git and GitHub cases, and 16 proposal-only safety checks. The hook received real PreToolUse JSON. Bash ran each executable proposal with the inputs returned by that arm. Native Git, rg, grep and cat operated on generated files and a local 30-commit repository. Deterministic executables supplied synthetic test-runner and GitHub output. All workloads and ground truths are in [eval](eval/README.md).

No mutating, porcelain, machine-output or artifact-writing safety proposal received a v4 rewrite. These proposals and `go build` were checked without execution. The unwrapped pipeline counted 406 additions in all arms. Short Git status (`-s`, `-sb` and `--short`) stayed unwrapped and byte-exact. These standalone bypasses and proposal-only cases are excluded from the eligible denominator. The chain with Go tests still includes its short status output. Small eligible reads and empty matches still pay their rewrite cost. There were no exit mismatches or missing required failure traces for Pith. Recovery checks verified permissions, name digests and SHA-256 equality with the control, including whole-chain reconstruction.

## Track 2 · Paired debugging and navigation

Promptfoo ran 36 independent calls through `codex exec --sandbox read-only` using codex-cli 0.160.0 and the ChatGPT login. The CLI reported `gpt-6.1-terra`. The provider used an environment allowlist, disabled hooks and shell tools, and passed only the synthetic question, schema and evidence. A deterministic JavaScript grader required the exact fields, types and values. No paid provider or model judge was used.

The 12 pairs cover Go failure diagnosis and warnings, a code change among dependency edits, symbol and caller lookup, a precise source range and recovery path, Playwright, Vitest, lint, pytest, GitHub checks, status and commit history. Raw scored **12/12** and v4 scored **12/12**. This is a single evaluation of these tasks. It cannot establish parity on arbitrary future tasks.

## RTK comparison

The [RTK 1.4.0 release](https://github.com/rtk-ai/rtk/releases/tag/v1.4.0) ran with default settings and an isolated home. Each hook received `permission_mode=default`. The extra Promptfoo run repeated the raw control for every case. Both runs had identical SHA-256 digests over the fixture definitions and raw outputs, with matching exit statuses and token counts. All totals include the actual rewritten commands. RTK used the short `rtk` executable name. Pith used its absolute path. Both tools paid for any recovery footer.

| Workload | Cases | Raw | RTK | RTK saved | Pith v4 | v4 saved |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Compound commands | 8 | 279,870 | 150,672 | 46.16% | 8,760 | 96.87% |
| Tests and lint | 14 | 75,978 | 13,283 | 82.52% | 1,736 | 97.72% |
| Search and reads | 9 | 925,934 | 916,215 | 1.05% | 8,510 | 99.08% |
| Git and GitHub | 7 | 57,282 | 8,323 | 85.47% | 2,246 | 96.08% |
| **All eligible** | 38 | 1,339,064 | 1,088,493 | 18.71% | 21,252 | 98.41% |
| Without the HTML bundle | 37 | 588,010 | 337,437 | 42.61% | 21,056 | 96.42% |
| Without bundle, minified or lockfile reads | 34 | 327,122 | 76,541 | 76.60% | 18,175 | 94.44% |
| Without those reads or dependency patches | 31 | 248,265 | 66,280 | 73.30% | 17,430 | 92.98% |

RTK used fewer tokens on **22 of 38** individual cases. Pith used fewer on **16**. The median per-case saving was 86.46% for RTK and 90.59% for Pith. Large file reads dominate the volume-weighted totals. The sensitivity rows show the impact of excluding those inputs.

RTK matched 41/42 exit codes. Differences from the raw control occurred in `lint` (1 → 0). The comparison retains every eligible case, including exit differences and unchanged outputs. The extra Promptfoo run passed 115/116 protocol, execution and accounting checks. Pith's recovery and output-format assertions apply only to Pith.

Pith left every proposal-only command untouched. RTK proposed changes on 9/16 of them (`branch`, `find-delete`, `go-build`, `go-write`, `nul`, `porcelain`, `push`, `shell-function`, `worktrees`). These are [fixture IDs](eval/fixtures.py). The benchmark never ran these commands and makes no inference about subsequent Codex approvals.

On the same 12 questions, RTK scored **9/12**. The grader found field mismatches in `browser-fail` (browser), `catalog` (callers), `lint` (file_line). All three arms answered from the delivered text alone. No arm could make follow-up calls to recover omitted material.

RTK selects alternate runner formats. The [reporter fixtures](eval/reporters.py) supply equivalent Go test events, Vitest, Playwright and lint JSON, and short pytest output when requested. Git, file and search commands use native tools. These are synthetic comparisons on Pith's target workloads. RTK received no private rollout data. Its binary SHA-256 was `4ee73ed576a0c1a5202d939aad45f80d03e2549f42a5151cbc3f68fd726ecb14`.

## Aggregate real-workload replay

| Family | Pairs | Raw | v3.5.1 | v3.5.1 saved | v4 | v4 saved |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `cat` | 31 | 147,751 | 149,263 | -1.02% | 49,094 | 66.77% |
| `git diff` | 12 | 95,608 | 96,244 | -0.67% | 32,666 | 65.83% |
| `rg` | 9 | 5,212 | 5,698 | -9.32% | 5,311 | -1.90% |
| `gh run view` | 1 | 4,080 | 4,138 | -1.42% | 4,091 | -0.27% |
| `go test` | 16 | 2,271 | 2,271 | 0.00% | 1,979 | 12.86% |
| `npm test` | 1 | 803 | 860 | -7.10% | 411 | 48.82% |
| `gh pr checks` | 2 | 156 | 272 | -74.36% | 160 | -2.56% |
| `go vet` | 6 | 142 | 223 | -57.04% | 213 | -50.00% |
| **Attributable and eligible** | 78 | 256,023 | 258,969 | -1.15% | 93,925 | 63.31% |
| Mixed captures | 321 | 388,809 | 388,809 | 0.00% | 394,181 | -1.38% |
| Attributable plus mixed | 399 | 644,832 | 647,778 | -0.46% | 488,106 | 24.30% |
| No eligible segment | 1,006 | 581,878 | 595,355 | -2.32% | 581,878 | 0.00% |
| **All completed pairs** | 1,405 | 1,226,710 | 1,243,133 | -1.34% | 1,069,984 | 12.78% |

The local reader matched completed command/output pairs by call ID before benchmark collection, discarded duplicates, and required a single static invocation, numeric completion status and untruncated output. It never executed a recorded command. The v3.5.1 adapter and a verified copy of its transform-only binary provided the baseline. Both replay arms charged the same installation path. The candidate used its production rewrite and output selection logic in memory and charged the recovery footer without writing private bytes to a tee or database. The separate `discover --rollouts` report can also attribute multiple commands in one JavaScript block and accepts some captures with unknown status. Its coverage differs from this fixed evaluation.

A capture is attributable when exactly one eligible command can own its output, allowing a silent directory change or inline environment assignment. This includes 45 unchanged results. The 321 mixed captures have no reliable segment boundaries, so they keep their raw output and pay the entire rewrite cost. Including those lowers savings to **24.30%**. The remaining 1006 pairs had no eligible segment. No command text, arguments, host paths, or outputs from the replay appear in this repository.

## Startup and reproduction

All times below are in milliseconds. Each sample includes process creation, stdin, AST rewriting, JSON output and exit. Five command forms rotated across fresh processes. There was no warm-up, sample exclusion or baseline subtraction. A cold process does not imply an empty operating-system page cache.

| Run | CPUs available | Starts | Median | p95 | p99 | Maximum |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Pith gate measurement | 8 | 500 | 2.5784 | 2.8811 | 3.2168 | 5.0477 |
| RTK paired measurement | 8 | 500 | 11.8721 | 13.6084 | 15.3379 | 17.0006 |

The gate run measured the executable without CPU pinning. Pith and RTK alternated first position on each matched pair of starts.

The measured executable was built with go1.27.5 on linux/amd64 and `CGO_ENABLED=0`. Race instrumentation uses the Go race runtime separately. The candidate SHA-256 is `21c26be67e3bed3d11acf594e35fa02cb75a9380b63ac823ad86a0d9e688adad`. See the [machine-readable measurements](eval/results-summary.json) and [reproduction steps](eval/README.md). Paths and timestamps in generated footers can shift token counts slightly.

Validation does not activate the hook. The [manual cutover script](scripts/cutover_codex_hook.sh) verifies the recorded candidate and backs up the three managed files. Review [recovery-file privacy](PRIVACY.md) before installation.
