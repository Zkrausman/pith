// Command cutover is intentionally separate from pith's automatic hook.
package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"pith/pkg/install"
)

func main() {
	if len(os.Args) != 2 {
		fail("use scripts/cutover_codex_hook.sh")
	}
	root := os.Args[1]
	data, err := os.ReadFile(filepath.Join(root, "eval", "results-summary.json"))
	if err != nil {
		fail("validation receipt unavailable")
	}
	receipt, err := validateReceipt(data)
	if err != nil {
		fail(err.Error())
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fail("cannot locate home directory")
	}
	backups, err := install.UpgradeCodex(home, filepath.Join(root, "pith"), receipt.Fast.Binary, receipt.Fast.Legacy)
	for _, file := range backups {
		fmt.Println("Backup:", file)
	}
	if err != nil {
		fail(err.Error())
	}
	if len(backups) == 0 {
		fmt.Println("Already installed.")
		return
	}
	if len(backups) == 1 {
		fmt.Println("Updated the validated Pith v4 binary. Codex hooks and rules are unchanged.")
		return
	}
	fmt.Println("Pith v4 installed. Review the managed Bash handler in Codex /hooks before trusting it.")
}

func fail(s string) { fmt.Fprintln(os.Stderr, s); os.Exit(1) }

type fingerprint struct {
	Binary  string `json:"binary_sha256"`
	Legacy  string `json:"legacy_sha256"`
	Adapter string `json:"adapter_sha256"`
}

type validation struct {
	Gates                    map[string]bool
	Fast, LLM, Latency, Race fingerprint
	Replay                   struct{ Validation fingerprint }
}

// All measurements must name the same candidate. In particular, a partial
// rerun with the old gates copied forward cannot authorize another build.
func validateReceipt(data []byte) (validation, error) {
	var r validation
	if json.Unmarshal(data, &r) != nil {
		return r, errors.New("invalid validation receipt")
	}
	for _, gate := range []string{"race", "fidelity", "savings", "replay", "parity", "latency"} {
		if !r.Gates[gate] {
			return r, errors.New("missing or failed acceptance gate: " + gate)
		}
	}
	for _, digest := range []string{r.Fast.Binary, r.Fast.Legacy, r.Fast.Adapter} {
		if b, err := hex.DecodeString(digest); err != nil || len(b) != 32 {
			return r, errors.New("missing or invalid measurement digest")
		}
	}
	if r.Fast.Binary != r.Race.Binary || r.Fast.Binary != r.LLM.Binary ||
		r.Fast.Binary != r.Latency.Binary || r.Fast != r.Replay.Validation {
		return r, errors.New("validation covers different binaries or adapters")
	}
	return r, nil
}
