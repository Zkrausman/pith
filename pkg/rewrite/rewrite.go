// Package rewrite inserts a wrapper at verified Bash word boundaries. It never
// executes expansions, rebuilds argv from text, or pretty-prints a user's script.
package rewrite

import (
	"strings"
	"unicode/utf8"

	"mvdan.cc/sh/v3/syntax"
)

// Segment describes a single insertion. Argv is for classification and offline
// analysis only. Bash still evaluates the original source at execution time.
type Segment struct {
	Offset int
	Argv   []string
	Family string
}

type Plan struct {
	Command  string
	Segments []Segment
	// SingleOutput is false when a historical combined capture cannot safely
	// be attributed to one command (including the left side of a pipeline).
	SingleOutput bool
}

func Prefix(path string) string {
	if path == "" {
		path = "pith"
	}
	if strings.IndexFunc(path, func(c rune) bool {
		return !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("_./+-", c))
	}) >= 0 {
		path = "'" + strings.ReplaceAll(path, "'", "'\"'\"'") + "'"
	}
	return path + " exec -- "
}

func Bash(command, executable string) Plan {
	unchanged := Plan{Command: command}
	if len(command) > 1<<20 || strings.ContainsRune(command, 0) || !utf8.ValidString(command) {
		return unchanged
	}
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(command), "")
	if err != nil {
		return unchanged
	}
	// A function can shadow an external program even when its declaration is
	// nested in a conditional or group. Only Bash can resolve those calls.
	for node := range syntax.Preorder(file) {
		if _, ok := node.(*syntax.FuncDecl); ok {
			return unchanged
		}
	}
	var plan Plan
	other := false
	var visit func(*syntax.Stmt, bool)
	visit = func(stmt *syntax.Stmt, consumer bool) {
		if stmt.Background || stmt.Coprocess || stmt.Negated || stmt.Disown {
			other = true
			return
		}
		for _, r := range stmt.Redirs {
			// Only fd duplication that already combines stderr with stdout.
			if r.Op != syntax.DplOut || r.N == nil || r.N.Value != "2" || r.Word == nil || r.Word.Lit() != "1" {
				other = true
				return
			}
		}
		switch c := stmt.Cmd.(type) {
		case *syntax.BinaryCmd:
			switch c.Op {
			case syntax.AndStmt, syntax.OrStmt:
				visit(c.X, false)
				visit(c.Y, false)
			case syntax.Pipe, syntax.PipeAll:
				other = true
				visit(c.Y, true)
			default:
				other = true
			}
		case *syntax.CallExpr:
			if len(c.Args) == 0 {
				other = true
				return
			}
			argv := make([]string, len(c.Args))
			for i, word := range c.Args {
				v, ok := literal(word.Parts, false)
				if !ok {
					other = true
					return
				}
				argv[i] = v
			}
			for _, a := range c.Assigns {
				// A substitution inside double quotes can still run a command.
				// Only allow static assignment values, just as for argv.
				if a.Value != nil {
					if _, ok := literal(a.Value.Parts, false); !ok {
						other = true
						return
					}
				}
				if a.Name == nil || a.Index != nil || a.Array != nil || a.Append {
					other = true
					return
				}
				switch a.Name.Value {
				case "PITH_RAW", "PITH_STORAGE_PATH", "PITH_TEE_DIR", "PATH", "LD_PRELOAD", "LD_LIBRARY_PATH", "BASH_ENV", "ENV",
					"GOFLAGS", "GIT_EXTERNAL_DIFF", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT", "RIPGREP_CONFIG_PATH", "NODE_OPTIONS":
					other = true
					return
				}
			}
			family := Family(argv)
			if family == "" || (family == "cat" && ReadingRecovery(argv[1:])) || (consumer && family != "rg" && family != "grep") {
				// A successful cd is silent. No assumptions about other commands.
				if argv[0] != "cd" || len(argv) != 2 || argv[1] == "-" {
					other = true
				}
				return
			}
			plan.Segments = append(plan.Segments, Segment{int(c.Args[0].Pos().Offset()), argv, family})
		default:
			other = true
		}
	}
	for _, stmt := range file.Stmts {
		visit(stmt, false)
	}
	if len(plan.Segments) == 0 {
		return unchanged
	}
	prefix := Prefix(executable)
	var out strings.Builder
	start := 0
	for _, s := range plan.Segments {
		out.WriteString(command[start:s.Offset])
		out.WriteString(prefix)
		start = s.Offset
	}
	out.WriteString(command[start:])
	plan.Command = out.String()
	plan.SingleOutput = len(plan.Segments) == 1 && !other
	return plan
}

// Only inspect literal words. Quoted patterns can contain any shell punctuation.
// Unknown argv (substitution, globbing, brace expansion) must never turn into
// write flags or a different subcommand after the hook makes its decision.
func literal(parts []syntax.WordPart, quoted bool) (string, bool) {
	var b strings.Builder
	for _, part := range parts {
		switch w := part.(type) {
		case *syntax.Lit:
			if !quoted && strings.ContainsAny(w.Value, "*?[]{}\\") {
				return "", false
			}
			if quoted && strings.ContainsAny(w.Value, "\\") {
				// Backslash only quotes these characters in double quotes.
				for i := 0; i < len(w.Value); i++ {
					if w.Value[i] == '\\' && i+1 < len(w.Value) && strings.ContainsRune("$`\"\\\n", rune(w.Value[i+1])) {
						i++
						if w.Value[i] == '\n' {
							continue
						}
					}
					b.WriteByte(w.Value[i])
				}
			} else {
				b.WriteString(w.Value)
			}
		case *syntax.SglQuoted:
			if w.Dollar {
				return "", false
			}
			b.WriteString(w.Value)
		case *syntax.DblQuoted:
			if w.Dollar {
				return "", false
			}
			s, ok := literal(w.Parts, true)
			if !ok {
				return "", false
			}
			b.WriteString(s)
		default:
			return "", false
		}
	}
	return b.String(), true
}
