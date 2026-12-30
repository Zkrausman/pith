# Pith: Token-Optimized CLI Proxy

[![CI and Release](https://github.com/Zkrausman/Pith/actions/workflows/test.yml/badge.svg)](https://github.com/Zkrausman/Pith/actions/workflows/test.yml)
[![License: Apache-2.0](https://img.shields.io/badge/License-Apache--2.0-blue.svg)](https://github.com/Zkrausman/Pith/blob/main/LICENSE)

`pith` is a high-performance CLI tool that intercepts terminal command outputs, compresses them, and filters out noise to save tokens for LLMs (like Claude Code, Gemini CLI, etc.).

## Native Codex hook

Read the [v4.1.0 upgrade notes](docs/release-notes/v4.1.0.md) for the cumulative changes since v3.0.7. Existing managed v4 installations can use the [validated binary refresh](integrations/codex/README.md#installation-and-rollback) without rewriting Codex settings or rules.

The v4 command path runs in a pure-Go binary. The module selects Go 1.27.5 for builds and retains Go 1.26.1 as the minimum. Build and preview a rewrite without installing anything.

```bash
CGO_ENABLED=0 go build -mod=readonly -buildvcs=false -trimpath -ldflags='-s -w' -o ./pith .
./pith rewrite -- 'cd repo && GOTOOLCHAIN=local go test -race ./... && git status -sb'
printf '%s\n' '{"tool_name":"Bash","tool_input":{"command":"git status; git diff"}}' | ./pith hook codex
```

The stateless PreToolUse hook inserts `<absolute-pith-path> exec --` at eligible Bash command boundaries. It leaves `git status -sb` in the example untouched and wraps only the Go test. Pipeline producers, file output redirects, mutating Git commands, machine-readable output, `go build` and short Git status stay with Bash. The hook performs no database or disk writes and needs no PostToolUse handler. See the [Codex command policy](integrations/codex/README.md#native-codex-pretooluse).

For captured output, `pith exec` summarizes test and lint noise, groups native searches, outlines long source files and condenses Git output. It delivers native bytes unless the result including its footer saves at least 15% and 80 bytes. A terminal or `PITH_RAW=1` passes the command through directly.

### Preview captured output

From the repository root, try the binary built above on a public source file.
Redirecting stdout lets Pith summarize the file even from an interactive terminal.
Leave `PITH_RAW` unset for this check.

```bash
(
  set -eu
  preview=$(mktemp -d)
  trap 'rm -rf -- "$preview"' EXIT
  export PITH_STORAGE_PATH="$preview/store" PITH_TEE_DIR="$preview/tee"
  ./pith exec -- cat main.go > "$preview/output"
  wc -c main.go "$preview/output"
  tail -n 2 "$preview/output"
)
```

Compare the byte counts. When Pith shortens the file, the second count includes
the recovery footer. The example removes its unredacted capture and local
statistics when the subshell exits. Use the [evaluation guide](eval/README.md)
for token accounting.

**Recovery files contain unredacted output.** Read the path on the footer with `cat` or `sed`. The private `~/.pith/tee` ring evicts old captures at 64 files or 32 MB. `PITH_TEE_DIR` changes its location. Native SQLite aggregates use `PITH_STORAGE_PATH`, then `PITH_STORAGE`, then `~/.pith`. Reports include native counters even when legacy configuration redirects history elsewhere. See [privacy and retention](PRIVACY.md).

[Measured results](BENCHMARK_RESULTS.md) include the cost of the full rewritten command. The [v4.1.0 RTK comparison](https://github.com/Zkrausman/pith/blob/v4.1.0/BENCHMARK_RESULTS.md#rtk-comparison) uses the earlier workload. The [evaluation guide](eval/README.md) separates the synthetic benchmark, subscription-based comprehension checks and private replay. Reviewing or running those checks does not install the hook.

## Finding costly output

`pith gain` includes estimated wrapper tokens in delivered cost. An empty response with an eight-token prefix therefore saves **−8 tokens**. `pith discover` shows the native counters by family, parser and decision, including unchanged output. Existing v4 databases upgrade in place. Historical rows lack a prefix token count and contribute zero until new measurements arrive.

```sh
pith discover --rollouts --days 7 --limit 15
```

This reads local `~/.codex/sessions/` files offline. Omit `--days` for all available sessions. Each table ranks output by token volume. The first shows unparsed commands, including p95 size and failure counts. The second groups known tools by the Bash or flag rule that prevented reliable attribution. The third shows unchanged, below-threshold and net-negative results, with replay and lifetime SQLite rows labeled separately.

The scanner counts full captured text using `o200k_base`. It never runs a recorded shell command or JavaScript program, calls a model, or saves samples. A repeated call ID counts once. Unattributable results are skipped and unknown exit statuses are reported separately. See [how to interpret the tables](integrations/codex/README.md#offline-discovery).

## Other features

- Use the existing CLI proxy, Pi completed-output transform, or hooks for Gemini CLI and Claude Code. Antigravity remains disabled.
- Use `pith raw` for complete output through the legacy proxy. Use `pith config` for its parser preferences and truncation limits.
- Inspect local token estimates with `pith gain` and `pith dashboard`. Native token estimates use a bounded BPE count. The benchmark uses full-text tokenization.

## 📦 Installation
1. Download the matching asset from [Releases](https://github.com/Zkrausman/Pith/releases) and verify it with the release `checksums.txt`.
2. Run the installer (defaults to global install for all CLIs). On Windows use `pith-windows-amd64.exe`; on Linux/macOS use the matching executable:
   ```bash
   ./pith install
   ```
   *Note: Pith safely **merges** hooks into your existing `hooks.json` and `settings.json` files and automatically creates a `.bak` backup before any modification. It will NOT overwrite your existing configurations or other hooks.*
3. Restart your terminal.

---

## 🛠️ Power User Features

### 1. Targeted Installation
If you only want to install hooks for a specific CLI or only for the current project:
- **Antigravity 2.0 / CLI:** Disabled. The PreToolUse callback leaves commands unchanged, and explicit Antigravity installation is rejected.
- **Local Install (current folder):** `pith install --gemini`
- **Global Install (specific CLI):** `pith install --claude --global`
- **Full Global Sync:** Use `pith install` to ensure all system-wide hooks and settings are up-to-date.

### 2. The Escape Hatch (`pith raw`)
If a parser or truncation is hiding output you need, prefix the command with `raw`:
```bash
pith raw git diff
```
This bypasses all parsers and Pith's head/tail/hot-zone truncation, even above `MaxLines`. It writes the complete captured stdout followed by the complete captured stderr to Pith's stdout, preserving their bytes, including trailing newlines, without inserting a separator. It retains the command's normal numeric exit status. This is combined output: the original stream destinations and interleaving are not preserved, and Pith's own CLI error/usage diagnostics can still appear on stderr. Configuration and telemetry behavior are unchanged.

> **Note:** This is intended as a **temporary workaround**. If a specific parser consistently causes issues, you can permanently disable it using the **Parsers Page** in `pith config`. Disabling a parser still leaves normal truncation enabled; only explicit `pith raw` bypasses both.

### 3. Middle-Out Truncation
When a command returns thousands of lines (like a massive log file), Pith prevents context overflow by keeping the most important parts: the **beginning** (setup/context) and the **end** (errors/results).

### 4. Pi output provenance
Pi transforms completed tool results only; Pith never reruns the original command. Host markers such as `[Showing lines 1-... of ... Full output: ...]` are preserved and reported as upstream truncation, including any safe host artifact reference. Pith's own omission markers say **minimized** and report omitted volume in the output text. Transform response `original*` and `retained*` fields count input and final rendered bytes/lines (newline-separated segments, including a trailing empty segment). `omitted*` is exact source omission and is zero when source correspondence is unknown (including parser prose or redaction). Parser markers additionally expose `parserNetReductionKnown` and net line/byte reduction, excluding the marker and redaction; these values are not source omission claims. Parser strategies describe rendered output, and only parsers that emit a minimization marker report that net reduction.

Recognized failures, warnings, final test summaries, diffs, valid JSON values (objects, arrays, and scalars), and Git `status --porcelain`, `worktree list --porcelain`, and `rev-parse` output bypass minimization without an additional size cap. This conservative policy also protects bounded results above the normal compression threshold. Redaction is mandatory in the Pi hook and can reduce retained bytes without being minimization. The Pi transform does not retain raw output by default. Retrieve lost host output only through the existing host-provided artifact reference when one is present (Pith cannot restore output already lost upstream). Use `pith raw` when exact command output is required.

### ⚙️ Interactive Configuration (`pith config`)
Pith features a modern, multi-page TUI built with **Bubble Tea** to manage your optimization engine. Use **`Tab`** to switch between the **Parsers** and **Settings** pages.

#### 1. Parsers Page
Toggle individual command optimizers on or off. If a parser is causing issues with a specific command, you can disable it here without affecting the rest of the system.

#### 2. Settings Page (Output Management)
This page controls **Middle-Out Truncation** and analytics precision.

| Setting | Default | Description |
| :--- | :--- | :--- |
| **`MaxLines`** | `500` | The threshold for truncation. Snipping occurs only if a command's output exceeds this total line count. |
| **`HeadLines`** | `100` | The number of lines to preserve at the **top** of the output. This ensures the LLM understands the command's setup, headers, or initial context. |
| **`TailLines`** | `100` | The number of lines to preserve at the **bottom**. This is critical for capturing final results, exit codes, and error stack traces. |
| **`USD/M Tokens`** | `3.00` | The cost rate (USD per 1 Million Input Tokens) used to calculate financial savings in the dashboard. Adjust this to match your preferred model (e.g., $3.00 for Claude 3.5 Sonnet). |
| **`Heuristic`** | `4.00` | Average characters per token for legacy analytics. Native `exec` uses BPE estimates. |

---

## 🛠️ Supported Parsers
The parser registry contains handlers for these commands and output profiles:
- **Git:** `status`, `log`, `diff`, `branch`, and **composite commands** (e.g., `git status & git log`)
- **PowerShell:** `Get-Content` (JSON minification & truncation), `Get-ChildItem` (ls/dir minification)
- **Filesystem:** `ls` and `dir` output currently passes through unchanged because the parser cannot establish the invocation's listing and quoting profile; `find`, `tree`, `du`, `where`
- **Text:** `grep`, `rg`, `cat`, `type` (JSON/XML/CSS/HTML minification)
- **Infra/Dev:** `docker ps`, `npm list`, `pip list`, `npm test`, `go test`, `pytest`, `vitest`, `bd` (Beads), `gh` (GitHub), `env`, `set`

> **Note:** Pith features **cross-platform command matching**, meaning it automatically recognizes commands regardless of their extension (`.exe`, `.cmd`, `.bat`, `.ps1`) or whether they are called via a full path.

---

## 📊 Compression Examples

### 1. `git status`
**Raw Output (~80 tokens):**
```text
On branch main
Your branch is up to date with 'origin/main'.

Changes to be committed:
  (use "git restore --staged <file>..." to unstage)
	new file:   main.go

Changes not staged for commit:
  (use "git add <file>..." to update what will be committed)
  (use "git restore <file>..." to discard changes in working directory)
	modified:   pkg/parser/git.go
```

**Pith Output (~25 tokens):**
```text
new file:   main.go
modified:   pkg/parser/git.go
```

### 2. `git log`
**Raw Output (~120 tokens):**
```text
commit 3f7d7f7b12345678
Author: Zachary Krausman <zkrausman@gmail.com>
Date:   Sun Mar 15 22:49:38 2026 -0400

    Update: Display changelog during pith update

commit 1cd63311f8330490
Author: Zachary Krausman <zkrausman@gmail.com>
Date:   Sun Mar 15 22:30:00 2026 -0400

    Initial commit
```

**Pith Output (~35 tokens):**
```text
3f7d7f7 | Zachary Krausman | Mar 15 2026 | Update: Display changelog
1cd6331 | Zachary Krausman | Mar 15 2026 | Initial commit
```

### 3. `ls -l`
The current `ls`/`dir` parser preserves output unchanged. Its parser interface does not carry a proven listing and quoting profile, so row-shaped text is not summarized based on appearance alone.

**Output (unchanged):**
```text
total 8
-rw-r--r--  1 user  group  123 Mar 15 22:30 main.go
-rw-r--r--  1 user  group  456 Mar 15 22:31 README.md
```

---

## 🧪 Testing & Quality
Pith uses [promptfoo](https://promptfoo.dev/) to evaluate the performance and quality of its token-optimization strategies.

- **Status:** **Work In Progress (WIP)** 🛠️
- **Run evaluations locally:** `npx promptfoo eval` (generated reports are intentionally not committed).

## Security, privacy, and supported platforms

Pith releases are currently built and tested for **Linux amd64**, **Windows amd64**, and **macOS arm64**. Unsupported platforms are not offered release binaries.

Maintainers: see the [verified release publication and failure-triage runbook](docs/releases.md).

The dashboard binds to loopback by default and is intended for the local machine only. Diagnostic logs are disabled by default; update/network behavior and retention limits are described in [PRIVACY.md](PRIVACY.md). Release dependency inventory and license evidence are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) and the attached CycloneDX SBOM.

“Pith” is an independent project name and is not affiliated with, endorsed by, or sponsored by any LLM provider, terminal client, or third-party dependency named here.

## 📊 Analytics Dashboard
Pith includes an interactive web dashboard to visualize your token savings and discover new optimization opportunities.

- **Launch:** `pith dashboard`
- **Visualization:** Powered by Chart.js for real-time analytics.
- **Ecosystem:** Pith is **[BuildABoard](https://github.com/Zkrausman/BuildABoard) compatible**. The included `board.json` allows you to seamlessly integrate your Pith analytics into the broader BuildABoard dashboard ecosystem.

---

## ⌨️ CLI Usage
- `pith <command>`: Proxy any command manually.
- `pith config`: Toggle parsers on/off.
- `pith gain` shows net token savings, including wrapper losses.
- `pith discover` shows parser decisions and unparsed families.
- `pith discover --rollouts` ranks opportunities from existing Codex sessions.
- `pith reset --all` clears telemetry in the selected store. Recovery files are independent.
- `pith update`: Auto-update to the latest version.


## Architecture

<!-- mermaid-start -->
```mermaid
graph TD
    Main[main.go] --> Config[pkg/config/config.go]
    Main --> Runner[pkg/runner/runner.go]
    Main --> Telemetry[pkg/telemetry/telemetry.go]
    Main --> Install[pkg/install/install.go]
    Main --> Parser[pkg/parser/pith.go]
    
    Runner --> Parser
    Runner --> Telemetry
    
    Config --> TUI[pkg/config/tui.go]
    
    Parser --> GitParser[pkg/parser/git.go]
    Parser --> NPMParser[pkg/parser/npm.go]
    Parser --> BDParser[pkg/parser/bd.go]
    
    Telemetry --> DB[(pith.db)]
    
    Dashboard[pkg/gui/gui.go] --> Telemetry
    Dashboard --> Config
```
<!-- mermaid-end -->
