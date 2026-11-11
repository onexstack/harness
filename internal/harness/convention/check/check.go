// Package check evaluates the machine-checkable half of a convention card.
//
// The card tells a model what to do; this package is how it finds out whether
// it did. It is deliberately local and deterministic: no model call, no
// network, no token cost. Only rules whose card entry carries a `check` field
// are evaluated; everything else is advice the model follows on its own.
package check

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"code.feizaonet.com/ai/harness/internal/harness/convention/card"
)

// Finding is one violation.
type Finding struct {
	RuleID     string `json:"rule_id"`
	Level      string `json:"level"`
	File       string `json:"file"`
	Line       int    `json:"line"`
	Message    string `json:"message"`
	Suggestion string `json:"suggestion,omitempty"`
}

// Options narrows a run.
type Options struct {
	// MinLevel is the weakest level to evaluate: mandatory, recommended, or
	// reference. The zero value means mandatory.
	MinLevel string
	// Rules, when non-empty, restricts the run to these rule IDs.
	Rules []string
}

var levelRank = map[string]int{
	card.LevelMandatory:   0,
	card.LevelRecommended: 1,
	card.LevelReference:   2,
}

// Run walks paths (files or directories) and returns findings sorted by file
// and line. Directories are walked for *.go only.
func Run(paths []string, opts Options) ([]Finding, error) {
	minLevel := opts.MinLevel
	if minLevel == "" {
		minLevel = card.LevelMandatory
	}
	minRank, ok := levelRank[minLevel]
	if !ok {
		return nil, fmt.Errorf("unknown level %q (want mandatory, recommended, or reference)", minLevel)
	}

	want := map[string]bool{}
	for _, id := range opts.Rules {
		if id = strings.TrimSpace(id); id != "" {
			want[id] = true
		}
	}

	cards, err := card.LoadAll()
	if err != nil {
		return nil, err
	}
	var checks []bound
	for _, c := range cards {
		for _, r := range c.Rules {
			if r.Check == nil {
				continue
			}
			if levelRank[r.Level] < minRank {
				continue
			}
			if len(want) > 0 && !want[r.ID] {
				continue
			}
			checks = append(checks, bound{rule: r})
		}
	}
	if len(checks) == 0 {
		return nil, nil
	}

	var files []string
	for _, p := range paths {
		if p == "" {
			p = "."
		}
		info, statErr := os.Stat(p)
		if statErr != nil {
			return nil, statErr
		}
		if !info.IsDir() {
			files = append(files, p)
			continue
		}
		walkErr := filepath.WalkDir(p, func(path string, d fs.DirEntry, werr error) error {
			if werr != nil {
				return werr
			}
			if d.IsDir() {
				switch d.Name() {
				case "vendor", "node_modules", ".git":
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(path, ".go") {
				files = append(files, path)
			}
			return nil
		})
		if walkErr != nil {
			return nil, walkErr
		}
	}
	sort.Strings(files)

	var out []Finding
	for _, path := range files {
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil, rerr
		}
		if strings.HasSuffix(path, ".go") {
			found, aerr := runGo(path, data, checks)
			if aerr != nil {
				return nil, aerr
			}
			out = append(out, found...)
			continue
		}
		out = append(out, runText(path, data, checks)...)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		return out[i].Line < out[j].Line
	})
	return out, nil
}

type bound struct {
	rule card.Rule
}

func runGo(path string, data []byte, checks []bound) ([]Finding, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, data, parser.SkipObjectResolution)
	if err != nil {
		// A file that does not parse is not a finding: the compiler will say
		// so, and repeating it here would drown the rules that did run.
		return nil, nil
	}
	var out []Finding
	line := func(pos token.Pos) int { return fset.Position(pos).Line }

	for _, c := range checks {
		switch c.rule.Check.Kind {
		case "go_ast":
			out = append(out, runASTRule(path, file, line, c.rule)...)
		case "regexp":
			out = append(out, runRegexp(path, data, c.rule)...)
		}
	}
	return out, nil
}

func runText(path string, data []byte, checks []bound) []Finding {
	var out []Finding
	for _, c := range checks {
		if c.rule.Check.Kind == "regexp" {
			out = append(out, runRegexp(path, data, c.rule)...)
		}
	}
	return out
}

// runASTRule implements the built-in Go checks. A rule named in a card that
// this engine does not know is skipped, not silently reported: the card is
// data, and an older card naming a removed check must not fail every run.
func runASTRule(path string, file *ast.File, line func(token.Pos) int, r card.Rule) []Finding {
	var out []Finding
	report := func(pos token.Pos, message, suggestion string) {
		out = append(out, Finding{
			RuleID: r.ID, Level: r.Level, File: path, Line: line(pos),
			Message: message, Suggestion: suggestion,
		})
	}

	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch r.Check.Rule {
		case "error-wrap":
			if !isPkgCall(call, "fmt", "Errorf") {
				return true
			}
			lit, ok := stringLit(call.Args)
			if !ok {
				return true
			}
			if !strings.Contains(lit, "%v") && !strings.Contains(lit, "%s") {
				return true
			}
			if !hasErrorArg(call.Args[1:]) {
				return true
			}
			report(call.Pos(), "error is formatted with %v/%s, losing the chain", `wrap the cause with %w ("...: %w", err)`)
		case "no-panic":
			if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "panic" {
				report(call.Pos(), "panic in library/service code", "return an error instead")
			}
		case "no-log-stdlib":
			if !isPkgCallPrefix(call, "log", "Print", "Fatal", "Panic") {
				return true
			}
			report(call.Pos(), "stdlib log is used", "use the project logger (slog/klog)")
		case "no-context-todo":
			if isPkgCall(call, "context", "TODO") {
				report(call.Pos(), "context.TODO() leaves no cancellation path", "thread the caller's context or use context.Background() with a deadline")
			}
		}
		return true
	})
	return out
}

func runRegexp(path string, data []byte, r card.Rule) []Finding {
	re, err := regexp.Compile(r.Check.Pattern)
	if err != nil {
		return nil
	}
	var out []Finding
	for i, lineText := range strings.Split(string(data), "\n") {
		if re.MatchString(lineText) {
			message := r.Check.Message
			if message == "" {
				message = r.Statement
			}
			out = append(out, Finding{
				RuleID: r.ID, Level: r.Level, File: path, Line: i + 1, Message: message,
			})
		}
	}
	return out
}

func isPkgCall(call *ast.CallExpr, pkg, name string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != name {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == pkg
}

func isPkgCallPrefix(call *ast.CallExpr, pkg string, prefixes ...string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || id.Name != pkg {
		return false
	}
	for _, p := range prefixes {
		if strings.HasPrefix(sel.Sel.Name, p) {
			return true
		}
	}
	return false
}

func stringLit(args []ast.Expr) (string, bool) {
	if len(args) == 0 {
		return "", false
	}
	lit, ok := args[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}

// hasErrorArg reports whether any argument looks like an error value. The
// heuristic is names, because the type is not available without a full type
// check; `err`, `...Err`, and `...Error` cover the overwhelming majority and a
// false negative only means the rule stays quiet.
func hasErrorArg(args []ast.Expr) bool {
	for _, a := range args {
		id, ok := a.(*ast.Ident)
		if !ok {
			continue
		}
		n := id.Name
		if n == "err" || strings.HasSuffix(n, "Err") || strings.HasSuffix(n, "Error") || strings.HasSuffix(n, "err") {
			return true
		}
	}
	return false
}
