package parser

import (
	"fmt"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"pith/pkg/rewrite"
)

// Only a single revision:path denotes a file inspection. An empty revision
// denotes the index, and additional arguments may name other objects or paths.
func gitBlobPath(argv []string) string {
	args := rewrite.GitSubcommand(argv[1:])
	if len(args) != 2 || args[0] != "show" || strings.HasPrefix(args[1], "-") {
		return ""
	}
	rev, path, _ := strings.Cut(args[1], ":")
	if rev == "" {
		return ""
	}
	return path
}

func gitBlobHint(argv []string) string {
	words := make([]string, len(argv))
	for i, arg := range argv {
		word, err := syntax.Quote(arg, syntax.LangBash)
		if err != nil {
			return ""
		}
		if i == len(argv)-1 && word == arg {
			word = "'" + arg + "'"
		}
		words[i] = word
	}
	return fmt.Sprintf("[pith: inspect with %s | sed -n 'START,ENDp']\n", strings.Join(words, " "))
}

type fileDiff struct {
	path     string
	add, del int
	header   []string
	meta     []string
	hunks    []diffHunk
}
type diffHunk struct {
	lines    []string
	add, del int
	large    bool
}

func diffOutput(lines []string, raw string) string {
	var prefix []string
	var files []*fileDiff
	var file *fileDiff
	var hunk *diffHunk
	for _, line := range lines {
		// In a multi-commit git log -p, commit headers separate patches.
		// Otherwise the next subject can disappear inside an elided hunk.
		if file != nil && gitLogCommitRegex.MatchString(line) {
			file, hunk = nil, nil
		}
		if strings.HasPrefix(line, "diff --git ") {
			path := strings.TrimPrefix(line, "diff --git ")
			if _, p, ok := strings.Cut(path, " b/"); ok {
				path = p
			}
			file = &fileDiff{path: path, header: prefix}
			prefix = nil
			files = append(files, file)
			hunk = nil
			continue
		}
		if file == nil {
			prefix = append(prefix, line)
			continue
		}
		if strings.HasPrefix(line, "@@ ") {
			file.hunks = append(file.hunks, diffHunk{})
			hunk = &file.hunks[len(file.hunks)-1]
		}
		if hunk == nil {
			switch {
			case strings.HasPrefix(line, "+++ b/"):
				file.path = strings.TrimSuffix(strings.TrimPrefix(line, "+++ b/"), "\t")
			case strings.HasPrefix(line, "--- a/") && strings.HasPrefix(file.path, "\""):
				file.path = strings.TrimPrefix(line, "--- a/")
			case strings.HasPrefix(line, "index "), strings.HasPrefix(line, "old mode "), strings.HasPrefix(line, "new mode "), strings.HasPrefix(line, "--- "), strings.HasPrefix(line, "+++ "):
			default:
				file.meta = append(file.meta, line)
			}
			continue
		}
		if strings.HasPrefix(line, "+") {
			file.add++
			hunk.add++
		}
		if strings.HasPrefix(line, "-") {
			file.del++
			hunk.del++
		}
		if len(line) > 2000 || (strings.Contains(line, "data:") && strings.Contains(line, ";base64,")) {
			hunk.large = true
		}
		hunk.lines = append(hunk.lines, line)
	}
	if len(files) == 0 {
		return raw
	}
	var b strings.Builder
	large := len(lines) > 350
	if large {
		fmt.Fprintf(&b, "[pith: %d files]\n", len(files))
		for _, f := range files {
			fmt.Fprintf(&b, "%s +%d/-%d\n", f.path, f.add, f.del)
		}
	}
	used := 0
	var remaining []string
	for _, f := range files {
		for _, line := range f.header {
			fmt.Fprintln(&b, line)
		}
		var kept []string
		omitted, add, del := 0, 0, 0
		for _, h := range f.hunks {
			if isBundle(f.path) || h.large {
				add += h.add
				del += h.del
				continue
			}
			n := len(h.lines)
			if large {
				n = min(n, 220-used)
			}
			kept = append(kept, h.lines[:n]...)
			used += n
			if n < len(h.lines) {
				omitted++
			}
		}
		if add+del > 0 {
			fmt.Fprintf(&b, "[pith: elided lockfile/bundle diff for %s: +%d/-%d lines]\n", f.path, add, del)
		}
		if len(kept) > 0 || len(f.meta) > 0 || len(f.hunks) == 0 {
			fmt.Fprintf(&b, "diff %s\n", f.path)
			for _, line := range f.meta {
				fmt.Fprintln(&b, line)
			}
			for _, line := range kept {
				fmt.Fprintln(&b, line)
			}
		}
		if omitted > 0 {
			remaining = append(remaining, fmt.Sprintf("%s (%d hunks)", f.path, omitted))
		}
	}
	for _, line := range prefix {
		fmt.Fprintln(&b, line)
	}
	if len(remaining) > 0 {
		fmt.Fprintln(&b, "[pith: remaining changed files/hunks]")
		fmt.Fprintln(&b, strings.Join(remaining, "\n"))
	}
	return b.String()
}

func statusOutput(lines []string, raw string) string {
	if len(lines) == 0 || !(strings.HasPrefix(lines[0], "On branch ") || strings.HasPrefix(lines[0], "HEAD detached ")) {
		return raw
	}
	var b strings.Builder
	fmt.Fprintln(&b, lines[0])
	for _, line := range lines[1:] {
		v := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "\t"):
			v = "  " + strings.TrimPrefix(line, "\t")
		case v == "", strings.HasPrefix(v, `(use "git `), strings.HasPrefix(v, "no changes added to commit"), strings.HasPrefix(v, "nothing added to commit"):
			continue
		case v == "Changes to be committed:":
			v = "Staged:"
		case v == "Changes not staged for commit:":
			v = "Modified:"
		case v == "Untracked files:":
			v = "Untracked:"
		}
		fmt.Fprintln(&b, v)
	}
	return b.String()
}

func logOutput(args, lines []string, raw string) string {
	for _, a := range args {
		if a == "-p" || a == "--patch" || strings.HasPrefix(a, "-p") && !strings.HasPrefix(a, "--") {
			return diffOutput(lines, raw)
		}
	}
	if slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "--stat") }) {
		return raw
	}
	var b strings.Builder
	for i := 0; i < len(lines); {
		m := gitLogCommitRegex.FindStringSubmatch(lines[i])
		if m == nil {
			return raw
		}
		i++
		var author, date, subject string
		for i < len(lines) && !strings.HasPrefix(lines[i], "commit ") {
			line := lines[i]
			switch {
			case strings.HasPrefix(line, "Author:"):
				author = strings.TrimSpace(strings.TrimPrefix(line, "Author:"))
				if s, _, ok := strings.Cut(author, " <"); ok {
					author = s
				}
			case strings.HasPrefix(line, "Date:"):
				date = strings.TrimSpace(strings.TrimPrefix(line, "Date:"))
			case strings.HasPrefix(line, "    ") && subject == "":
				subject = strings.TrimSpace(line)
			}
			i++
		}
		if author == "" || date == "" || subject == "" {
			return raw
		}
		fmt.Fprintf(&b, "%s | %s | %s | %s\n", m[1][:8], date, author, subject)
	}
	return b.String()
}
