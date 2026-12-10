# Pith

[![CI and Release](https://github.com/Zkrausman/pith/actions/workflows/test.yml/badge.svg)](https://github.com/Zkrausman/pith/actions/workflows/test.yml)
[![License: Apache-2.0](https://img.shields.io/badge/License-Apache--2.0-blue.svg)](LICENSE)

**A local command-line proxy that can shorten selected terminal output before it reaches a coding assistant.** Pith recognizes supported commands, applies parser-specific summaries or filters, and includes an escape hatch when the full captured output is needed.

**Project status:** actively maintained. See [releases](https://github.com/Zkrausman/pith/releases) for the latest published version and supported download assets.

## Try it

Download the asset for your platform from [Releases](https://github.com/Zkrausman/pith/releases) and verify it against `checksums.txt`. After installing the binary, try Pith directly without setting up hooks:

```sh
pith git status
pith raw git diff
```

`pith raw` bypasses parsers and truncation. It writes captured stdout followed by captured stderr to Pith's stdout; it does not preserve the original streams or their interleaving.

## What Pith provides

- Parsers and output handling for selected developer commands.
- Optional hook integrations for Claude Code, Gemini CLI, Codex, and Pi. Antigravity integration is disabled.
- Local parser configuration, usage analytics, and an interactive dashboard.

Hook installation is optional. Running `pith install` edits the selected client settings; Pith merges existing hooks and creates a backup before changing those files. See the [installation guide](https://github.com/Zkrausman/pith/wiki/Installation-and-updates) for scope and update details.

## Output and data boundaries

A parser may omit details from its summary. Use `pith raw` when the complete captured output is required. Pith does not retain raw output by default. Configuration and telemetry are stored under `~/.pith` unless `PITH_STORAGE_PATH` is set.

Token and cost analytics are estimates based on local settings; they are not provider billing records.

## Documentation

| Guide | Covers |
|---|---|
| [Pith wiki](https://github.com/Zkrausman/pith/wiki/Home) | User guides for installation, configuration, security, and contributing |
| [Repository documentation map](docs/README.md) | Release process, roadmap, design notes, and release history |
| [Contributing](CONTRIBUTING.md) | Local development and pull-request guidance |
| [License](LICENSE) | Apache-2.0 |

Pith is an independent project and is not affiliated with the coding assistants or third-party tools named in its documentation.
