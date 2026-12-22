# Native Codex execution and recovery

An executable launched by `pith exec` cannot resolve a Bash function. Check the entire script for `syntax.FuncDecl` before inserting any prefix. A conditional declaration can affect later calls. Offline discovery classifies a definition followed by one known command as a preamble and skips the function body.

Pith v4.1.0 replaces the automatic Python adapter with a stateless `pith hook codex` process. `pkg/rewrite` parses Bash, then inserts an absolute executable prefix at literal command offsets. The same command-family check runs after shell expansion in `pith exec`. Pipeline producers, machine-readable flags, file writers and unsupported syntax stay with Bash. A caller can use `PITH_RAW=1` for direct execution.

Only the native execution path can promise recovery. The child writes to a single combined capture. Publishing a shortened result requires a private copy of the exact bytes, a footer, at least 15% and 80 bytes saved, and lower estimated token use. `pkg/tee` locks the local directory and evicts managed files past 64 files or 32 MB. The separate SQLite table contains aggregate counters. The older Pi transform has no such recovery channel and keeps its existing preservation decisions.

Use [the evaluation guide](../../../eval/README.md) for real Promptfoo comparisons and [the report](../../../BENCHMARK_RESULTS.md) for denominators. Mixed historical outputs cannot reliably be split across Bash segments. Replay never executes recorded commands and leaves mixed output untouched while charging wrapper cost.

The optional RTK comparison uses `permission_mode=default` and provides structured runner formats on request. The comparison must have the same raw workload digest, exit statuses and token counts as the primary suite. Compare both individual cases and total token volume because the large generated file reads carry disproportionate weight. Keep RTK out of private replay.

Build with the toolchain selected by `go.mod`. Update `modernc.org/sqlite` and its exact `modernc.org/libc` dependency together as documented in [third-party notices](../../../THIRD_PARTY_NOTICES.md). Rebuild before repeating all six gates. The configuration UI uses Bubble Tea v2 key presses and paste messages. A first explicit save creates the private settings directory.

## Net savings and parser opportunities

Only `exec` records native totals. The hook remains stateless and there is no PostToolUse callback. `gain` charges both output tokens and `EstimateBPE(rewrite.Prefix(executable))`. The additive SQLite migration leaves unmeasured historical prefix charges at zero. A negative result remains visible even when there are no raw output tokens. Both Go builds and short Git status had negative results on the original replay and are excluded from the command policy.

`discover` reports native totals by family, parser and decision. [Offline discovery](../../../integrations/codex/README.md#offline-discovery) uses Bash and JavaScript syntax trees and the full `o200k_base` counter. Multi-call blocks count once per associated result, with no second charge for a duplicate call ID. Mixed shell captures are counted once under a blocker. Source-specific counts must remain separate because lifetime native estimates can overlap the replay. The release benchmark uses its own stricter frozen sample and only numeric exits.

Before comparing totals, check whether legacy `storage_path` differs from the native directory. Native reporting reads the second store as a bounded snapshot and checks database identity before combining results. Never redirect the live store to make a benchmark pass. Use isolated environment paths for validation.

## Manual upgrades

The [manual migration](../../../scripts/cutover_codex_hook.sh) requires matching validation fingerprints. A recognized legacy handler and 26 rules require backups of the executable, hooks and default rules. A valid native handler with one exact `exec` allowance requires only a binary backup and an atomic rename. Recheck both configuration snapshots and leave hook bytes, file identity and trust intact. Keep the v3 executable backup for `PITH_EVAL_LEGACY`.

Review the [cumulative notes](../../../docs/release-notes/v4.1.0.md) and [publication runbook](../../../docs/releases.md) before merging. The local validation digest identifies the measured build. Each hosted package has its own smoke check and the tag workflow verifies the signed manifest for the three distribution binaries. Trust, merge, publication and local installation remain separate decisions.
