package discover

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tiktoken-go/tokenizer/codec"

	"pith/pkg/telemetry"
)

func TestBPEFullCapture(t *testing.T) {
	// Generated independently with tiktoken.get_encoding("o200k_base").encode_ordinary.
	s := scanner{codec: codec.NewO200kBase()}
	for text, want := range map[string]int64{
		"": 0, "pith exec -- ": 5, "rare\n": 2, "two words\n": 3, "αβcat🙌\r\n错误 123": 9,
		strings.Repeat("unusual Σχήμα 🌙\n", 5000) + strings.Repeat("a", 12000): 41500,
	} {
		if got, err := s.tokens(text); err != nil || got != want {
			t.Errorf("bytes=%d got %d want %d err %v", len(text), got, want, err)
		}
	}
}

func jsonText(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestEnvelopes(t *testing.T) {
	r1 := `{"output":"x\n","exit_code":1}`
	r2 := `{"output":"two words\n","metadata":{"exit_code":0}}`
	header := "Script completed\nWall time: 0.4 seconds\nOutput:\n"
	for _, input := range []any{
		header + r1 + r2,
		"[" + r1 + "," + r2 + "]",
		[]any{json.RawMessage(r1), json.RawMessage(r2)},
		[]any{map[string]string{"text": header}, map[string]string{"text": r1}, map[string]string{"text": r2}},
		[]any{map[string]string{"text": "Exit code: 1\nWall time: 0.3 seconds\nOutput:\nx\n"}, map[string]string{"text": "Chunk ID: x\nWall time: 0.3 seconds\nProcess exited with code 0\nOriginal token count: 123456\nOutput:\ntwo words\n"}},
	} {
		body := json.RawMessage(jsonText(t, input))
		o := captures(body, make([]slot, 2))
		if len(o) != 2 || o[0].text != "x\n" || o[1].text != "two words\n" || o[0].exit == nil || *o[0].exit != 1 || o[1].exit == nil || *o[1].exit != 0 {
			t.Errorf("bad pair: %#v", o)
		}
		if bad := captures(body, make([]slot, 1)); len(bad) != 0 {
			t.Error("attributed a mixed capture")
		}
	}
	for _, raw := range []string{"Script running with cell ID 1", `{"session_id":42,"output":"partial"}`, "Chunk ID: x\nProcess running with session ID 2\nOutput:\npartial"} {
		if out := captures(json.RawMessage(jsonText(t, raw)), make([]slot, 1)); len(out) > 0 && !out[0].incomplete {
			t.Errorf("counted running session: %+v", out)
		}
	}
}

func TestOfflineScan(t *testing.T) {
	dir := t.TempDir()
	when := "2026-01-05T01:00:00.123Z"
	cutoff := time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC)
	sentinel := filepath.Join(dir, "PRIVATE_MUST_NEVER_EXIST")
	var stream bytes.Buffer
	add := func(id, kind, name string, input, output any) {
		p := map[string]any{"type": kind, "call_id": id, "name": name}
		if input != nil {
			key := "arguments"
			if kind == "custom_tool_call" {
				key = "input"
			}
			p[key] = input
		}
		if output != nil {
			p["output"] = output
		}
		ev := map[string]any{"timestamp": when, "type": "response_item", "payload": p}
		stream.WriteString(jsonText(t, ev) + "\n")
	}
	pair := func(id, cmd, output string) {
		add(id, "function_call", "exec_command", jsonText(t, map[string]string{"cmd": cmd}), nil)
		add(id, "function_call_output", "", nil, output)
	}
	stream.WriteString("not json\n")
	add("a", "function_call", "shell_command", `{"command":"cargo test PRIVATE_ARG"}`, nil)
	add("b", "custom_tool_call", "exec", `text(await tools.exec_command({cmd:"rg --json SECRET_PATTERN"}));text(await tools.exec_command({cmd:"git diff | head"}))`, nil)
	add("b", "custom_tool_call_output", "", nil, []map[string]string{
		{"text": "Script completed\nWall time: 0.2 seconds\nOutput:\n"},
		{"text": `{"exit_code":0,"output":"rare\n"}`}, {"text": `{"exit_code":2,"output":"αβcat🙌\r\n错误 123"}`},
	})
	add("a", "function_call_output", "", nil, "Exit code: 1\nWall time: 0.2 seconds\nOutput:\ntwo words\n")
	add("c", "function_call", "code_mode", map[string]string{"code": `text((await tools.exec_command({cmd:"cargo test --quiet"})).output)`}, nil)
	add("c", "function_call_output", "", nil, "Script completed\nWall time: 1 seconds\nOutput:\nrare\n")
	add("d", "custom_tool_call", "code_mode", `text(await Promise.all([tools.exec_command({cmd:"cat private.py"}), tools.exec_command({cmd:"git status --short"})]))`, nil)
	add("d", "custom_tool_call_output", "", nil, `[{"exit_code":0,"output":"raw"},{"exit_code":1,"output":"x\n"}]`)
	pair("e", "touch '"+sentinel+"'", "PRIVATE_OUTPUT")
	pair("f", "git status; echo PRIVATE", "two words\n")
	pair("e", "echo other", "dup")
	pair("running", "ls", `{"output":"hello","session_id":2}`)
	pair("truncated", "ls", "tokens truncated")
	pair("wrapped", "git status", "[pith: 44 -> 0 tok | raw: SECRET]\n")
	add("bad", "custom_tool_call", "exec", `await tools.exec_command({cmd:"ls"});await tools.exec_command({cmd:"ls"})`, nil)
	add("bad", "custom_tool_call_output", "", nil, "one combined stream")
	add("orphan", "function_call", "exec_command", `{"cmd":"ls"}`, nil)
	when = "2026-01-02T03:04:05Z"
	pair("ancient", "ls", "private")
	for _, name := range []string{"rollout-example.jsonl", "rollout-duplicate.jsonl"} {
		if err := os.WriteFile(filepath.Join(dir, name), stream.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// Ignore non-session files, including references to external rollouts.
	external := filepath.Join(t.TempDir(), "private.jsonl")
	stream.Reset()
	when = "2026-01-05T01:00:00Z"
	pair("symlink", "ls", "unexpected")
	if err := os.WriteFile(external, stream.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	_ = os.Symlink(external, filepath.Join(dir, "linked.jsonl"))
	native := []telemetry.NativeRow{
		{Family: "git diff", Parser: "diff", Reason: "below_threshold", Input: 900, Output: 900, Rewrite: 15, Executions: 2},
		{Family: "git diff", Parser: "diff", Reason: "reduced", Input: 1100, Output: 400, Rewrite: 5, Executions: 1},
		{Family: "cat", Parser: "outline", Reason: "reduced", Input: 10, Output: 9, Rewrite: 6, Executions: 1},
	}
	r, err := Scan(dir, "pith", cutoff, native)
	if err != nil {
		t.Fatal(err)
	}
	var report bytes.Buffer
	if err := r.Print(&report, 10); err != nil {
		t.Fatal(err)
	}
	t.Log(report.String())
	if r.Calls != 8 || r.Unknown != 3 || len(r.unparsed) != 2 || r.unparsed["ls"] != nil {
		t.Fatal(r.Calls, r.Unknown, r.unparsed)
	}
	if v := r.unparsed["cargo test"]; v == nil || v.raw != 5 || v.p95() != 3 || v.unknown != 1 || v.nonzero != 1 || len(v.samples) != 2 {
		t.Fatal(v)
	}
	if len(r.blockers) != 3 || r.blockers["unlisted_flag"].raw != 4 || r.blockers["pipeline"].raw != 9 || r.blockers["multi_segment_mixed"].raw != 3 {
		t.Fatal(r.blockers)
	}
	if p := r.active["replay cat outline"]; p == nil || p.raw != 1 || p.delivered != 6 || p.missed != 1 || p.unchanged != 1 {
		t.Fatal(p)
	}
	if p := r.active["native git diff diff"]; p == nil || p.raw != 2000 || p.delivered != 1320 || p.below != 900 || p.missed != 900 || p.calls != 3 {
		t.Fatal(p)
	}
	if _, err := os.Stat(sentinel); !os.IsNotExist(err) {
		t.Fatal("executed a command")
	}
	for _, secret := range []string{"PRIVATE", "SECRET", "private.py", "αβcat", dir, "never", "rare", "--quiet", "two words", "symlink"} {
		if strings.Contains(report.String(), secret) {
			t.Error("disclosed sample or metadata")
		}
	}
	if strings.Index(report.String(), "pipeline") >= strings.Index(report.String(), "unlisted_flag") || strings.Index(report.String(), "unlisted_flag") >= strings.Index(report.String(), "multi_segment_mixed") {
		t.Error("not ranked by raw tokens")
	}
	if v := (&volume{samples: []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 100}}).p95(); v != 19 {
		t.Fatal(v)
	}
}
