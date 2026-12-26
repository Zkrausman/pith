# Pith v4 benchmark results

Pith v4.2.0 saved **1,338,658 tokens (98.19%)** on 40 eligible synthetic cases. The synthetic mix overweights large generated files. The pre-v4 replay saved **63.94%** on attributable eligible commands and **19.42%** across all 629 completed pairs.

The raw control ends at the first v4 installation. The full archive through evaluation start **missed the 50% target** with **34.78%** net savings on 163 eligible captures out of 1,532 completed pairs.

## Acceptance gates

| Gate | Required | Measured | Result |
| --- | --- | --- | --- |
| Go race suite | All packages | `go test -race ./...` passed all 15 packages with tests out of 18 packages, uncached | Pass |
| Promptfoo fidelity and safety | ≥35 cases, 100%, under 15 s | 65 cases × 3 arms, 195/195 passed in 12.356 s, 39/39 recovery files verified | Pass |
| Net tokens, synthetic | v4 ≥65%, v3.5.1 <2% | 98.19% vs 0.44% | Pass |
| Local replay | ≥500 completed pairs, ≥50% on eligible volume | Pre-v4 control 63.94% (46 eligible of 629). Full archive 34.78% (163 eligible of 1,532) | Control passes. Full archive **fails** |
| Paired comprehension | ≥12 pairs, v4 ≥ raw, $0 paid API | Raw 12/12, v4 12/12, $0.00 paid API | Pass |
| Cold process | p95 <5 ms | 4.3304 ms over 500 processes without CPU pinning | Pass |

## Track 1 · Raw, v3.5.1 and v4

| Workload | Cases | Raw | v3.5.1 | v3.5.1 saved | v4 | v4 saved |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Compound commands | 8 | 279,855 | 279,855 | 0.00% | 8,773 | 96.87% |
| Tests and lint | 14 | 75,978 | 76,955 | -1.29% | 1,750 | 97.70% |
| Search and reads | 9 | 925,934 | 918,472 | 0.81% | 8,517 | 99.08% |
| Git and GitHub | 9 | 81,567 | 82,120 | -0.68% | 5,636 | 93.09% |
| **All eligible** | 40 | 1,363,334 | 1,357,402 | 0.44% | 24,676 | 98.19% |
| Without the HTML bundle | 39 | 612,280 | 606,288 | 0.98% | 24,479 | 96.00% |
| Without bundle, minified or lockfile reads | 35 | 338,553 | 340,380 | -0.54% | 20,676 | 93.89% |
| Without those reads or dependency patches | 32 | 259,700 | 261,409 | -0.66% | 19,930 | 92.33% |

The last three rows are sensitivity checks, each calculated from the full eligible set. All percentages use the ratio of token totals. Each arm pays for the complete command string plus its delivered output, including wrapper paths and recovery footers. The counter is `tiktoken 0.14.0` with `o200k_base` over the full text. Runtime footer and SQLite estimates are independent of this calculation.

| Arm | Command tokens | Output tokens | Net tokens | Tokens saved |
| --- | ---: | ---: | ---: | ---: |
| Raw | 326 | 1,363,008 | 1,363,334 | 0 |
| v3.5.1 | 2,392 | 1,355,010 | 1,357,402 | 5,932 |
| v4 | 932 | 23,744 | 24,676 | 1,338,658 |

Promptfoo 0.128.0 ran 9 chains, 14 test and lint cases, 9 search and file reads, 12 Git and GitHub cases, and 21 proposal-only safety checks. The hook received real PreToolUse JSON. Bash ran each executable proposal with the inputs returned by that arm. Native Git, rg, grep and cat operated on generated files and a local 30-commit repository. Deterministic executables supplied synthetic test-runner and GitHub output. All workloads and ground truths are in [eval](eval/README.md).

The `git show` source fixture retained symbols and a `git -C repo show` pipeline for reading a line range. The `go.sum` blob triggered the lockfile preview. The commit view still summarized the dependency patch. Recovery checks verified permissions, name digests and SHA-256 equality with the control, including whole-chain reconstruction. Pith preserved exit codes and required failure traces.

The hook left `gh pr view`, `gh run view`, `gh pr list`, `du` and `git branch` untouched. Those five proposals, `go build` and the mutating, porcelain, machine-output and artifact-writing checks ran only through hook inspection. The unwrapped pipeline counted 406 additions in all arms. Short Git status (`-s`, `-sb` and `--short`) stayed unwrapped and byte-exact. The eligible denominator excludes standalone bypasses and proposal-only cases. The chain with Go tests still includes its short status output. Small eligible reads and empty matches still pay their rewrite cost.

## Track 2 · Paired debugging and navigation

Promptfoo ran 24 independent calls through `codex exec --sandbox read-only` using codex-cli 0.180.0-alpha.5.1 and the ChatGPT login. The CLI reported `gpt-6.3-astra`. The provider used an environment allowlist, disabled hooks and shell tools, and passed only the synthetic question, schema and evidence. A deterministic JavaScript grader required the exact fields, types and values. No paid provider or model judge was used.

