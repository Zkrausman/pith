package discover

import (
	"bytes"
	"encoding/json"
	"io"
	"strconv"
	"strings"
)

type capture struct {
	text       string
	exit       *int // a plain .output result does not report a process status
	incomplete bool
}

type result struct {
	Output   *string `json:"output"`
	Exit     *int    `json:"exit_code"`
	Session  *int    `json:"session_id"`
	Metadata struct {
		Exit *int `json:"exit_code"`
	} `json:"metadata"`
}

func (r result) capture() capture {
	if r.Exit == nil {
		r.Exit = r.Metadata.Exit
	}
	if r.Output == nil || r.Session != nil {
		return capture{incomplete: true}
	}
	return capture{text: *r.Output, exit: r.Exit}
}

// Codex may store the JS header in its own text block, concatenate text()
// emissions, or serialize a Promise.all array. Require a one-to-one mapping.
// Never divide a single combined stream among several commands.
func captures(raw json.RawMessage, commands []slot) []capture {
	count := len(commands)
	var blocks []string
	switch {
	case len(raw) == 0 || count == 0:
		return nil
	case raw[0] == '"':
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return nil
		}
		blocks = []string{s}
	case raw[0] == '[':
		var parts []struct {
			Text *string `json:"text"`
			result
		}
		if json.Unmarshal(raw, &parts) != nil {
			return nil
		}
		for _, part := range parts {
			if part.Text == nil {
				if len(parts) != count {
					return nil
				}
				var list []result
				if json.Unmarshal(raw, &list) != nil {
					return nil
				}
				return resultList(list)
			}
			blocks = append(blocks, *part.Text)
		}
	case raw[0] == '{':
		var r result
		if count != 1 || json.Unmarshal(raw, &r) != nil {
			return nil
		}
		return []capture{r.capture()}
	default:
		return nil
	}
	if len(blocks) == 0 || strings.HasPrefix(blocks[0], "Script running") {
		return nil
	}
	if strings.HasPrefix(blocks[0], "Script completed") {
		_, body, ok := cutOutput(blocks[0])
		if !ok {
			return nil
		}
		blocks[0] = body
		if body == "" && len(blocks) > 1 {
			blocks = blocks[1:]
		}
	}
	if len(blocks) == 1 && !commands[0].plain {
		if list, ok := envelopes(blocks[0]); ok {
			if len(list) != count {
				return nil
			}
			return list
		}
	}
	if len(blocks) != count {
		return nil
	}
	var out []capture
	for i, block := range blocks {
		if commands[i].plain {
			out = append(out, capture{text: block})
			continue
		}
		if list, ok := envelopes(block); ok {
			if len(list) != 1 {
				return nil
			}
			out = append(out, list[0])
		} else {
			out = append(out, plainCapture(block))
		}
	}
	return out
}

func resultList(list []result) []capture {
	out := make([]capture, 0, len(list))
	for _, r := range list {
		out = append(out, r.capture())
	}
	return out
}

func envelopes(s string) ([]capture, bool) {
	t := strings.TrimSpace(s)
	if len(t) == 0 {
		return nil, false
	}
	if t[0] == '[' {
		var list []result
		if json.Unmarshal([]byte(t), &list) != nil || len(list) == 0 {
			return nil, false
		}
		for _, r := range list {
			if r.Output == nil {
				return nil, false
			}
		}
		return resultList(list), true
	}
	if t[0] != '{' {
		return nil, false
	}
	dec := json.NewDecoder(strings.NewReader(t))
	var out []capture
	for {
		var r result
		err := dec.Decode(&r)
		if err == io.EOF {
			return out, len(out) > 0
		}
		if err != nil || r.Output == nil {
			// An apparent command envelope mixed with other text is ambiguous.
			if len(out) > 0 || bytes.Contains([]byte(t), []byte(`"session_id"`)) {
				return nil, true
			}
			return nil, false
		}
		out = append(out, r.capture())
	}
}

func cutOutput(s string) (string, string, bool) {
	if head, body, ok := strings.Cut(s, "\nOutput:\n"); ok {
		return head, body, true
	}
	if head, body, ok := strings.Cut(s, "\r\nOutput:\r\n"); ok {
		return head, body, true
	}
	if h, ok := strings.CutSuffix(s, "\nOutput:"); ok {
		return h, "", true
	}
	return "", "", false
}

// Strip only the tool envelope, never trim the bytes in the command's output.
func plainCapture(s string) capture {
	if strings.HasPrefix(s, "Chunk ID:") || strings.HasPrefix(s, "Wall time:") || strings.HasPrefix(s, "Exit code:") || strings.HasPrefix(s, "Process exited with code ") {
		if header, body, ok := cutOutput(s); ok {
			for line := range strings.SplitSeq(header, "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "Process running") {
					return capture{incomplete: true}
				}
				for _, prefix := range []string{"Process exited with code ", "Exit code: "} {
					if code, ok := strings.CutPrefix(line, prefix); ok {
						n, err := strconv.Atoi(code)
						if err != nil {
							return capture{incomplete: true}
						}
						return capture{text: body, exit: &n}
					}
				}
			}
			return capture{text: body}
		}
	}
	return capture{text: s}
}
