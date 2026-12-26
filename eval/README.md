# Reproducing the v4 measurements

The [published report](../BENCHMARK_RESULTS.md) and [JSON receipt](results-summary.json) contain synthetic case metrics and aggregate replay counters. You can check their arithmetic and consistency from the repository root without a model, a local archive or an installed Pith.

```sh
python3 -B eval/report.py --check
```

## Prepare a local run

Use Linux, Bash, Git, ripgrep, grep, Go 1.27.5, a race-capable C toolchain, Python 3.11 or later, Node.js 24 and npm. The measured executable is pure Go. The race detector separately requires CGo. Track 1 requires the v3.5.1 executable and `~/.pith/hooks/codex/pre_tool_use_pith.py` read-only. The executable defaults to `~/.pith/bin/pith`. After a v4 cutover, set `PITH_EVAL_LEGACY` to the absolute path of a verified executable copy of the v3.5.1 backup. Leave the live installation in place. Track 2 needs Codex CLI with a ChatGPT login. Confirm that `codex login status` reports ChatGPT.

From the repository root, build exactly the binary the replay and race scripts will verify. Set up a private results directory outside the checkout and initialize the offline vocabulary cache before timing.

```bash
set -eu
umask 077
run_dir="$(mktemp -d /tmp/pith-measure.XXXXXXXX)"
export PITH_EVAL_HOME="$HOME"
export PITH_EVAL_RESULTS="$run_dir/results.json"
export PITH_STORAGE_PATH="$run_dir/store" PITH_TEE_DIR="$run_dir/tee"
unset OPENAI_API_KEY GOOGLE_API_KEY ANTHROPIC_API_KEY GEMINI_API_KEY CODEX_API_KEY
CGO_ENABLED=0 go build -mod=readonly -buildvcs=false -trimpath -ldflags='-s -w' -o ./pith .
python3 -m venv "$run_dir/venv"
source "$run_dir/venv/bin/activate"
python3 -m pip install -r eval/requirements.txt
python3 -c 'import tiktoken; tiktoken.get_encoding("o200k_base")'
```

Use an existing Promptfoo 0.128.0 installation by setting `PROMPTFOO_BIN` to its absolute executable and `NODE_PATH` to its `node_modules` directory containing Acorn. Otherwise run `npm --prefix eval install --no-audit --no-fund --no-package-lock`. No global installation is required. Tool setup and the first vocabulary download are outside the measured interval.

## Run the checks

Run the four commands sequentially so that one process writes the receipt at a time. Run latency separately from compilation or other heavy work. Record the cutoff before starting the evaluation to exclude evaluation commands from the replay.

```bash
cutoff="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
npm --prefix eval run eval:race
npm --prefix eval run eval:fast
npm --prefix eval run eval:llm
npm --prefix eval run eval:latency
python3 -B scripts/bench_local_rollouts.py --before "$cutoff" > "$run_dir/replay.json"
npm --prefix eval run eval:report -- --replay "$run_dir/replay.json"
python3 -B eval/report.py --check
```

- **Race.** `race.py` compares a fresh stripped build to the measured binary and runs `go test -race ./...` with `-count=1` in an isolated home. It checks the passing package list against `go list`.
- **Fast.** Promptfoo drives three providers over a private Unix socket. The Python fixture service reuses one `o200k_base` encoder and starts the actual baseline hook, candidate hook and returned Bash commands. The raw command is executed once per case. Mutating and machine-output proposals stop at hook inspection in all arms. The timer covers fixture construction, Promptfoo startup, real providers, grading and result collection. The JavaScript checks in `assert.cjs` read the captured bytes and recovery files before temporary cleanup.
- **Paired.** The `exec:` provider starts a fresh `codex exec --sandbox read-only` for each task and arm. The CLI uses its ChatGPT session, ignores user configuration and disables hook and shell tools. No API keys are inherited. Only the synthetic prompt, schema and evidence go to the model. Each output must parse as JSON and match the schema and every ground-truth field. The run uses subscription capacity. It refuses API login and has no paid fallback.
- **Latency.** Each sample measures a cold process from launch to exit, including stdin, stdout, and scheduling delays. The five commands all require rewrites. No sample is discarded. The script rejects stderr, missing rewrites or storage side effects. A controlled Linux measurement can use `taskset -c 0 npm --prefix eval run eval:latency` to keep parent and children on one CPU. The receipt records the number of available CPUs. Use separate `PITH_EVAL_RESULTS` files to compare conditions. Pass a separate gate measurement to the report with `--latency`, an additional busy-host receipt with `--busy` and a comparison on one CPU with `--pinned`. The run labeled as the gate measurement is the only one used for the threshold.
- **Replay.** The local reader accepts single literal commands paired with completed structured results in current or archived sessions. It parses JavaScript with Acorn without evaluating it. The selector receives captures through pipes and applies the same Go selection logic without tee or telemetry writes. The baseline uses its transform-only path. Never pipe a private rollout to a model or commit a raw replay. Only fixed family names, counts and tool fingerprints can enter the public replay section.
- **Report.** `report.py` checks the metrics and matching digests before regenerating both public files. The aggregate gate includes eligible commands with unchanged output. Historical mixed captures lack per-segment output boundaries. They are charged wrapper overhead, retain their full output, and appear in separate mixed and whole-corpus totals. The validation suite never runs the cutover script. To exercise the negative cases and synthetic rollout reader, run `(cd eval && python3 -B -m unittest -v test_validation)`.

