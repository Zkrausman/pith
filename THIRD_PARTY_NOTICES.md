# Third-party notices

Pith is distributed under the [Apache License 2.0](LICENSE). The native CLI uses Go dependencies and an offline BPE vocabulary. The release SBOM (`sbom.cdx.json`) is the authoritative versioned inventory for each binary release.

## Direct dependencies

| Component | Version | License |
| --- | --- | --- |
| github.com/charmbracelet/bubbles | v1.0.0 | MIT |
| github.com/charmbracelet/bubbletea | v1.3.10 | MIT |
| github.com/charmbracelet/lipgloss | v1.1.0 | MIT |
| github.com/spf13/cobra | v1.10.2 | Apache-2.0 |
| github.com/tiktoken-go/tokenizer | v0.10.0 | MIT |
| golang.org/x/sys | v0.50.0 | BSD-3-Clause |
| golang.org/x/term | v0.48.0 | BSD-3-Clause |
| mvdan.cc/sh/v3 | v3.15.0 | BSD-3-Clause |
| modernc.org/sqlite | v1.48.2 | BSD-3-Clause |

Transitive dependency versions and license evidence are recorded in the CycloneDX SBOM attached to each release. License detection is automated evidence, not a substitute for legal review. Review the associated notices and licenses when changing dependencies.
