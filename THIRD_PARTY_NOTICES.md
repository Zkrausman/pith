# Third-party notices

Pith is distributed under the [Apache License 2.0](LICENSE). The native CLI uses Go dependencies and an offline BPE vocabulary. The release SBOM (`sbom.cdx.json`) is the authoritative versioned inventory for each binary release.

## Direct dependencies

| Component | Version | License |
| --- | --- | --- |
| charm.land/bubbles/v2 | v2.2.2 | MIT |
| charm.land/bubbletea/v2 | v2.4.1 | MIT |
| charm.land/lipgloss/v2 | v2.1.1 | MIT |
| github.com/spf13/cobra | v1.10.2 | Apache-2.0 |
| github.com/tiktoken-go/tokenizer | v0.10.0 | MIT |
| golang.org/x/sys | v0.51.0 | BSD-3-Clause |
| golang.org/x/term | v0.49.0 | BSD-3-Clause |
| mvdan.cc/sh/v3 | v3.15.0 | BSD-3-Clause |
| modernc.org/sqlite | v1.64.0 | BSD-3-Clause |

The [SQLite driver guidance](https://pkg.go.dev/modernc.org/sqlite@v1.64.0#hdr-Fragile_modernc_org_libc_dependency) recommends using the same `modernc.org/libc` version as the driver. This build uses v1.80.1. Check the driver's `go.mod` when updating the pair.

Transitive dependency versions and license evidence are recorded in the CycloneDX SBOM attached to each release. License detection is automated evidence, not a substitute for legal review. Review the associated notices and licenses when changing dependencies.
