# Explicit completed-command caller

`capture_command.py` is an opt-in Linux wrapper for one direct command. The caller supplies both the command and the absolute path to a Pith v3.0.7 Linux amd64 binary. The wrapper verifies Pith's pinned SHA-256, captures the command's stdout, stderr, native status, and settlement, then runs Pith's transform on stdout and returns one bounded JSON packet. Raw streams and receipts stay in a private directory under `/tmp` and are referenced by the packet.

From the repository root:

```sh
python3 integrations/codex/capture_command.py \
  --cwd /absolute/path/to/project \
  --pith-binary /absolute/path/to/pith-linux-amd64 \
  --timeout-seconds 120 -- /usr/bin/node /absolute/path/to/vitest.mjs run
```

The Pith executable must match SHA-256 `ce8b2d3888e533bb237f5469e1815ee1c542121fcb0aed2142cc07f7e7e2ba98` and source commit `bbe9fc5e05cbd20a9be2e1d98f23894fc46ff186`. The pinned parser source is [`pkg/parser/vitest.go` at that commit](https://github.com/Zkrausman/pith/blob/bbe9fc5e05cbd20a9be2e1d98f23894fc46ff186/pkg/parser/vitest.go). The caller accepts only an absolute native Linux ELF executable; script launchers and PATH lookup are unsupported. It runs the child argv without a shell, hooks, global interception, or a background service. Commands that detach or create another session are outside its coverage.

This caller does not intercept the desktop app's internal command paths, code mode, hosted tools, or other dot/tool routes. A successful invocation demonstrates only that this selected command was captured and transformed before the wrapper returned its packet. App-origin execution and whole-turn delivery require separate evidence.

## Capture and delivery

The wrapper stores stdout and stderr as separate byte files in a new mode-0700 directory under `/tmp`; files and receipts use mode 0600. The receipt binds argv, canonical working directory, resolved command identity, raw stream sizes and hashes, helper identity, Pith identity, transform status, and delivery envelope.

Capture limits are 1 MiB stdout and 256 KiB stderr. Pith receives stdout, the command name rendered from argv, and the native exit code. It runs once with `rawBypass:false`, `telemetryEnabled:false`, private `HOME` and `PITH_STORAGE`, and no `enabledParsers` field. Timeout, cancellation, overflow, missing EOF, invalid UTF-8, or uncertain process-group cleanup prevents a successful selection. Command stderr is retained separately and is not sent to Pith or repeated in the packet. Proxy, API-key, and other inherited environment values are not passed to the child.

The native exit code is preserved when known; signals, timeout, cancellation, overflow, and unknown status remain explicit. Cancellation is checked before each launch and remains latched through validation, evidence writes, receipt creation, and publication. A cancellation clears the selection and its reduction claim before publication. If receipt persistence fails, the wrapper publishes no selection or reduction claim. Once stdout publication starts, it never appends a second JSON packet. `publication.json` records bytes written and delivery uncertainty; cancellation during final status persistence is recorded there and returns status 125.

`deliveryComparison` compares the complete selected JSON packet, including its terminating newline, with an equivalent packet containing raw UTF-8 stdout and the same status and evidence references. It measures packet bytes, not model tokens or total interaction size. Failed or missing selection cannot claim a reduction; passthrough can be equal to or larger than raw output.

## Native Codex PreToolUse

The automatic Bash hook runs `pith hook codex` once. It consumes one PreToolUse JSON event and returns an allow response. A change adds `updatedInput` with all original tool options and the rewritten command. An unchanged proposal omits `updatedInput`. The explicit Python capture example above is independent of this hook.

### Command policy

`pith rewrite -- '<command>'` prints the same Bash source that the hook proposes. The `mvdan.cc/sh/v3/syntax` parser locates top-level calls across `&&`, `||` and `;`. Only the wrapper prefix is inserted. Literal environment assignments and `cd` keep their positions. Complex shell expressions, background jobs and unrecognized arguments that require shell expansion are skipped.

If the syntax tree contains a function declaration, the whole script stays with Bash. For example, `git() { echo custom; }; git status` must invoke the function. The hook cannot see functions inherited from another shell or loaded dynamically. Use `PITH_RAW=1` when relying on those definitions.

- Eligible programs include Go test and vet, supported linters, npm test scripts, Vitest, Playwright, pytest, native searches, file reads, directory listings and selected Git and GitHub views. See the [central policy](../../pkg/rewrite/allow.go).
- `go build` and short Git status (`-s`, `-sb`, `--short`) stay with the shell. The prefix previously cost more than these captures saved.
- Pipeline producers, shell interpreters, mutators, porcelain and machine-output flags, and redirects to files are skipped. A final ordinary search consumer may be wrapped. A standalone `2>&1` may be wrapped.
- `pith exec -- <program> [args...]` rechecks the final argument list and launches the executable directly. Rejected arguments return 126. Missing executables return 127. Tests can run project code. Only trust the wrapper where you trust the project and executable search path.

### Captures and exact output

A terminal on stdout or `PITH_RAW=1` selects direct execution. Otherwise stdout and stderr share a single capture. The wrapper preserves numeric status and propagates Unix signal termination. A signal returns the captured prefix uncompressed. After 32 MB the wrapper streams the whole capture raw.

The native parsers preserve diagnostic lines on failed tests, group search hits, outline source longer than 200 lines, limit generated bundles and summarize large diffs. A shortened result must save at least 80 bytes and 15% including the footer, and reduce the estimated tokens. The full combined capture must be saved first. Read its footer path with `cat` for exact bytes, or request a range from the original file with `sed -n '620,626p' ledger.go`. These files are private and unredacted. See [privacy and retention](../../PRIVACY.md).

### Offline discovery

The automatic hook has no storage side effects. `pith exec` records aggregate counters after execution. `pith gain` charges the output and an estimate of the actual quoted prefix, including its trailing space. `pith discover` shows these totals grouped by `family`, `parser` and `decision_reason`. Old v4 rows retain their previous counts and start with zero measured rewrite tokens.

Use `pith discover --rollouts` to inspect existing Codex sessions. `--days N` selects the last N 24-hour periods by call timestamp. `--limit N` controls rows per table and defaults to ten. The scanner walks local JSONL under `~/.codex/sessions/`, pairs calls with results by `call_id` and counts each pair once. It parses `shell_command`, `exec_command` and literal `tools.exec_command` calls in code-mode JavaScript, including separate results and ordered arrays. No recorded code runs.

1. **Unparsed families** use a bounded vocabulary of programs and subcommands. Unknown names fall under `other`. The table shows calls, total output tokens, nearest-rank p95 size, known nonzero exits and unknown exits.
2. **Blockers** count the entire recorded stream once. Pipelines and combined commands take priority over individual segment flags. The six labels are `pipeline`, `multi_segment_mixed`, `redirection`, `expansion_or_glob`, `preamble` and `unlisted_flag`. A blocker identifies an attribution or policy boundary. It is never permission to wrap a command.
3. **Underperforming parsers** rank by raw tokens in unchanged, below-threshold or net-negative results. An input qualifying twice counts once. The other columns show total raw and delivered costs and signed net savings for the family. Empty outputs can incur a prefix cost. `replay` runs the production selector in memory and counts the would-be footer and prefix. `native` uses the stored lifetime estimates, unaffected by `--days`. The sources can overlap.

Rollout token counts use full `o200k_base` output after removal of the tool envelope. Plain JavaScript `.output` captures lack an exit code. Replay includes them only if success and failure produce the same decision and bytes. Dynamic scripts, ambiguous output order, incomplete or visibly truncated captures and already shortened output cannot establish a raw baseline. They can be skipped. A single JSONL record over 64 MiB is skipped without losing later records. The [acceptance replay](../../eval/README.md) uses a separate, stricter corpus with known exits.

### Installation and rollback

For a fresh Linux or macOS setup, `pith --hooks` installs the running executable at `~/.pith/bin/pith` and manages the `^Bash$` handler in `~/.codex/hooks.json`. This command does not migrate existing rules. Review trust in Codex `/hooks` yourself.

For an existing managed v3.5.1 setup with 26 legacy allow rules, review [the validation report](../../BENCHMARK_RESULTS.md) and [the cutover script](../../scripts/cutover_codex_hook.sh) first. Leave the old setup in place until you choose to switch. From the repository root, the manual command is `./scripts/cutover_codex_hook.sh`. It needs the measured `./pith`, the recorded validation results, a local Go toolchain and a populated Go module cache. It does not download packages or grant hook trust.

The cutover checks all six gates, matching binary fingerprints, the managed Bash handler and the precise legacy rule form. It backs up the executable, hook settings and default rules beside each original before replacing anything. It changes one handler and replaces the 26 matching rules with one `prefix_rule` for the installed binary and `exec`. The old adapter stays on disk for rollback. Other handlers, unrelated default rules and `safety.rules` are left alone.

For an **existing v4 installation**, run the same reviewed command with a newly measured candidate and receipt. It requires exactly one recognized Bash handler and the matching `exec` rule. It backs up only `~/.pith/bin/pith`, rechecks both configuration snapshots and atomically renames the replacement. Neither `hooks.json` nor `default.rules` is rewritten, preserving the trusted handler and its `trusted_hash`. An identical executable produces no new backup. An unexpected handler, rule, legacy binary or failed receipt stops the refresh.

The installer rechecks file identity, mode and contents before each rename and attempts rollback on a detected failure. Each rename is atomic, but a crash can interrupt the v3 migration sequence. An unrelated writer can still change a file between the final check and rename. For rollback, pause affected callers, compare the printed backups with the current files and preserve intervening edits. Restore only the binary after a v4 refresh. After a v3 migration restore all three files together and review hook trust again.

To uninstall, remove only the Pith-managed Bash handler and its `exec` allowance. Keep the binary if other integrations use it.

## Focused tests

Run from this directory:

```sh
python3 -B -m unittest -v test_capture_command.py
```

The Python tests cover the explicit caller with mocked process and publication results. From the repository root, `go test -race ./...` covers the native hook, command policy, runner, recovery, accounting and installer. The [evaluation suite](../../eval/README.md) exercises the compiled binary.
