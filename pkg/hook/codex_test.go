package hook

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestEvent(t *testing.T) {
	t.Setenv("PITH_RAW", "")
	for _, in := range []string{`{"tool_name":"Bash","tool_input":{"command":"git status","timeout":9007199254740993,"extra":{"flag":true}}}`, `{"tool_name":"Read","tool_input":{"command":"git status"}}`, `{"tool_name":"Bash","tool_input":{"command":"git push --force"}}`, "{", "", strings.Repeat(" ", 1<<20) + `{}`} {
		var b bytes.Buffer
		if err := Codex(strings.NewReader(in), &b, "pith"); err != nil {
			t.Fatal(err)
		}
		var event map[string]map[string]any
		if err := json.Unmarshal(b.Bytes(), &event); err != nil {
			t.Fatal(err)
		}
		data := event["hookSpecificOutput"]
		_, ok := data["updatedInput"]
		if data["hookEventName"] != "PreToolUse" || data["permissionDecision"] != "allow" || ok != strings.Contains(in, "timeout") {
			t.Fatal(b.String())
		}
		if ok && (!strings.Contains(b.String(), "9007199254740993") || !strings.Contains(b.String(), "pith exec -- git status") || !strings.Contains(b.String(), `"flag":true`)) {
			t.Fatal(b.String())
		}
	}
}
