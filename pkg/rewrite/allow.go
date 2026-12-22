package rewrite

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var recoveryLog = regexp.MustCompile(`^[0-9]{13}-[0-9a-f]{8}\.log$`)

// KnownFamily validates labels from aggregate counters. Includes retired
// families whose past costs must remain visible. It never grants execution.
func KnownFamily(name string) bool {
	switch name {
	case "git status", "git diff", "git log", "git show", "git branch",
		"gh pr checks", "gh pr list", "gh pr view", "gh run view",
		"go test", "go vet", "go build", "npm test", "playwright", "vitest",
		"golangci-lint", "gotestsum", "pytest", "rg", "grep", "cat", "find", "tree", "du":
		return true
	}
	return false
}

// ReadingRecovery recognizes a recovery capture even in a custom directory.
// A standalone cat should never produce a second outline of the same bytes.
func ReadingRecovery(args []string) bool {
	for _, name := range args {
		if strings.Contains(name, "/.pith/tee/") || recoveryLog.MatchString(filepath.Base(name)) {
			return true
		}
	}
	return false
}

// Family is the shared, positive policy boundary for both the hook and exec.
// Reject unlisted programs and explicit command-running or output flags even
// on direct invocations. Project test suites still run their own project code.
func Family(a []string) string {
	if len(a) == 0 {
		return ""
	}
	args := a[1:]
	switch a[0] {
	case "git":
		return gitFamily(args)
	case "gh":
		if len(args) < 2 || flags(args, "--template", "-t", "--web", "-w", "--watch") ||
			(flags(args, "--json") && !flags(args, "--jq", "-q")) {
			return ""
		}
		switch args[0] + " " + args[1] {
		case "pr checks", "pr list", "pr view", "run view":
			return "gh " + args[0] + " " + args[1]
		}
	case "go":
		if len(args) == 0 || goWriter(args[1:]) {
			return ""
		}
		switch args[0] {
		case "test", "vet":
			return "go " + args[0]
		}
	case "npm":
		if len(args) > 0 && (args[0] == "test" || args[0] == "run" && len(args) > 1 && strings.HasPrefix(args[1], "test")) && !testWriter(args) {
			return "npm test"
		}
	case "npx":
		if len(args) > 0 && (args[0] == "playwright" || args[0] == "vitest") {
			return Family(args)
		}
	case "playwright":
		if len(args) > 0 && args[0] == "test" && !testWriter(args) {
			return "playwright"
		}
	case "vitest":
		if !testWriter(args) && (len(args) == 0 || !slices.Contains([]string{"init", "config", "list", "related:watch"}, args[0])) {
			return "vitest"
		}
	case "golangci-lint":
		if len(args) > 0 && args[0] == "run" && !testWriter(args) {
			return "golangci-lint"
		}
	case "gotestsum":
		if !testWriter(args) && !flags(args, "--raw-command", "--post-run-command") && !goWriter(args) {
			return "gotestsum"
		}
	case "pytest":
		if !testWriter(args) && !flags(args, "--log-file", "--basetemp", "--collect-only", "--json-report") {
			return a[0]
		}
	case "rg", "grep":
		if !flags(args, "--pre", "--pre-glob", "--json", "--null", "--null-data", "--count", "--count-matches", "--files-with-matches", "--files-without-match", "--quiet", "--generate") &&
			!machineSearch(args) {
			return a[0]
		}
	case "cat":
		if len(args) != 0 {
			return "cat"
		}
	case "find":
		if !flags(args, "-delete", "-exec", "-execdir", "-ok", "-okdir", "-fprint", "-fprint0", "-fprintf", "-fls", "-print0", "-printf", "-files0-from") {
			return "find"
		}
	case "tree":
		if !shortFlags(args, "oJXH") && !flags(args, "--output", "--fromfile") {
			return "tree"
		}
	case "du":
		if !flags(args, "--null") && !shortFlags(args, "0") {
			return "du"
		}
	}
	return ""
}

// The Go flag package accepts both single and double dashes and -flag=value.
func goWriter(args []string) bool {
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			continue
		}
		flag, _, _ := strings.Cut(strings.TrimLeft(a, "-"), "=")
		switch strings.TrimPrefix(flag, "test.") {
		case "json", "exec", "toolexec", "o", "c", "coverprofile", "cpuprofile", "memprofile", "trace", "blockprofile", "mutexprofile", "outputdir", "fix", "vettool", "overlay", "modfile", "gocoverdir", "work":
			return true
		}
	}
	return false
}

