package discover

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/js"
)

// Static extraction only. No JS runtime, subprocess, expansion or lookup of
// files referenced by a script. Keep one position per call, even when a cmd
// is dynamic, so a later output cannot slide into an earlier slot.
type slot struct {
	command string
	index   int
	plain   bool // text(result.output) emits bytes, even for JSON-looking stdout
}

func commandsJS(source string) []slot {
	if len(source) > 1<<20 || !strings.Contains(source, "exec_command") {
		return nil
	}
	tree, err := js.Parse(parse.NewInputString(source), js.Options{})
	if err != nil {
		return nil
	}
	v := &callVisitor{constants: make(map[*js.Var]string), results: make(map[js.IExpr][]slot)}
	js.Walk(v, tree)
	if v.ambiguous {
		return nil
	}
	if v.emissions > 0 {
		if len(v.output) != len(v.commands) {
			return nil
		}
		seen := make([]bool, len(v.commands))
		for _, s := range v.output {
			if seen[s.index] {
				return nil
			}
			seen[s.index] = true
		}
		return v.output
	}
	return v.commands
}

type callVisitor struct {
	constants        map[*js.Var]string
	results          map[js.IExpr][]slot
	commands, output []slot
	emissions        int
	conditional      int
	ambiguous        bool
}

func conditional(n js.INode) bool {
	switch n := n.(type) {
	case *js.IfStmt, *js.CondExpr, *js.ForStmt, *js.ForInStmt, *js.ForOfStmt, *js.DoWhileStmt, *js.WhileStmt, *js.SwitchStmt, *js.FuncDecl, *js.ArrowFunc, *js.MethodDecl:
		return true
	case *js.BinaryExpr:
		return n.Op == js.AndToken || n.Op == js.OrToken || n.Op == js.NullishToken
	}
	return false
}

func (v *callVisitor) Enter(n js.INode) js.IVisitor {
	if conditional(n) {
		v.conditional++
	}
	switch n := n.(type) {
	case *js.VarDecl:
		if n.TokenType == js.ConstToken {
			for _, b := range n.List {
				if name, ok := b.Binding.(*js.Var); ok {
					if s, ok := v.literal(b.Default); ok {
						v.constants[name] = s
					}
				}
			}
		}
	case *js.CallExpr:
		dot, ok := n.X.(*js.DotExpr)
		if !ok || dot.Y.String() != "exec_command" {
			break
		}
		obj, ok := dot.X.(*js.Var)
		if !ok || string(obj.Name()) != "tools" {
			break
		}
		if v.conditional != 0 || dot.Optional || n.Optional || len(v.commands) >= 256 {
			v.ambiguous = true
			return nil
		}
		item := slot{command: v.command(n), index: len(v.commands)}
		v.commands = append(v.commands, item)
		v.results[n] = []slot{item}
	}
	return v
}

func (v *callVisitor) Exit(n js.INode) {
	if conditional(n) {
		v.conditional--
	}
	if v.conditional != 0 {
		return
	}
	switch n := n.(type) {
	case *js.VarDecl:
		for _, b := range n.List {
			items := v.resolve(b.Default)
			if len(items) == 0 {
				continue
			}
			switch name := b.Binding.(type) {
			case *js.Var:
				v.results[name] = items
			case *js.BindingArray:
				for i, entry := range name.List {
					if x, ok := entry.Binding.(*js.Var); ok && i < len(items) {
						v.results[x] = items[i : i+1]
					}
				}
			}
		}
	case *js.CallExpr:
		if name, ok := n.X.(*js.Var); ok && string(name.Name()) == "text" && len(n.Args.List) == 1 {
			v.emissions++
			v.output = append(v.output, v.resolve(n.Args.List[0].Value)...)
		}
	}
}

// Follow only unmodified results. A script that prints a summary, a slice or
// an unrelated status has not provided the raw output. Output order can also
// differ from call order (e.g. text(b) before text(a)).
func (v *callVisitor) resolve(expr js.IExpr) []slot {
	switch e := expr.(type) {
	case *js.Var:
		for e.Link != nil {
			e = e.Link
		}
		return v.results[e]
	case *js.GroupExpr:
		return v.resolve(e.X)
	case *js.UnaryExpr:
		if e.Op == js.AwaitToken {
			return v.resolve(e.X)
		}
	case *js.CallExpr:
		if items := v.results[e]; len(items) > 0 {
			return items
		}
		if d, ok := e.X.(*js.DotExpr); ok && len(e.Args.List) == 1 {
			if x, ok := d.X.(*js.Var); ok && string(x.Name()) == "Promise" && d.Y.String() == "all" {
				return v.resolve(e.Args.List[0].Value)
			}
		}
	case *js.ArrayExpr:
		var items []slot
		for _, entry := range e.List {
			item := v.resolve(entry.Value)
			if entry.Spread || len(item) != 1 || len(items) >= 256 {
				return nil
			}
			items = append(items, item[0])
		}
		return items
	case *js.DotExpr:
		if e.Y.String() == "output" {
			if items := v.resolve(e.X); len(items) == 1 {
				item := items[0]
				item.plain = true
				return []slot{item}
			}
		}
	}
	return nil
}

func (v *callVisitor) command(n *js.CallExpr) string {
	if len(n.Args.List) != 1 || n.Args.List[0].Rest {
		return ""
	}
	opts, ok := n.Args.List[0].Value.(*js.ObjectExpr)
	if !ok {
		return ""
	}
	var found bool
	var command string
	for _, p := range opts.List {
		if p.Spread || p.Name == nil || p.Name.Computed != nil {
			return ""
		}
		key := string(p.Name.Literal.Data)
		if p.Name.Literal.TokenType == js.StringToken {
			var valid bool
			key, valid = decodeString(p.Name.Literal)
			if !valid {
				return ""
			}
		}
		if key == "cmd" {
			if found {
				return ""
			}
			found = true
			command, _ = v.literal(p.Value)
		}
	}
	return command
}

func (v *callVisitor) literal(expr js.IExpr) (string, bool) {
	switch e := expr.(type) {
	case *js.Var:
		for e.Link != nil {
			e = e.Link
		}
		s, ok := v.constants[e]
		return s, ok
	case *js.GroupExpr:
		return v.literal(e.X)
	case *js.BinaryExpr:
		if e.Op == js.AddToken {
			a, ok := v.literal(e.X)
			if !ok {
				return "", false
			}
			b, ok := v.literal(e.Y)
			if ok && len(a)+len(b) <= 1<<20 {
				return a + b, true
			}
		}
	case *js.LiteralExpr:
		if e.TokenType == js.StringToken {
			return decodeString(e)
		}
	case *js.TemplateExpr:
		if e.Tag == nil && len(e.List) == 0 {
			return decodeString(e)
		}
	}
	return "", false
}

func decodeString(expr js.JSONer) (string, bool) {
	var b bytes.Buffer
	var s string
	if expr.JSON(&b) != nil || json.Unmarshal(b.Bytes(), &s) != nil {
		return "", false
	}
	return s, true
}