The 12 pairs cover Go failure diagnosis and warnings, a code change among dependency edits, symbol and caller lookup, a precise source range and recovery path, Playwright, Vitest, lint, pytest, GitHub checks, status and commit history. Raw scored **12/12** and v4 scored **12/12**. This is a single evaluation of these tasks. It cannot establish parity on arbitrary future tasks.

## Pre-v4 replay

| Family | Pairs | Raw | v3.5.1 | v3.5.1 saved | v4 | v4 saved |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `git diff` | 20 | 138,187 | 139,247 | -0.77% | 56,111 | 59.39% |
| `cat` | 24 | 134,105 | 135,239 | -0.85% | 41,659 | 68.94% |
| `rg` | 1 | 518 | 572 | -10.42% | 529 | -2.12% |
| `go test` | 1 | 89 | 89 | 0.00% | 101 | -13.48% |
| **Attributable and eligible** | 46 | 272,899 | 275,147 | -0.82% | 98,400 | 63.94% |
| Mixed captures | 145 | 242,116 | 242,116 | 0.00% | 244,641 | -1.04% |
| Attributable plus mixed | 191 | 515,015 | 517,263 | -0.44% | 343,041 | 33.39% |
| No eligible segment | 438 | 370,701 | 373,565 | -0.77% | 370,701 | 0.00% |
| **All completed pairs** | 629 | 885,716 | 890,828 | -0.58% | 713,742 | 19.42% |

The local reader matched completed command/output pairs by call ID before benchmark collection, discarded duplicates, and required a single static invocation, numeric completion status and untruncated output. It never executed a recorded command. The v3.5.1 adapter and a verified copy of its transform-only binary provided the baseline. Both replay arms charged the same installation path. The candidate used its production rewrite and output selection logic in memory and charged the recovery footer without writing private bytes to a tee or database. The separate `discover --rollouts` report can also attribute multiple commands in one JavaScript block and accepts some captures with unknown status. Its coverage differs from this fixed evaluation.

A capture is attributable when exactly one eligible command can own its output, allowing a silent directory change or inline environment assignment. This includes 13 unchanged results. The 145 mixed captures have no reliable segment boundaries, so they keep their raw output and pay the entire rewrite cost. Including those lowers savings to **33.39%**. The remaining 438 pairs had no eligible segment. No command text, arguments, host paths, or outputs from the replay appear in this repository.

### Full archive through evaluation start

The archive includes the pre-v4 control and later captures. Some later outputs already contain Pith summaries, so replay measures a second pass on those bytes. Both runs use the same selector, costs and eligibility rules. The full archive missed the replay target. The two workloads overlap and their totals must not be added.

| Family | Pairs | Raw | v3.5.1 | v3.5.1 saved | v4 | v4 saved |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `git diff` | 80 | 321,073 | 325,048 | -1.24% | 236,165 | 26.45% |
| `cat` | 48 | 175,532 | 177,962 | -1.38% | 83,350 | 52.52% |
| `git show` | 25 | 52,755 | 54,080 | -2.51% | 37,498 | 28.92% |
| `grep` | 2 | 1,704 | 1,812 | -6.34% | 1,726 | -1.29% |
| `rg` | 7 | 1,501 | 1,839 | -22.52% | 1,578 | -5.13% |
| `go test` | 1 | 89 | 89 | 0.00% | 101 | -13.48% |
| **Attributable and eligible** | 163 | 552,654 | 560,830 | -1.48% | 360,418 | 34.78% |
| Mixed captures | 297 | 671,505 | 671,505 | 0.00% | 677,133 | -0.84% |
| Attributable plus mixed | 460 | 1,224,159 | 1,232,335 | -0.67% | 1,037,551 | 15.24% |
| No eligible segment | 1,072 | 1,935,674 | 1,946,207 | -0.54% | 1,935,674 | 0.00% |
| **All completed pairs** | 1,532 | 3,159,833 | 3,178,542 | -0.59% | 2,973,225 | 5.91% |

## Startup and reproduction

All times below are in milliseconds. Each sample includes process creation, stdin, AST rewriting, JSON output and exit. Five command forms rotated across fresh processes. There was no warm-up, sample exclusion or baseline subtraction. A cold process does not imply an empty operating-system page cache.

| Run | CPUs available | Starts | Median | p95 | p99 | Maximum |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Pith gate measurement | 8 | 500 | 2.8857 | 4.3304 | 4.9033 | 5.7090 |

The gate run measured the executable without CPU pinning.

The measured executable was built with go1.27.5 on linux/amd64 and `CGO_ENABLED=0`. Race instrumentation uses the Go race runtime separately. The candidate SHA-256 is `ba9303c09f71083c09e73466b14f117e3b9204249ce3d782fe7d41cd2c101de1`. See the [machine-readable measurements](eval/results-summary.json) and [reproduction steps](eval/README.md). Paths and timestamps in generated footers can shift token counts slightly.

Validation leaves the live hook unchanged. The [manual cutover script](scripts/cutover_codex_hook.sh) verifies the recorded candidate and backs up the files it replaces. Review [recovery-file privacy](PRIVACY.md) before installation.
