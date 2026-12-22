package parser

import (
	"fmt"
	"regexp"
	"strings"
)

var numberedHit = regexp.MustCompile(`^(.+?):([0-9]+):(.*)$`)
var numberedContext = regexp.MustCompile(`^(.+?)-([0-9]+)-(.*)$`)
var lineOnly = regexp.MustCompile(`^[0-9]+:`)

type hitGroup struct {
	path         string
	count, shown int
	rows         []string
}

// This consumes native results only. Pattern matching and file selection
// remain entirely the responsibility of rg/grep.
func searchOutput(lines []string, raw string) string {
	type hit struct {
		g       *hitGroup
		text    string
		context bool
	}
	groups := map[string]*hitGroup{}
	var order []*hitGroup
	var hits []hit
	var diagnostics []string
	total := 0
	for _, line := range lines {
		plain := vitestANSISequence.ReplaceAllString(line, "")
		if plain == "--" {
			continue
		}
		if strings.HasPrefix(plain, "rg: ") || strings.HasPrefix(plain, "grep: ") || strings.HasPrefix(plain, "Binary file ") {
			diagnostics = append(diagnostics, line)
			continue
		}
		path, text := "", plain
		context := false
		if m := numberedHit.FindStringSubmatch(plain); m != nil {
			path, text = m[1], m[2]+":"+m[3]
		} else if m := numberedContext.FindStringSubmatch(plain); m != nil {
			path, text, context = m[1], m[2]+"-"+m[3], true
		} else if !lineOnly.MatchString(plain) {
			if p, rest, ok := strings.Cut(plain, ":"); ok && p != "" && (strings.ContainsAny(p, "./\\") && !strings.ContainsAny(p, "\t ")) {
				path, text = p, rest
			}
		}
		g := groups[path]
		if g == nil {
			g = &hitGroup{path: path}
			groups[path] = g
			order = append(order, g)
		}
		if !context {
			g.count++
			total++
		}
		hits = append(hits, hit{g, text, context})
	}
	if total == 0 {
		return raw
	}
	shown := 0
	for _, h := range hits {
		if total > 100 && shown >= 60 {
			break
		}
		if !h.context {
			shown++
			h.g.shown++
		}
		h.g.rows = append(h.g.rows, clip(h.text, 180))
	}
	var b strings.Builder
	for _, line := range diagnostics {
		fmt.Fprintln(&b, line)
	}
	for _, g := range order {
		if len(g.rows) == 0 {
			continue
		}
		if g.path != "" {
			fmt.Fprintf(&b, "%s (%d matches):\n", g.path, g.count)
		}
		for _, line := range g.rows {
			fmt.Fprintln(&b, line)
		}
	}
	if total > shown {
		fmt.Fprintf(&b, "[pith: %d more matches]\n", total-shown)
		for _, g := range order {
			if g.count > g.shown && g.path != "" {
				fmt.Fprintf(&b, "%s (%d matches)\n", g.path, g.count-g.shown)
			}
		}
	}
	return b.String()
}
