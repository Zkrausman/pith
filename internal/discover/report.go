package discover

import (
	"bytes"
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"
	"text/tabwriter"
	"time"

	"pith/pkg/rewrite"
	"pith/pkg/runner"
	"pith/pkg/tee"
	"pith/pkg/telemetry"
)

type volume struct {
	label                 string
	raw, nonzero, unknown int64
	samples               []int64
}

type performance struct {
	source, family, parser                          string
	calls, raw, delivered, missed, unchanged, below int64
	loss                                            bool
}

// Report deliberately retains only counters, token lengths and public labels.
type Report struct {
	unparsed, blockers      map[string]*volume
	active                  map[string]*performance
	Calls, Skipped, Unknown int
	RawTokens               int64
}

func newReport(rows []telemetry.NativeRow) *Report {
	r := &Report{unparsed: make(map[string]*volume), blockers: make(map[string]*volume), active: make(map[string]*performance)}
	for _, row := range rows {
		r.record("native", row)
	}
	return r
}

func (r *Report) record(source string, row telemetry.NativeRow) {
	key := source + " " + row.Family + " " + row.Parser
	p := r.active[key]
	if p == nil {
		p = &performance{source: source, family: row.Family, parser: row.Parser}
		r.active[key] = p
	}
	p.calls += row.Executions
	p.raw += row.Input
	p.delivered += row.Delivered()
	switch row.Reason {
	case "unchanged":
		p.unchanged += row.Input
	case "below_threshold":
		p.below += row.Input
	}
	p.loss = p.loss || row.Saved() < 0
	if row.Reason == "unchanged" || row.Reason == "below_threshold" || row.Saved() < 0 {
		p.missed += row.Input // one charge even when unchanged AND net negative
	}
}

func recordVolume(m map[string]*volume, label string, raw int64, exit *int) {
	v := m[label]
	if v == nil {
		v = &volume{label: label}
		m[label] = v
	}
	v.raw += raw
	v.samples = append(v.samples, raw)
	if exit == nil {
		v.unknown++
	} else if *exit != 0 {
		v.nonzero++
	}
}

func (s *scanner) tokens(text string) (int64, error) {
	n, err := s.codec.Count(text) // full o200k_base, no sampling or chunk boundaries
	return int64(n), err
}

func (s *scanner) measure(command string, out capture, when time.Time) error {
	d := rewrite.Diagnose(command, s.executable)
	r := s.report
	if d.Blocker == "" && d.Family == "" {
		r.Skipped++
		return nil
	}
	raw, err := s.tokens(out.text)
	if err != nil {
		return err
	}
	switch {
	case d.Blocker != "":
		recordVolume(r.blockers, d.Blocker, raw, out.exit)
	case d.Argv == nil:
		recordVolume(r.unparsed, d.Family, raw, out.exit)
	default:
		store := tee.Store{Display: "~/.pith/tee"}
		exit := 0
		if out.exit != nil {
			exit = *out.exit
		}
		data := []byte(out.text)
		p := runner.Preview(d.Argv, data, exit, store, when)
		if out.exit == nil {
			// A bare JS .output has no exit status. Count a parser decision
			// only when success and failure would have delivered the same text.
			other := runner.Preview(d.Argv, data, 1, store, when)
			if p.Metrics.Reason != other.Metrics.Reason || !bytes.Equal(p.Output, other.Output) {
				r.Skipped++
				return nil
			}
		}
		delivered := raw
		if p.Metrics.Reason == "reduced" {
			delivered, err = s.tokens(string(p.Output))
			if err != nil {
				return err
			}
		}
		r.record("replay", telemetry.NativeRow{Family: d.Family, Parser: p.Metrics.Parser, Reason: p.Metrics.Reason,
			Executions: 1, Input: raw, Output: delivered, Rewrite: s.charge})
	}
	r.Calls++
	r.RawTokens += raw
	if out.exit == nil {
		r.Unknown++
	}
	return nil
}

func (v *volume) p95() int64 {
	slices.Sort(v.samples)
	return v.samples[(len(v.samples)*95-1)/100] // nearest rank
}

func printVolumes(w io.Writer, m map[string]*volume, title, heading string, limit int) {
	rows := slices.Collect(maps.Values(m))
	slices.SortFunc(rows, func(a, b *volume) int {
		return cmp.Or(cmp.Compare(b.raw, a.raw), cmp.Compare(a.label, b.label))
	})
	fmt.Fprintf(w, "\n--- %s ---\n%s\tcalls\traw_tokens\tp95_raw\tnonzero_exit\tunknown_exit\n", title, heading)
	for _, v := range rows[:min(limit, len(rows))] {
		fmt.Fprintf(w, "%s\t%d\t%d\t%d\t%d\t%d\n", v.label, len(v.samples), v.raw, v.p95(), v.nonzero, v.unknown)
	}
	if len(rows) == 0 {
		fmt.Fprintln(w, "(none)")
	}
}

func (r *Report) Print(out io.Writer, limit int) error {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintf(w, "Offline Codex rollouts (o200k_base)    calls %d    raw_tokens %d    unknown_exit %d    skipped %d\n", r.Calls, r.RawTokens, r.Unknown, r.Skipped)
	printVolumes(w, r.unparsed, "Top Unparsed Command Families", "program / subcommand", limit)
	printVolumes(w, r.blockers, "Top AST / Flag Bypass Blockers on Known Tools", "reason", limit)
	fmt.Fprintln(w, "\n--- Underperforming Active Parsers ---")
	fmt.Fprintln(w, "source\tfamily\tparser\tcalls\tmissed_raw\tunchanged\tbelow_threshold\traw_tokens\tdelivered\tnet_saved")
	rows := slices.Collect(maps.Values(r.active))
	slices.SortFunc(rows, func(a, b *performance) int {
		return cmp.Or(cmp.Compare(b.missed, a.missed), cmp.Compare(a.raw-a.delivered, b.raw-b.delivered),
			cmp.Compare(a.family, b.family), cmp.Compare(a.parser, b.parser), cmp.Compare(a.source, b.source))
	})
	n := 0
	for _, p := range rows {
		if p.missed == 0 && !p.loss {
			continue
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\n", p.source, p.family, p.parser, p.calls, p.missed, p.unchanged, p.below, p.raw, p.delivered, p.raw-p.delivered)
		n++
		if n == limit {
			break
		}
	}
	if n == 0 {
		fmt.Fprintln(w, "(none)")
	}
	fmt.Fprintln(w, "missed_raw counts unchanged, below-threshold or net-negative input once. Delivered includes the wrapper.")
	fmt.Fprintln(w, "Replay uses full output tokens. Native rows are separate lifetime estimates, unaffected by --days.")
	return w.Flush()
}
