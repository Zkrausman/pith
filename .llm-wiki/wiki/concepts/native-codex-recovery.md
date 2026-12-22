# Native Codex execution and recovery

Pith v4.1.0 replaces the automatic Python adapter with a stateless `pith hook codex` process. `pkg/rewrite` parses Bash, then inserts an absolute executable prefix at literal command offsets. The same command-family check runs after shell expansion in `pith exec`. Pipeline producers, machine-readable flags, file writers and unsupported syntax stay with Bash. A caller can use `PITH_RAW=1` for direct execution.

Only the native execution path can promise recovery. The child writes to a single combined capture. Publishing a shortened result requires a private copy of the exact bytes, a footer, at least 15% and 80 bytes saved, and lower estimated token use. `pkg/tee` locks the local directory and evicts managed files past 64 files or 32 MB. The separate SQLite table contains aggregate counters. The older Pi transform has no such recovery channel and keeps its existing preservation decisions.

Use [the evaluation guide](../../../eval/README.md) for real Promptfoo comparisons and [the report](../../../BENCHMARK_RESULTS.md) for denominators. Mixed historical outputs cannot reliably be split across Bash segments. Replay never executes recorded commands and leaves mixed output untouched while charging wrapper cost.

The [manual migration](../../../scripts/cutover_codex_hook.sh) requires matching validation fingerprints, an identified legacy hook and 26 managed rules. It backs up the executable, hooks and default rules before replacement. Trust, activation, release and publication remain separate decisions.
