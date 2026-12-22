// Package discover ranks saved Codex captures in memory. It never runs a
// recorded command, writes a recovery file, or feeds samples into telemetry.
package discover

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/tiktoken-go/tokenizer/codec"

	"pith/pkg/rewrite"
	"pith/pkg/telemetry"
)

type event struct {
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	Payload   struct {
		Type      string          `json:"type"`
		Name      string          `json:"name"`
		ID        string          `json:"call_id"`
		Input     json.RawMessage `json:"input"`
		Arguments json.RawMessage `json:"arguments"`
		Output    json.RawMessage `json:"output"`
	} `json:"payload"`
}

func (e event) commands() []slot {
	p := e.Payload
	raw := p.Arguments
	if len(raw) == 0 {
		raw = p.Input
	}
	var body string
	if len(raw) > 0 && raw[0] == '"' {
		if json.Unmarshal(raw, &body) != nil {
			return nil
		}
		raw = []byte(body)
	}
	var args struct{ Cmd, Command, Code, Input string }
	switch p.Name {
	case "shell_command", "exec_command":
		if json.Unmarshal(raw, &args) != nil {
			return nil
		}
		if args.Cmd == "" {
			args.Cmd = args.Command
		}
		if args.Cmd != "" {
			return []slot{{command: args.Cmd}}
		}
	case "code_mode", "exec", "functions.exec", "code_mode.exec":
		if json.Unmarshal(raw, &args) == nil {
			body = args.Code
			if body == "" {
				body = args.Input
			}
		}
		return commandsJS(body)
	}
	return nil
}

type scanner struct {
	since      time.Time
	executable string
	seen       map[string]bool
	codec      *codec.Codec
	charge     int64
	report     *Report
}

type pendingCall struct {
	when     time.Time
	commands []slot
}

// Scan is read-only. Native rows are lifetime counters with no timestamps, so
// they stay separate from date-filtered replay. Missing sessions are normal.
func Scan(dir, executable string, since time.Time, native []telemetry.NativeRow) (*Report, error) {
	r := newReport(native)
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return r, nil
	}
	if err != nil || !info.IsDir() {
		return nil, errors.New("cannot read the Codex sessions directory")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errors.New("cannot open the Codex sessions directory")
	}
	defer root.Close()
	s := scanner{since: since, executable: executable, seen: make(map[string]bool), codec: codec.NewO200kBase(), report: r}
	s.charge, err = s.tokens(rewrite.Prefix(executable))
	if err != nil {
		return nil, err
	}
	err = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		f, err := root.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		return s.read(f)
	})
	if err != nil {
		return nil, errors.New("could not read or tokenize local Codex sessions")
	}
	return r, nil
}

// Bound a single line without letting an oversized message hide later calls.
func (s *scanner) read(input io.Reader) error {
	const limit = 64 << 20
	pending := make(map[string]pendingCall)
	defer func() { s.report.Skipped += len(pending) }()
	br := bufio.NewReaderSize(input, 128<<10)
	var partial []byte
	for {
		line, err := br.ReadSlice('\n')
		if err != nil && err != bufio.ErrBufferFull && err != io.EOF {
			return err
		}
		if len(partial) > 0 || err == bufio.ErrBufferFull {
			if len(partial) <= limit {
				partial = append(partial, line...)
			}
			if err == bufio.ErrBufferFull {
				continue
			}
			line, partial = partial, nil
		}
		if len(line) > limit {
			s.report.Skipped++
		} else if bytes.Contains(line, []byte(`"call_id"`)) {
			var e event
			if json.Unmarshal(line, &e) == nil && e.Type == "response_item" && e.Payload.ID != "" {
				if err := s.process(e, pending); err != nil {
					return err
				}
			}
		}
		if err == io.EOF {
			return nil
		}
	}
}

func (s *scanner) process(e event, pending map[string]pendingCall) error {
	p := e.Payload
	if s.seen[p.ID] {
		return nil
	}
	switch p.Type {
	case "function_call", "custom_tool_call":
		if _, ok := pending[p.ID]; ok {
			return nil
		}
		when, _ := time.Parse(time.RFC3339Nano, e.Timestamp)
		if when.Before(s.since) {
			return nil
		}
		if cmds := e.commands(); len(cmds) > 0 {
			pending[p.ID] = pendingCall{when, cmds}
		}
	case "function_call_output", "custom_tool_call_output":
		call, ok := pending[p.ID]
		if !ok {
			return nil
		}
		delete(pending, p.ID)
		outs := captures(p.Output, call.commands)
		if len(outs) != len(call.commands) {
			s.report.Skipped++
			return nil
		}
		s.seen[p.ID] = true
		for i, cmd := range call.commands {
			out := outs[i]
			if cmd.command == "" || out.incomplete || strings.Contains(out.text, "tokens truncated") || strings.Contains(out.text, "output truncated") || (strings.Contains(out.text, "[pith: ") && strings.Contains(out.text, " | raw: ")) {
				s.report.Skipped++
				continue
			}
			if err := s.measure(cmd.command, out, call.when); err != nil {
				return err
			}
		}
	}
	return nil
}
