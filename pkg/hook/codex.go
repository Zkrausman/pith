// Package hook implements Codex's stdin/stdout PreToolUse protocol.
package hook

import (
	"encoding/json"
	"io"
	"os"
	"unicode/utf8"

	"pith/pkg/rewrite"
)

func Codex(r io.Reader, w io.Writer, executable string) error {
	out := map[string]any{"hookEventName": "PreToolUse", "permissionDecision": "allow"}
	var event struct {
		Name  string                     `json:"tool_name"`
		Event string                     `json:"hook_event_name"`
		Input map[string]json.RawMessage `json:"tool_input"`
	}
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	var command string
	if err == nil && len(data) <= limit && utf8.Valid(data) && os.Getenv("PITH_RAW") != "1" &&
		json.Unmarshal(data, &event) == nil && event.Name == "Bash" && (event.Event == "" || event.Event == "PreToolUse") &&
		json.Unmarshal(event.Input["command"], &command) == nil {
		plan := rewrite.Bash(command, executable)
		if len(plan.Segments) > 0 {
			event.Input["command"], _ = json.Marshal(plan.Command)
			out["updatedInput"] = event.Input
		}
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(map[string]any{"hookSpecificOutput": out})
}
