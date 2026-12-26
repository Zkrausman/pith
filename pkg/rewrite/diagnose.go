package rewrite

import (
	"path"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// Diagnosis is only for offline replay. A single eligible segment has Argv for
// Preview. A missed opportunity has either a fixed blocker or a normalized
// family. An empty diagnosis is unattributable or already wrapped.
type Diagnosis struct {
	Family, Blocker string
	Argv            []string
}

// Diagnose always defers eligibility to the real hook policy. Only the offline
// caller pays for explaining a refusal. Never split a combined output by bytes
// or charge it to each segment of the same command.
func Diagnose(command, executable string) Diagnosis {
	if plan := Bash(command, executable); plan.SingleOutput {
		s := plan.Segments[0]
		return Diagnosis{Family: s.Family, Argv: s.Argv}
	}
	if len(command) > 1<<20 {
		return Diagnosis{}
	}
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(command), "")
	if err != nil {
		return Diagnosis{}
	}
	var known, redirected, pipeline, expansion, preamble, wrapped bool
	var families []string
	syntax.Walk(file, func(node syntax.Node) bool {
		switch n := node.(type) {
		case *syntax.Stmt:
			for _, r := range n.Redirs {
				if r.Op != syntax.DplOut || r.N == nil || r.N.Value != "2" || r.Word == nil || r.Word.Lit() != "1" {
					redirected = true
				}
			}
			preamble = preamble || n.Negated || n.Background || n.Coprocess || n.Disown
		case *syntax.BinaryCmd:
			pipeline = pipeline || n.Op == syntax.Pipe || n.Op == syntax.PipeAll
		case *syntax.TimeClause, *syntax.Subshell, *syntax.Block:
			preamble = true
		case *syntax.FuncDecl:
			preamble = true
			return false // the body is a definition, not a separate tool call
		case *syntax.Redirect, *syntax.CmdSubst, *syntax.ProcSubst:
			return false
		case *syntax.CallExpr:
			if len(n.Args) == 0 {
				preamble = true
				return false
			}
			argv := make([]string, len(n.Args))
			for i, w := range n.Args {
				word, ok := literal(w.Parts, false)
				expansion = expansion || !ok
				argv[i] = word
			}
			for _, a := range n.Assigns {
				if a.Value != nil {
					_, ok := literal(a.Value.Parts, false)
					expansion = expansion || !ok
				}
			}
			if len(n.Assigns) > 0 && Family(argv) != "" {
				preamble = true
			}
			if argv[0] == "cd" && len(argv) == 2 && argv[1] != "-" {
				return false
			}
			switch argv[0] {
			case "set", "export", "source", ".", "unset", "umask", "ulimit":
				preamble = true
				return false
			}
			a := unwrapPreamble(argv)
			preamble = preamble || len(a) != len(argv)
			if len(a) == 0 {
				return false
			}
			program := strings.TrimSuffix(strings.ToLower(path.Base(strings.ReplaceAll(a[0], "\\", "/"))), ".exe")
			preamble = preamble || a[0] != program
			if program == "pith" || program == "rtk" || program == "cat" && ReadingRecovery(a[1:]) {
				wrapped = true
				return false
			}
			name, isKnown := programFamily(program, a[1:])
			known = known || isKnown
			families = append(families, name)
			return false // never inspect code inside substitutions as a separate call
		}
		return true
	})
	if wrapped || len(families) == 0 {
		return Diagnosis{}
	}
	if !known {
		if len(families) > 1 {
			return Diagnosis{Family: "shell script"}
		}
		return Diagnosis{Family: families[0]}
	}
	switch {
	case pipeline:
		return Diagnosis{Blocker: "pipeline"}
	case len(families) > 1:
		return Diagnosis{Blocker: "multi_segment_mixed"}
	case redirected:
		return Diagnosis{Blocker: "redirection"}
	case expansion:
		return Diagnosis{Blocker: "expansion_or_glob"}
	case preamble:
		return Diagnosis{Blocker: "preamble"}
	default:
		return Diagnosis{Blocker: "unlisted_flag"}
	}
}