func testWriter(args []string) bool {
	for i, a := range args {
		if a == "--reporter" && i+1 < len(args) && slices.Contains([]string{"json", "junit", "blob", "html"}, args[i+1]) {
			return true
		}
	}
	return flags(args, "--fix", "--update", "--update-snapshots", "--updateSnapshot", "-u",
		"--output", "--outputFile", "--output-file", "--json", "--junitxml", "--junit-xml", "--jsonfile",
		"--junitfile", "--watch", "--ui", "--write", "--init", "--reporter=json", "--reporter=junit",
		"--reporter=blob", "--reporter=html", "--report-file", "--script-shell", "--shell", "--package", "--browser.install")
}

func flags(args []string, names ...string) bool {
	for _, a := range args {
		for _, name := range names {
			if a == name || strings.HasPrefix(a, name+"=") {
				return true
			}
		}
	}
	return false
}

// A numeric argument such as -C10 or a glob in -gCODE must not be
// interpreted as a bundle of independent short switches.
func machineSearch(args []string) bool {
	for _, v := range args {
		if v == "--" {
			break
		}
		if !strings.HasPrefix(v, "-") || strings.HasPrefix(v, "--") {
			continue
		}
		for _, flag := range v[1:] {
			if strings.ContainsRune("ABCefgtTjMmD", flag) {
				break
			}
			if strings.ContainsRune("0zcqZlL", flag) {
				return true
			}
		}
	}
	return false
}

func shortFlags(args []string, letters string) bool {
	for _, v := range args {
		if v == "--" {
			break
		}
		if strings.HasPrefix(v, "-") && !strings.HasPrefix(v, "--") && strings.ContainsAny(v[1:], letters) {
			return true
		}
	}
	return false
}

func gitFamily(args []string) string {
	for len(args) > 0 {
		if args[0] == "-C" && len(args) > 1 {
			args = args[2:]
			continue
		}
		if args[0] == "--no-pager" || args[0] == "--no-optional-locks" {
			args = args[1:]
			continue
		}
		break
	}
	if len(args) == 0 {
		return ""
	}
	sub, opts := args[0], args[1:]
	switch sub {
	case "status":
		for _, v := range opts {
			if v == "--" {
				break
			}
			if !strings.HasPrefix(v, "-") {
				continue
			}
			if strings.HasPrefix(v, "--") {
				name, _, _ := strings.Cut(v, "=")
				switch name {
				case "--branch", "--show-stash", "--long", "--verbose", "--untracked-files", "--ignored", "--ignore-submodules", "--renames", "--no-renames", "--find-renames", "--ahead-behind", "--no-ahead-behind":
				default:
					return ""
				}
			} else if v != "-uall" && v != "-uno" && v != "-unormal" && strings.Trim(v[1:], "bvu") != "" {
				return ""
			}
		}
	case "branch":
		// Positional names create branches unless --list was explicit.
		list := false
		for _, v := range opts {
			switch v {
			case "-l", "--list":
				list = true
			case "-a", "--all", "-r", "--remotes", "-v", "-vv", "--verbose", "-av", "-avv", "-va", "-rv", "-rvv", "--show-current", "--no-color", "--merged", "--no-merged", "--contains", "--no-contains":
			default:
				if !list || strings.HasPrefix(v, "-") {
					return ""
				}
			}
		}
	case "diff", "log", "show":
		if shortFlags(opts, "z") {
			return ""
		}
		for _, v := range opts {
			if v == "--" {
				break
			}
			name, _, _ := strings.Cut(v, "=")
			if strings.HasPrefix(name, "--") {
				// Git accepts unique long-option abbreviations.
				for _, bad := range []string{"--output", "--ext-diff", "--textconv", "--format", "--pretty", "--raw", "--numstat", "--name-only", "--name-status", "--binary", "--exit-code", "--quiet", "--no-index", "--open-files-in-pager", "--show-signature", "--porcelain", "--check", "--oneline"} {
					if strings.HasPrefix(bad, name) {
						return ""
					}
				}
				if strings.HasPrefix("--word-diff", name) && strings.HasSuffix(v, "=porcelain") {
					return ""
				}
			}
		}
	default:
		return ""
	}
	return "git " + sub
}
