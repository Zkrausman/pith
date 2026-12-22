// Command replay is a private stdin/stdout filter for bench_local_rollouts.
// No shell, command execution, disk capture, telemetry or diagnostic dumps.
package main

import (
	"bufio"
	"encoding/json"
	"os"
	"time"

	"pith/pkg/rewrite"
	"pith/pkg/runner"
	"pith/pkg/tee"
)

type capture struct {
	Cmd, Output string
	Exit        int
}
type result struct {
	Command, Output, Family      string
	Eligible, Reduced, Ambiguous bool
}

func main() {
	reader := bufio.NewReader(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	bin := os.Getenv("PITH_REPLAY_BINARY")
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			return
		}
		var c capture
		if json.Unmarshal(line, &c) != nil {
			os.Exit(1)
		}
		p := rewrite.Bash(c.Cmd, bin)
		r := result{Command: p.Command, Output: c.Output, Family: "other"}
		if p.SingleOutput {
			s := p.Segments[0]
			r.Eligible = true
			r.Family = s.Family
			d := runner.Preview(s.Argv, []byte(c.Output), c.Exit, tee.Store{Display: "~/.pith/tee"}, time.Now())
			r.Output = string(d.Output)
			r.Reduced = d.Recovery != ""
		} else if len(p.Segments) > 0 {
			// Segment boundaries are absent in combined historical output.
			// Charge the full rewrite overhead and leave ambiguous bytes raw.
			r.Ambiguous = true
			r.Family = "mixed"
		}
		if enc.Encode(r) != nil {
			os.Exit(1)
		}
	}
}