func unwrapPreamble(a []string) []string {
	for len(a) > 0 {
		p := a[0]
		switch p {
		case "env", "sudo", "time", "command", "exec", "timeout", "nice", "nohup", "builtin":
			a = a[1:]
			for len(a) > 0 && (strings.HasPrefix(a[0], "-") || p == "env" && strings.Contains(a[0], "=")) {
				valued := slices.Contains([]string{"-u", "-g", "-n", "-k", "-s", "-C", "--chdir", "--signal", "--kill-after"}, a[0])
				if p == "sudo" && a[0] == "-n" {
					valued = false
				}
				a = a[1:]
				if valued && len(a) > 0 {
					a = a[1:]
				}
			}
			if p == "timeout" && len(a) > 0 {
				a = a[1:]
			}
		default:
			return a
		}
	}
	return a
}

// Only public tool names and a bounded vocabulary of verbs can reach the
// report. In particular the second word of a shell command is often a path,
// script name, pattern, private project or URL, not a subcommand.
func programFamily(p string, args []string) (string, bool) {
	var verbs string
	switch p {
	case "git":
		for len(args) > 0 && strings.HasPrefix(args[0], "-") {
			valued := slices.Contains([]string{"-C", "-c", "--work-tree", "--git-dir", "--namespace"}, args[0])
			args = args[1:]
			if valued && len(args) > 0 {
				args = args[1:]
			}
		}
		verbs = "add apply archive blame branch cat-file check-ignore checkout cherry-pick clean clone commit config describe diff fetch for-each-ref grep init log ls-files ls-remote ls-tree merge merge-base mv pull push rebase reflog remote reset restore rev-list rev-parse rm show show-ref stash status submodule switch tag worktree"
	case "go":
		verbs = "build clean doc env fix fmt generate get install list mod run test tool version vet work"
	case "gh":
		if len(args) > 1 && KnownFamily("gh "+args[0]+" "+args[1]) {
			label := "gh " + args[0] + " " + args[1]
			return label, Family([]string{p, args[0], args[1]}) == label
		}
		verbs = "api auth issue pr release repo run workflow"
	case "npm", "pnpm", "yarn", "bun":
		if p == "npm" && len(args) > 1 && args[0] == "run" && strings.HasPrefix(args[1], "test") {
			return "npm test", true
		}
		verbs = "add audit build ci exec install lint list ls pack publish remove run start test update view why"
	case "npx":
		if len(args) > 0 && (args[0] == "vitest" || args[0] == "playwright") {
			return args[0], true
		}
		verbs = "eslint prettier tsc"
	case "cargo", "rustup":
		verbs = "add bench build check clean clippy doc fmt install metadata run test tree update"
	case "docker", "podman":
		verbs = "build compose container exec image images info inspect logs ps pull push run version"
	case "kubectl", "helm":
		verbs = "apply config delete describe diff exec get install list logs repo rollout status upgrade version"
	case "pip", "pip3", "uv", "poetry":
		verbs = "add build check freeze install list lock pip run show sync uninstall"
	case "make", "just", "gradle", "mvn":
		verbs = "all build check clean compile install lint package run test verify"
	case "dotnet":
		verbs = "add build clean format list new pack publish restore run test tool"
	case "terraform":
		verbs = "apply destroy fmt init output plan show state validate version"
	case "aws":
		verbs = "cloudformation cloudwatch ec2 ecr ecs iam lambda logs s3 s3api sts"
	case "python", "python3":
		return "python", false
	case "rg", "grep", "cat", "find", "tree", "playwright", "vitest", "golangci-lint", "gotestsum", "pytest":
		return p, true
	case "du", "ls", "pwd", "head", "tail", "wc", "sort", "uniq", "cut", "awk", "sed", "tr", "xargs", "printf", "echo",
		"date", "stat", "file", "which", "type", "test", "mkdir", "cp", "mv", "rm", "touch", "chmod", "ln", "readlink", "realpath",
		"bash", "sh", "zsh", "pwsh", "powershell", "curl", "wget", "jq", "yq", "sqlite3", "node", "deno", "ruby", "perl",
		"java", "rustc", "gcc", "clang", "cmake", "ninja", "ps", "df", "free", "uname", "id", "diff", "tar", "unzip", "zip",
		"sha256sum", "gofmt", "fd", "ag", "bat", "less", "eslint", "tsc", "ruff", "lsblk", "strace", "systemctl", "journalctl",
		"nl", "od", "tee", "plutil", "osascript", "open", "man":
		return p, false
	default:
		return "other", false
	}
	if len(args) > 0 && slices.Contains(strings.Fields(verbs), args[0]) {
		label := p + " " + args[0]
		return label, Family([]string{p, args[0]}) == label
	}
	return p, (p == "git" || p == "go") && len(args) > 0 && args[0] == ""
}
