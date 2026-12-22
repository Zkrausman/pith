# Third-party notices

Pith is distributed under the [Apache License 2.0](LICENSE). The native CLI uses Go dependencies and an offline BPE vocabulary. The release SBOM (`sbom.cdx.json`) is the authoritative versioned inventory for each binary release.

## Direct dependencies

| Component | Version | License |
| --- | --- | --- |
| charm.land/bubbles/v2 | v2.2.2 | MIT |
| charm.land/bubbletea/v2 | v2.4.1 | MIT |
| charm.land/lipgloss/v2 | v2.1.1 | MIT |
| github.com/spf13/cobra | v1.10.2 | Apache-2.0 |
| github.com/tdewolff/parse/v2 | v2.25.0 | MIT |
| github.com/tiktoken-go/tokenizer | v0.10.0 | MIT |
| golang.org/x/sys | v0.51.0 | BSD-3-Clause |
| golang.org/x/term | v0.49.0 | BSD-3-Clause |
| mvdan.cc/sh/v3 | v3.15.0 | BSD-3-Clause |
| modernc.org/sqlite | v1.64.0 | BSD-3-Clause |

The [SQLite driver guidance](https://pkg.go.dev/modernc.org/sqlite@v1.64.0#hdr-Fragile_modernc_org_libc_dependency) recommends using the same `modernc.org/libc` version as the driver. This build uses v1.80.1. Check the driver's `go.mod` when updating the pair.

Transitive dependency versions and license evidence are recorded in the CycloneDX SBOM attached to each release. License detection is automated evidence, not a substitute for legal review. Review the associated notices and licenses when changing dependencies.

## JavaScript parser notice

Copyright (c) 2015 Taco de Wolff

 Permission is hereby granted, free of charge, to any person
 obtaining a copy of this software and associated documentation
 files (the "Software"), to deal in the Software without
 restriction, including without limitation the rights to use,
 copy, modify, merge, publish, distribute, sublicense, and/or sell
 copies of the Software, and to permit persons to whom the
 Software is furnished to do so, subject to the following
 conditions:

 The above copyright notice and this permission notice shall be
 included in all copies or substantial portions of the Software.

 THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,
 EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES
 OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND
 NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT
 HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY,
 WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
 FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR
 OTHER DEALINGS IN THE SOFTWARE.
