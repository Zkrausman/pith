# Privacy, recovery and telemetry

## Native Codex execution

`pith hook codex` and `pith rewrite` inspect the proposed command locally. They do not execute it, record a proposal, or open the database. The native command itself still has its usual access to files, environment variables and the network.

When `pith exec` shortens a capture, the footer identifies a **local, unredacted copy of combined stdout and stderr**. This can include credentials or private source code. Recovery is enabled on this path even when diagnostic logging is off. Paths default to `~/.pith/tee/<unix-ms>-<sha256-prefix>.log`. Set `PITH_TEE_DIR` to choose a private directory. On supported Unix systems the directory must be owned by the user with mode `0700` and files are created with mode `0600`. The ring retains at most 64 managed files and 32,000,000 bytes. Eviction happens on write. No time-based expiry or secure erasure is promised.

Use `PITH_RAW=1` to bypass capture. A terminal, a failed recovery write, or a capture larger than the ring budget also delivers native output. `pith reset --all` does not remove the separate recovery directory. Delete individual recovery files when no longer needed.

Native SQLite accounting is local and best effort. The `native_totals` table records fixed family, parser and reason labels, execution counts, exact byte totals, estimated input, output and wrapper tokens, added wrapper bytes and elapsed command milliseconds. It contains no arguments, output, recovery paths or per-invocation timestamps. `pith gain` charges output plus wrapper tokens. The additive `rewrite_tokens` migration initializes old rows to zero because the prefix text was never retained. Legacy JSONL export and sync omit native totals.

Native accounting uses `PITH_STORAGE_PATH`, then `PITH_STORAGE`, then `~/.pith`. A saved legacy `storage_path` can point to a different database. In this case `gain` and `discover` include a read-only snapshot of the separate native counters. They check file identity to avoid counting aliases twice and never copy rows between stores. Setting only `PITH_STORAGE_PATH` restricts both reports to that store. A reset remains scoped to the selected database.

## Offline discovery

Only `pith discover --rollouts` reads local Codex session JSONL. The scanner parses static commands and outputs in memory, ignores symlink entries, and opens existing native counters read-only. No JavaScript or shell is evaluated. It creates no database, recovery files, history entries or sample index. Output is limited to normalized labels, decision counts and aggregate token measurements. Neither the command text, arguments, file paths, call IDs nor the captured output are printed. Even aggregate tool usage can be sensitive. Review it before sharing.

`--days` limits replay by the call timestamp. Native aggregates span the lifetime of the counters. The views may overlap and should not be added. The separate legacy `discover --details` option shows bounded redacted command history and cannot be combined with rollout discovery.

## Legacy diagnostics

Diagnostic command and output logging for the older CLI is **disabled by default**. To opt in, set `snag_logging` to `true` in `config.json`. Heuristic redaction can miss sensitive values. Logs are owner-only and rotate at 1 MiB with one prior file. `pith reset --all` removes telemetry and both diagnostic logs from the selected store.

## Legacy execution accounting

Telemetry remains default-enabled on existing CLI entry points. Pi transform
requests can explicitly set `telemetryEnabled: false`; this is honored before
storage creation or migration. Go `OptimizeHook` callers must explicitly enable
telemetry. Existing consent controls and diagnostic-log opt-in are unchanged.

Execution accounting includes one fixed `decision_reason` value: `transformed`,
`protected_passthrough`, `unsupported_parser`, `rejected_non_reduction`, or
`unknown`. It describes an existing processing decision, not personal analytics
or a free-form explanation. Legacy, missing, and invalid reasons are `unknown`;
Pith does not infer reasons from historical commands or output.

Legacy execution history can retain command metadata with best-effort credential redaction. Initializing the legacy store migrates away the old `original_content` and `compressed_content` columns and their output search index. Search covers command metadata only. Legacy JSONL exports keep both output fields empty for compatibility. Imported output is discarded. Migrating the schema does not erase copies in external backups.

## Network behavior

Update checks use anonymous requests to the public GitHub Releases API and never read `GITHUB_TOKEN` or invoke `gh auth`. `pith audit anomalies --diagnose` sends bounded, redacted diagnostic snippets to Gemini only when you also pass `--allow-external-ai`; without that flag no data is sent. The local dashboard bundles its JavaScript, CSS, and fonts and makes no browser requests to third-party CDNs.


## Evaluation

The optional paired evaluation sends only synthetic questions and evidence to Codex using the local ChatGPT login. A generated temporary recovery path can be part of a synthetic question. The real rollout replay is separate, local and model-free. It exchanges data in memory over pipes, never reruns a recorded command, and reports only fixed family labels, integer totals and tool fingerprints.
