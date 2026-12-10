# Architecture

Pith's main binary is a Go CLI. This diagram shows the principal source modules and data flow; optional hooks and integrations are installed separately.

```mermaid
flowchart LR
  User["User invokes Pith"] --> CLI["CLI: main.go"]
  CLI --> Config["pkg/config"]
  CLI --> Runner["pkg/runner"]
  Runner --> Command["Requested child command"]
  Runner --> Parsers["pkg/parser registry"]
  Runner --> Telemetry["pkg/telemetry: local SQLite"]
  PiHost["Pi completed tool result"] --> Pi["pith pi transform / pkg/pi"]
  Pi --> Parsers
  Pi --> Telemetry
  CLI --> Install["pkg/install and client hooks"]
  CLI --> Dashboard["pkg/gui: 127.0.0.1"]
  Dashboard --> Telemetry
```

## Command path

A normal `pith <command> ...` invocation runs the requested child command, captures stdout and stderr, and combines them in that order. On successful commands, the runner may apply an eligible parser and then its output-size policy. Unrecognized output is not parser-summarized; on successful commands, it may still be middle-out truncated. Execution failures bypass parsing and truncation. `pith raw` bypasses both policies for any captured result, but still returns the combined streams through Pith's stdout.

The Pi integration is different: `pith pi transform` consumes a completed result supplied as JSON. It transforms that result and does not execute the original command.

## Configuration and storage

`pkg/config` loads parser and storage settings. New installations store configuration and telemetry under `~/.pith`; `PITH_STORAGE` can select another config/storage location. Existing legacy configuration may retain its prior location.

`pkg/telemetry` records local execution summaries in SQLite. Diagnostic Snag logs are optional. The separate `pith sync` command can exchange telemetry with its configured server; the dashboard itself binds to loopback and serves local views of telemetry.

## Integrations

`pkg/install` installs the binary and sets up supported client hooks. With no client selector, `pith install` configures hooks globally for all supported clients. Read the [installation guide](https://github.com/Zkrausman/pith/wiki/Installation-and-updates) for narrower client and scope options before running the installer.
