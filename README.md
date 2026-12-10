# Pith

[![CI and Release](https://github.com/Zkrausman/pith/actions/workflows/test.yml/badge.svg)](https://github.com/Zkrausman/pith/actions/workflows/test.yml)
[![License: Apache-2.0](https://img.shields.io/badge/License-Apache--2.0-blue.svg)](LICENSE)

**A Go command-line proxy for developer tools.** Pith can run a command and summarize recognized output, or transform a completed result from its Pi integration.

**Project status:** actively maintained. See [Releases](https://github.com/Zkrausman/pith/releases) for the latest published version and download assets.

## Try Pith

Download the asset for your platform from [Releases](https://github.com/Zkrausman/pith/releases) and verify it against `checksums.txt`. With the binary available as `pith` on your `PATH`, try a manual invocation:

```sh
pith git status
pith raw git diff
```

These commands run the requested command. `pith raw` bypasses parsing and truncation; it writes captured stdout followed by stderr to Pith's stdout, without preserving the original streams or their interleaving.

## What it provides

- Parsers and output handling for supported developer commands.
- Optional hooks for Claude Code, Gemini CLI, Codex, and Pi. Antigravity integration is disabled.
- Local configuration, usage analytics, and a loopback-only dashboard.

`pith install` installs the binary and, with no client selector, configures global hooks for all supported clients. It edits client settings; read the [installation guide](https://github.com/Zkrausman/pith/wiki/Installation-and-updates) and choose a narrower scope when needed.

## Output and data boundaries

Parsers may omit details. Use `pith raw` when the complete captured output is needed; command failures also bypass parsing and truncation. Pith stores configuration and telemetry locally by default. New installations use `~/.pith`; `PITH_STORAGE` can select another config/storage location. Raw command output is not retained by default.

The separate `pith sync` command can exchange telemetry with its configured server. Token and cost analytics are estimates based on local settings, not provider billing records. See the [security guide](https://github.com/Zkrausman/pith/wiki/Security) before enabling optional integrations or data transfer.

## Documentation

| Guide | Covers |
|---|---|
| [Pith wiki](https://github.com/Zkrausman/pith/wiki/Home) | Installation, configuration, security, and contributing |
| [Repository documentation map](docs/README.md) | Architecture, maintenance guides, and release history |
| [Contributing](CONTRIBUTING.md) | Local development and pull-request guidance |
| [License](LICENSE) | Apache-2.0 |

Pith is an independent project and is not affiliated with the coding assistants or third-party tools named in its documentation.
