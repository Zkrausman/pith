# Wiki Update Log

## 2026-12-22

- Preserved Bash function resolution after [review](https://github.com/Zkrausman/pith/pull/500#discussion_r5011256693). The new synthetic guard brings the [six-gate workload](../../BENCHMARK_RESULTS.md) to 58 cases alongside 12 paired questions and 1,405 completed replay pairs. The release sequence is a checked squash merge, a fresh tag, verification of the published assets and a receipt-validated binary refresh.
- Prepared the [v4.1.0 release notes](../../docs/release-notes/v4.1.0.md) for PR [#500](https://github.com/Zkrausman/pith/pull/500). Added [offline parser discovery, net prefix accounting and binary-only refresh](concepts/native-codex-recovery.md), retired two loss-making wrappers, and moved the native macOS job to `macos-15`.
- Refreshed v4.1.0 dependencies and the configuration UI. Added a [matched RTK comparison](../../BENCHMARK_RESULTS.md#rtk-comparison) with independent exit checks, paired comprehension grading and alternating cold starts. The [native integration notes](concepts/native-codex-recovery.md) record the SQLite compatibility requirement and replay boundary.
- Documented the v4.1.0 [native Codex execution and recovery](concepts/native-codex-recovery.md) path, its bounded local retention, private replay and separate manual cutover.

## 2026-10-07

- Conservative Git/test/coverage parser fallbacks now return the captured bytes instead of unsupported success, completion, or aggregate 100% claims. Structured-looking captures stay out of line-summary extraction, including malformed JSON; Git captures without recognized human context retain machine-readable whitespace. Empty porcelain bytes remain empty and do not establish whole-worktree cleanliness. Pi attributes unchanged fallback output as passthrough before mandatory redaction. Synthetic registry, hook, and compiled native CLI regressions cover empty, whitespace, unknown, malformed JSON, nonzero status, redaction, and recognized-summary controls. Existing truncation and surface privacy policies are unchanged. Patch version: v3.0.5; no tag, release, or installation is implied.

- Normal wrapped execution now preserves the complete captured stdout followed by stderr whenever `cmd.Run` returns an error, including nonzero status, signal termination, and startup errors. Parser selection and Middle-Out truncation are bypassed with existing `protected_passthrough`, no parser, passthrough true, and equal token estimates. Successful commands keep their existing compression behavior, including keyword handling; raw mode, numeric status/Cobra diagnostics, shell execution, and opt-in diagnostic logging remain unchanged. Runner and compiled-entrypoint fixtures cover silent failures, misleading success text, long late diagnostic context, Unicode and final newlines. This only protects bytes captured by Pith, not upstream tool output or original stream interleaving. Patch version: v3.0.4; no tag, release, or installation is implied.

- Release publication now requires reviewed version-specific notes before any remote call, supplies the exact text to new-draft creation, and compares body equality at the numeric-ID draft and public checks. Repository-owned nonsymlink paths, UTF-8, matching headings and nonblank bodies are tested alongside rejection before remote writes. The first-v3 cumulative notes live in `docs/release-notes/v3.0.3.md`, outside the unchanged six-asset set. No binary, build input, signature gate, credentials, permissions, tag, or publication authorization changes; the source version remains v3.0.3.

- Normal Middle-Out truncation now discloses each omitted source segment, including one-line gaps before or between hot windows, without duplicating or reordering retained lines. Gap counts use the actual retained-window start. A final newline terminates the final line instead of consuming an extra tail slot; actual blank lines still count and retained bytes are preserved. Deterministic tables, exhaustive hot-line placements, and compiled-entrypoint fixtures cover boundaries and raw passthrough. Existing keywords, context width, marker formats, numeric exit status, raw bypass, shell/stream behavior, and telemetry/privacy are unchanged. Compression remains lossy; upstream omission handling and independent stream fidelity are separate work. Patch version: v3.0.3; no release or installation is implied.

- Explicit `pith raw` now uses `Runner.RunRaw` to bypass both parser dispatch and head/tail/hot-zone truncation. `RunWithOptions(skipParsing=true)`, disabled parsers, and normal parser compression retain their previous truncation behavior. The raw contract is complete captured stdout followed by stderr on Pith's stdout, preserving bytes without claiming original stream destinations or interleaving. Existing CLI diagnostics, child exit status, shell behavior, telemetry, and privacy policies remain unchanged. Deterministic runner and compiled-entrypoint fixtures cover above-limit output, UTF-8, trailing newlines, empty output, and misleading failure text. Patch version: v3.0.2; no release or installation is implied.

- Preserve normal numeric child exit statuses at `main.go`'s process boundary using `errors.As`, including wrapped exit errors. Generic CLI failures and Unix signal termination retain status 1; no signal forwarding, parser, stream, telemetry, or startup policy changes. Regression fixtures compile the shipped `main.go` entrypoint and a deterministic helper, exercise normal/raw routes with statuses 0, 1, 2, 7, 42, and 127, and keep configuration and databases synthetic. Linux full tests and Windows focused CLI tests validate the change in CI. Patch version: v3.0.1; no release or installation is implied.

## 2026-10-06

- Linked the public [EmbeddingGemma 2 feasibility proposal](https://github.com/Zkrausman/Squire/blob/3335ba528b9af884c9ff17c6e6af40c43579a46e/docs/proposals/embedding-gemma-integration.md) from the roadmap and knowledge index. Offline-only experiment scope, explicit sample permission and output-fidelity prerequisites remain proposed; no implementation, inference or benchmark was performed.

- Added a source-reviewed [output-fidelity regression roadmap](../../docs/output-fidelity-regressions.md), based on commit `6939184b197085c2e3d2dd484e169123fb7a70c6`. Priorities cover CLI exit codes, child-stream fidelity, late failures, complete inventories/counts, honest omissions, raw passthrough, and unsupported parser output. Existing Jest `total` summaries are recognized; successful empty Git porcelain output has valid command semantics. Proposed cases remain unexecuted and implementation is pending.

## 2026-09-16

- **retro**: {"category":"release","slug":"pith-windows-gcc-emutls-release-failure","title":"Windows GCC emutls release failure"}
- **retro**: {"category":"release","slug":"pith-v241-release-gate","title":"Pith v2.4.1 release gate"}
- **retro**: {"category":"deployment","slug":"pith-local-upgrade-merged-aidev-153","title":"Pith local upgrade to merged AIDEV-153"}
- **retro**: {"category":"testing","slug":"pith-provenance-count-semantics","title":"Pith provenance count semantics"}
- **observe**: {"relevance":"medium","slug":"obs-2026-09-16-aidev-153-recovery-restarted-in-pith-worktree","title":"AIDEV-153 recovery restarted in Pith worktree"}


## 2026-10-07 — Composite Git capture validation

- Reproduced shortened-date panics and partial-summary invention with synthetic Git captures.
- Validate complete default-format commit records before composite/GitShow compression; preserve original captures on unsupported/incomplete shapes and preserve non-commit GitShow output.
- Retain Pi redaction/passthrough and supported simple commit/diff behavior; leave GitStatus inventories and frozen trial PRs unchanged.
- Add parser/registry, Pi, and packaged CLI fixtures; patch version v3.0.6. No tag, release, installation, or source/provider benchmark.
- Contract: [Composite Git capture preservation](/concepts/composite-git-preservation.md).
