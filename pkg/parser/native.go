package parser

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"pith/pkg/rewrite"
)

// Native is selected only for the recoverable exec path. Legacy completed-
// output integrations have no recovery channel and retain their own parsers.
type Native struct {
	Argv []string
	Exit int
}

var _ Parser = Native{}

func (n Native) Name() string {
	return n.NameForOutput("")
}

// NameForOutput keeps telemetry and parsing in sync when a blob contains a patch.
func (n Native) NameForOutput(raw string) string {
	switch rewrite.Family(n.Argv) {
	case "git show":
		if gitBlobPath(n.Argv) != "" && !strings.HasPrefix(raw, "diff --git ") && !strings.Contains(raw, "\ndiff --git ") {
			return "outline"
		}
		return "diff"
	case "git diff":
		return "diff"
	case "git log":
		return "log"
	case "git status":
		return "status"
	case "cat":
		return "outline"
	case "rg", "grep":
		return "search"
	case "gh pr checks":
		return "checks"
	case "find", "tree":
		return "listing"
	case "":
		return "raw"
	default:
		return "tests"
	}
}

func (n Native) CanParse(cmd string, args []string) bool {
	return rewrite.Family(append([]string{cmd}, args...)) != ""
}

func (n Native) Parse(raw string) string {
	if raw == "" || strings.ContainsRune(raw, 0) || !utf8.ValidString(raw) || strings.Count(raw, "\n") > 500000 {
		return raw
	}
	name := n.NameForOutput(raw)
	if n.Exit != 0 && name != "tests" && name != "checks" {
		return raw
	}
	lines := strings.Split(strings.TrimSuffix(raw, "\n"), "\n")
	switch name {
	case "outline":
		if n.Argv[0] == "cat" && rewrite.ReadingRecovery(n.Argv[1:]) {
			return raw
		}
		return outline(n.Argv, raw, lines)
	case "search":
		return searchOutput(lines, raw)
	case "diff":
		return diffOutput(lines, raw)
	case "log":
		return logOutput(n.Argv, lines, raw)
	case "status":
		return statusOutput(lines, raw)
	case "tests":
		return testOutput(rewrite.Family(n.Argv), n.Exit, lines, raw)
	case "checks":
		return checksOutput(lines, raw)
	case "listing":
		if len(lines) > 120 {
			return fmt.Sprintf("%s\n[pith: %d more entries]\n%s\n", strings.Join(lines[:60], "\n"), len(lines)-70, strings.Join(lines[len(lines)-10:], "\n"))
		}
	}
	return raw
}

func isBundle(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	switch base {
	case "package-lock.json", "npm-shrinkwrap.json", "pnpm-lock.yaml", "yarn.lock", "go.sum", "cargo.lock", "composer.lock", "bun.lock", "poetry.lock", "uv.lock":
		return true
	}
	return strings.HasSuffix(base, ".min.js") || strings.HasSuffix(base, ".min.css") || strings.HasSuffix(base, ".js.map")
}

func clip(s string, limit int) string {
	if len(s) <= limit || utf8.RuneCountInString(s) <= limit {
		return s
	}
	for i := range s {
		if limit == 1 {
			return s[:i] + "…"
		}
		limit--
	}
	return s
}

var symbolLine = regexp.MustCompile(`^(?:(?:async\s+)?(?:func|function|type|class|export|def|interface|struct|enum|trait|fn)\s+|#{1,6}\s+)`)

func outline(argv []string, raw string, lines []string) string {
	short := len(lines) <= 200
	if short {
		for _, line := range lines {
			if len(line) > 500 && utf8.RuneCountInString(line) > 500 {
				short = false
				break
			}
		}
		if short {
			return raw
		}
	}
	args := argv[1:]
	if argv[0] == "git" {
		args = []string{gitBlobPath(argv)}
	}
	bundle := false
	for _, arg := range args {
		bundle = bundle || isBundle(arg)
	}
	for _, line := range lines {
		if len(line) > 2000 && utf8.RuneCountInString(line) > 2000 {
			bundle = true
			break
		}
	}
	var b strings.Builder
	if bundle {
		fmt.Fprintf(&b, "[pith: lockfile/bundle, %d lines, %d bytes]\n", len(lines), len(raw))
		for _, line := range lines[:min(25, len(lines))] {
			b.WriteString(clip(line, 180))
			b.WriteByte('\n')
		}
		if argv[0] == "git" {
			b.WriteString(gitBlobHint(argv))
		}
		return b.String()
	}
	if len(lines) <= 200 {
		return raw
	}
	fmt.Fprintf(&b, "[pith: %d lines, %d bytes]\n", len(lines), len(raw))
	for i, line := range lines {
		if i == 70 {
			b.WriteString("[symbols]\n")
		}
		if i == len(lines)-40 {
			b.WriteString("[tail]\n")
		}
		if i < 70 || i >= len(lines)-40 || symbolLine.MatchString(strings.TrimSpace(line)) {
			fmt.Fprintf(&b, "%d: %s\n", i+1, line)
		}
	}
	if argv[0] == "git" {
		b.WriteString(gitBlobHint(argv))
		return b.String()
	}
	path := "<file>"
	if len(args) == 1 && !strings.HasPrefix(args[0], "-") && !strings.ContainsAny(args[0], "\r\n") {
		path = "'" + strings.ReplaceAll(args[0], "'", "'\"'\"'") + "'"
	}
	fmt.Fprintf(&b, "[pith: inspect with sed -n 'START,ENDp' %s]\n", path)
	return b.String()
}
