package parser

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	goProgress  = regexp.MustCompile(`^=== (?:RUN|PAUSE|CONT|NAME)\s+(\S+)\s*$`)
	goResult    = regexp.MustCompile(`^--- (PASS|SKIP|FAIL): (\S+) \([0-9.]+s\)\s*$`)
	goOK        = regexp.MustCompile(`^ok\s+\S+\s+(?:[0-9.]+s|\(cached\))(?:\s+.*)?$`)
	goEmpty     = regexp.MustCompile(`^\?\s+\S+\s+\[no test files\]$`)
	warningLine = regexp.MustCompile(`(?i)\b(?:warnings?|warn|deprecat(?:ed|ion)|experimentalwarning|deprecationwarning)\b|⚠`)
	greenSpec   = regexp.MustCompile(`^(?:[✓✔√]\s+|PASS\s+.*\.(?:spec|test)\.|(?:\S+\.py::\S+|test\S*)\s+PASSED(?:\s|$)|\[\d+/\d+\]\s+\[[^]]+\]\s+›)`)
	pytestDots  = regexp.MustCompile(`^(?:\S+\.py\s+)?[.s]{2,}\s*(?:\[\s*\d+%\])?$`)
	ghGreen     = regexp.MustCompile(`(?i)^(?:[✓✔]\s+|.+\s+(?:pass|success|skipping|skipped)\s+\S+\s+https?://)`)
)

// Strip known progress, never use a broad error substring to decide whether
// output may be parsed. Unknown lines on a failing run are evidence.
func testOutput(family string, exit int, lines []string, raw string) string {
	clean := func(line string) string { return strings.TrimSpace(vitestANSISequence.ReplaceAllString(line, "")) }
	goRunner := strings.HasPrefix(family, "go ") || family == "gotestsum"
	passing := map[string]bool{}
	if goRunner && exit != 0 {
		for _, line := range lines {
			if m := goResult.FindStringSubmatch(clean(line)); m != nil {
				// A name can recur in other packages or under -count. Keep its
				// progress if any occurrence failed.
				if prev, exists := passing[m[2]]; !exists || prev {
					passing[m[2]] = m[1] != "FAIL"
				}
			}
		}
	}
	var kept, warnings []string
	seen := map[string]bool{}
	packages, passed, skipped, progress := 0, 0, 0, 0
	for _, line := range lines {
		s := clean(line)
		if warningLine.MatchString(s) && exit == 0 {
			if !seen[s] && len(warnings) < 15 {
				warnings = append(warnings, line)
				seen[s] = true
			}
			continue
		}
		if exit != 0 && goRunner && strings.HasPrefix(line, " ") &&
			!goResult.MatchString(s) && !goProgress.MatchString(s) {
			// Test log payloads and assertion diffs may themselves look like
			// passing packages, checkmarks or a row of progress dots.
			kept = append(kept, line)
			continue
		}
		switch {
		case goRunner && goOK.MatchString(s):
			packages++
		case goRunner && goEmpty.MatchString(s):
			skipped++
		case goRunner && (s == "PASS" || strings.HasPrefix(s, "coverage: ") && exit == 0):
			progress++
		case goRunner && goProgress.MatchString(s):
			name := goProgress.FindStringSubmatch(s)[1]
			if exit != 0 && !passing[name] {
				kept = append(kept, line)
			} else {
				progress++
			}
		case goRunner && goResult.MatchString(s):
			switch goResult.FindStringSubmatch(s)[1] {
			case "PASS":
				passed++
			case "SKIP":
				skipped++
			default:
				kept = append(kept, line)
			}
		case (!goRunner || family == "gotestsum") && greenSpec.MatchString(s):
			// A check mark may stand for a test, file, package or shard.
			// Trust the runner's own totals instead of counting these as tests.
			progress++
		case family == "pytest" && pytestDots.MatchString(s) && (exit == 0 || strings.Contains(s, "%]")):
			progress++
		case family == "golangci-lint" && (strings.HasPrefix(s, "level=info ") || strings.HasPrefix(s, "INFO [")):
			progress++
		case s == "" && exit == 0:
		default:
			kept = append(kept, line)
		}
	}
	if passed+packages+skipped+progress == 0 {
		return raw
	}
	if exit != 0 {
		if len(kept) == 0 {
			return raw
		}
		return strings.Join(kept, "\n") + "\n"
	}
	var summary []string
	if packages > 0 {
		summary = append(summary, fmt.Sprintf("%d pkgs passed", packages))
	}
	if passed > 0 {
		summary = append(summary, fmt.Sprintf("%d tests passed", passed))
	}
	if skipped > 0 {
		summary = append(summary, fmt.Sprintf("%d skipped", skipped))
	}
	if len(summary) == 0 {
		summary = append(summary, "exit 0")
	}
	header := "✓ " + family + ": " + strings.Join(summary, ", ")
	return strings.Join(append(append([]string{header}, warnings...), kept...), "\n") + "\n"
}

func checksOutput(lines []string, raw string) string {
	passed := 0
	var kept []string
	for _, line := range lines {
		if ghGreen.MatchString(strings.TrimSpace(line)) {
			passed++
		} else {
			kept = append(kept, line)
		}
	}
	if passed == 0 {
		return raw
	}
	return strings.Join(append([]string{fmt.Sprintf("gh pr checks: %d passing/skipped", passed)}, kept...), "\n") + "\n"
}