The generated runner transcripts and temporary repositories are synthetic. Test runners and GitHub CLI are deterministic fixture executables. Git history, filesystem reads, regex matching, shell evaluation, hooks, native process handling, tokenization, Promptfoo, and paired Codex calls run for real. Track 1 charges actual paths, including the v3.5.1 backup path when selected. The two private replay arms use the same installation path for their simulated rewrites. Only the verified v3.5.1 copy runs the legacy transformation. Rewriting paths, tee timestamps, host load and model variation can move the results between runs.

### Replaying an archive after installing v4

The v4.2.0 report shows two overlapping workloads. The ordinary run through evaluation start includes outputs already shortened by the installed hook. The first-pass control uses **all** completed pairs before the initial v4 installation, using the creation time of the original v3.5.1 backup. Verify that timestamp against the first cutover. A later copy or binary refresh can have a different timestamp. Both runs include unchanged results and use the same 500-pair and 50% thresholds.

Keep the ordinary `replay.json` above, including when its standalone report fails the replay gate. To reproduce the separate control, set `first_v4_cutover` to the original UTC installation time and use the same binary and results directory.

```bash
python3 -B scripts/bench_local_rollouts.py --before "$first_v4_cutover" > "$run_dir/preinstall.json"
npm --prefix eval run eval:report -- --replay "$run_dir/preinstall.json" --current-replay "$run_dir/replay.json"
python3 -B eval/report.py --check
```

`--replay` supplies the gate measurement. `--current-replay` adds the full-archive comparison and its verdict. The report checks both sets of counters and fingerprints. A passing first-pass result does not establish 50% savings on the current archive.

## Optional RTK comparison

Put the checksum-verified [RTK 1.4.0 executable](https://github.com/rtk-ai/rtk/releases/tag/v1.4.0) on `PATH`. No hook installation or `rtk init` is needed. To run the comparison, start with a fresh private receipt and run the following sequence after the setup above.

```bash
cutoff="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
npm --prefix eval run eval:race
npm --prefix eval run eval:fast
npm --prefix eval run eval:rtk
npm --prefix eval run eval:llm -- --rtk
npm --prefix eval run eval:latency -- --rtk
python3 -B scripts/bench_local_rollouts.py --before "$cutoff" > "$run_dir/replay.json"
npm --prefix eval run eval:report -- --replay "$run_dir/replay.json"
python3 -B eval/report.py --check
```

The optional run keeps the original three-arm time limit separate. It runs the same raw control and `rtk hook codex` on every fixture in Promptfoo. Both hooks receive the [documented Codex permission mode](https://github.com/rtk-ai/rtk/blob/v1.4.0/hooks/codex/README.md) `default`. Each arm has an isolated home. The harness disables RTK telemetry and never gives it local rollout data.

RTK can request JSON or short tracebacks. [reporters.py](reporters.py) generates the corresponding formats from the same synthetic test facts. An unsupported reporter or a missing capture aborts evaluation. The harness records any differing RTK exit codes as failed assertions and retains those cases in the denominator. The report checks the two raw controls and requires the same RTK binary throughout. The Pith acceptance gates stay independent.

The comprehension run uses 36 independent subscription calls, one per arm and question. All receive the same schema and grading criteria. The source question also requires an exact printed recovery path when present. No arm can retrieve additional context. The latency run alternates launch order for each of 500 paired hook inputs.
