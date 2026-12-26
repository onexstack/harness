// Package check evaluates the machine-checkable half of a convention card.
//
// The card tells a model what to do; this package is how it finds out whether
// it did. It is deliberately local and deterministic: no model call, no
// network, no token cost. Only rules whose card entry carries a `check` field
// are evaluated; everything else is advice the model follows on its own.
package check

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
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
				// A nested module is a separate project (for example the
				// project templates under internal/harness/tpl). Its files are
				// not part of this module's build and many contain template
				// placeholders that do not parse as Go.
				if path != p {
					if _, statErr := os.Stat(filepath.Join(path, "go.mod")); statErr == nil {
						return filepath.SkipDir
					}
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
	file, err := parser.ParseFile(fset, path, data, parser.ParseComments|parser.SkipObjectResolution)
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
			out = append(out, runASTRule(path, file, fset, line, c.rule)...)
		case "regexp":
			out = append(out, runRegexp(path, data, c.rule)...)
		}
	}
	return filterSuppressed(out, file, fset), nil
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
func runASTRule(path string, file *ast.File, fset *token.FileSet, line func(token.Pos) int, r card.Rule) []Finding {
	switch r.Check.Rule {
	case "ptr-if-deref":
		return runPtrIfDeref(path, file, fset, line, r)
	case "trimspace-empty":
		return runTrimspaceEmpty(path, file, line, r)
	case "error-wrap", "no-panic", "no-log-stdlib", "no-context-todo":
		return runCallRules(path, file, line, r)
	case "store-method-order":
		return runStoreMethodOrder(path, file, line, r)
	case "where-in-store":
		return runWhereInStore(path, file, line, r)
	case "layer-import-boundary":
		return runLayerImportBoundary(path, file, line, r)
	case "no-shouldbind":
		return runNoShouldBind(path, file, line, r)
	case "no-gin-default":
		return runNoGinDefault(path, file, line, r)
	case "no-auto-migrate":
		return runNoAutoMigrate(path, file, line, r)
	default:
		return nil
	}
}

// runCallRules is the original CallExpr-based engine, kept intact for the
// rules that were already shipped.
func runCallRules(path string, file *ast.File, line func(token.Pos) int, r card.Rule) []Finding {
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

// ---- ptr-if-deref ----------------------------------------------------------

// runPtrIfDeref reports the narrow shape that is semantically identical to
// ptr.From / ptr.FromOr:
//
//	if p != nil { v = *p }                 // v declared just above as zero
//	if p != nil { v = *p } else { v = d }  // v defaulted just above
//	if p == nil { v = d } else { v = *p }
//
// Everything else is left alone on purpose. In particular, assigning to a
// struct field or a map index without an else branch is PATCH semantics: a nil
// pointer means "not provided, keep the old value", and ptr.From would write a
// zero value instead.
func runPtrIfDeref(path string, file *ast.File, fset *token.FileSet, line func(token.Pos) int, r card.Rule) []Finding {
	if strings.HasSuffix(path, "_test.go") || ast.IsGenerated(file) {
		return nil
	}
	var out []Finding

	inspectList := func(list []ast.Stmt) {
		for i, stmt := range list {
			ifStmt, ok := stmt.(*ast.IfStmt)
			if !ok {
				continue
			}
			var prev ast.Stmt
			if i > 0 {
				prev = list[i-1]
			}
			message, suggestion, ok := analyzePtrIf(ifStmt, prev, fset)
			if !ok {
				continue
			}
			out = append(out, Finding{
				RuleID: r.ID, Level: r.Level, File: path, Line: line(ifStmt.Pos()),
				Message: message, Suggestion: suggestion,
			})
		}
	}

	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.BlockStmt:
			inspectList(x.List)
		case *ast.CaseClause:
			inspectList(x.Body)
		case *ast.CommClause:
			inspectList(x.Body)
		}
		return true
	})
	return out
}

func analyzePtrIf(ifStmt *ast.IfStmt, prev ast.Stmt, fset *token.FileSet) (string, string, bool) {
	if ifStmt.Init != nil {
		return "", "", false
	}
	guard, nonNil, ok := parseNilCond(ifStmt.Cond)
	if !ok {
		return "", "", false
	}

	if nonNil {
		lhs, ok := singleDerefAssign(ifStmt.Body, guard)
		if !ok {
			return "", "", false
		}
		if ifStmt.Else != nil {
			block, ok := ifStmt.Else.(*ast.BlockStmt)
			if !ok {
				return "", "", false
			}
			def, ok := singleDefaultAssign(block, lhs, guard)
			if !ok {
				return "", "", false
			}
			return "nil guard around a dereference can be replaced by ptr.FromOr",
				assignSuggestion(fset, lhs, "ptr.FromOr", guard, def), true
		}
		ident, ok := lhs.(*ast.Ident)
		if !ok {
			return "", "", false
		}
		if def, ok := previousDefault(prev, ident); ok {
			return "nil guard around a dereference can be replaced by ptr.FromOr",
				assignSuggestion(fset, lhs, "ptr.FromOr", guard, def), true
		}
		if previousZeroDecl(prev, ident) {
			return "nil guard around a dereference can be replaced by ptr.From",
				assignSuggestion(fset, lhs, "ptr.From", guard), true
		}
		return "", "", false
	}

	// p == nil { v = def } else { v = *p }
	block, ok := ifStmt.Else.(*ast.BlockStmt)
	if !ok {
		return "", "", false
	}
	lhs, ok := singleDerefAssign(block, guard)
	if !ok {
		return "", "", false
	}
	def, ok := singleDefaultAssign(ifStmt.Body, lhs, guard)
	if !ok {
		return "", "", false
	}
	return "nil guard around a dereference can be replaced by ptr.FromOr",
		assignSuggestion(fset, lhs, "ptr.FromOr", guard, def), true
}

func assignSuggestion(fset *token.FileSet, lhs ast.Expr, fn string, args ...ast.Expr) string {
	parts := make([]string, 0, len(args))
	for _, arg := range args {
		parts = append(parts, exprText(fset, arg))
	}
	return fmt.Sprintf("%s = %s(%s)", exprText(fset, lhs), fn, strings.Join(parts, ", "))
}

func singleDerefAssign(block *ast.BlockStmt, guard ast.Expr) (ast.Expr, bool) {
	if block == nil || len(block.List) != 1 {
		return nil, false
	}
	assign, ok := block.List[0].(*ast.AssignStmt)
	if !ok || assign.Tok != token.ASSIGN || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
		return nil, false
	}
	star, ok := assign.Rhs[0].(*ast.StarExpr)
	if !ok || !sameExpr(star.X, guard) {
		return nil, false
	}
	return assign.Lhs[0], true
}

func singleDefaultAssign(block *ast.BlockStmt, lhs, guard ast.Expr) (ast.Expr, bool) {
	if block == nil || len(block.List) != 1 {
		return nil, false
	}
	assign, ok := block.List[0].(*ast.AssignStmt)
	if !ok || assign.Tok != token.ASSIGN || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
		return nil, false
	}
	if !sameExpr(assign.Lhs[0], lhs) {
		return nil, false
	}
	if star, ok := assign.Rhs[0].(*ast.StarExpr); ok && sameExpr(star.X, guard) {
		return nil, false
	}
	return assign.Rhs[0], true
}

// previousZeroDecl reports `var v T` immediately before the if.
func previousZeroDecl(prev ast.Stmt, ident *ast.Ident) bool {
	decl, ok := prev.(*ast.DeclStmt)
	if !ok {
		return false
	}
	gen, ok := decl.Decl.(*ast.GenDecl)
	if !ok || gen.Tok != token.VAR {
		return false
	}
	for _, spec := range gen.Specs {
		valueSpec, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		for _, name := range valueSpec.Names {
			if name.Name == ident.Name {
				return len(valueSpec.Values) == 0
			}
		}
	}
	return false
}

// previousDefault reports the value assigned to v immediately before the if,
// for `var v T = def`, `v := def`, and `v = def`.
func previousDefault(prev ast.Stmt, ident *ast.Ident) (ast.Expr, bool) {
	switch stmt := prev.(type) {
	case *ast.DeclStmt:
		gen, ok := stmt.Decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR || len(gen.Specs) != 1 {
			return nil, false
		}
		valueSpec, ok := gen.Specs[0].(*ast.ValueSpec)
		if !ok || len(valueSpec.Names) != 1 || valueSpec.Names[0].Name != ident.Name || len(valueSpec.Values) != 1 {
			return nil, false
		}
		return valueSpec.Values[0], true
	case *ast.AssignStmt:
		if stmt.Tok != token.ASSIGN && stmt.Tok != token.DEFINE {
			return nil, false
		}
		if len(stmt.Lhs) != 1 || len(stmt.Rhs) != 1 {
			return nil, false
		}
		id, ok := stmt.Lhs[0].(*ast.Ident)
		if !ok || id.Name != ident.Name {
			return nil, false
		}
		return stmt.Rhs[0], true
	default:
		return nil, false
	}
}

func parseNilCond(cond ast.Expr) (ast.Expr, bool, bool) {
	for {
		paren, ok := cond.(*ast.ParenExpr)
		if !ok {
			break
		}
		cond = paren.X
	}
	binary, ok := cond.(*ast.BinaryExpr)
	if !ok || (binary.Op != token.EQL && binary.Op != token.NEQ) {
		return nil, false, false
	}
	switch {
	case isNilExpr(binary.Y):
		return binary.X, binary.Op == token.NEQ, true
	case isNilExpr(binary.X):
		return binary.Y, binary.Op == token.NEQ, true
	}
	return nil, false, false
}

func isNilExpr(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "nil"
}

func sameExpr(a, b ast.Expr) bool {
	switch x := a.(type) {
	case *ast.Ident:
		y, ok := b.(*ast.Ident)
		return ok && x.Name == y.Name
	case *ast.SelectorExpr:
		y, ok := b.(*ast.SelectorExpr)
		return ok && x.Sel.Name == y.Sel.Name && sameExpr(x.X, y.X)
	case *ast.IndexExpr:
		y, ok := b.(*ast.IndexExpr)
		return ok && sameExpr(x.X, y.X) && sameExpr(x.Index, y.Index)
	case *ast.StarExpr:
		y, ok := b.(*ast.StarExpr)
		return ok && sameExpr(x.X, y.X)
	case *ast.ParenExpr:
		y, ok := b.(*ast.ParenExpr)
		return ok && sameExpr(x.X, y.X)
	default:
		return false
	}
}

func exprText(fset *token.FileSet, e ast.Expr) string {
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, e); err != nil {
		return "…"
	}
	return buf.String()
}

// ---- trimspace-empty -------------------------------------------------------

func runTrimspaceEmpty(path string, file *ast.File, line func(token.Pos) int, r card.Rule) []Finding {
	if strings.HasSuffix(path, "_test.go") || ast.IsGenerated(file) {
		return nil
	}
	names := stringsImportNames(file)
	if len(names) == 0 {
		return nil
	}
	var out []Finding
	reported := map[int]bool{}

	ast.Inspect(file, func(n ast.Node) bool {
		binary, ok := n.(*ast.BinaryExpr)
		if !ok || (binary.Op != token.EQL && binary.Op != token.NEQ) {
			return true
		}
		var call *ast.CallExpr
		switch {
		case isEmptyLiteral(binary.Y):
			call = trimSpaceCall(binary.X, names)
		case isEmptyLiteral(binary.X):
			call = trimSpaceCall(binary.Y, names)
		}
		if call == nil {
			return true
		}
		findingLine := line(call.Pos())
		if reported[findingLine] {
			return true
		}
		reported[findingLine] = true
		out = append(out, Finding{
			RuleID: r.ID, Level: r.Level, File: path, Line: findingLine,
			Message:    "strings.TrimSpace is used only to test emptiness",
			Suggestion: "normalize free-form input once at the boundary and reuse it; reject whitespace for identifiers instead of trimming",
		})
		return true
	})
	return out
}

func stringsImportNames(file *ast.File) map[string]bool {
	names := map[string]bool{}
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil || path != "strings" {
			continue
		}
		if imp.Name == nil {
			names["strings"] = true
			continue
		}
		switch imp.Name.Name {
		case "_":
		case ".":
			names[""] = true
		default:
			names[imp.Name.Name] = true
		}
	}
	return names
}

func isEmptyLiteral(e ast.Expr) bool {
	lit, ok := e.(*ast.BasicLit)
	if !ok {
		return false
	}
	switch lit.Kind {
	case token.STRING:
		s, err := strconv.Unquote(lit.Value)
		return err == nil && s == ""
	case token.INT:
		return lit.Value == "0"
	default:
		return false
	}
}

func trimSpaceCall(e ast.Expr, names map[string]bool) *ast.CallExpr {
	for {
		paren, ok := e.(*ast.ParenExpr)
		if !ok {
			break
		}
		e = paren.X
	}
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return nil
	}
	if isTrimSpaceCall(call, names) {
		return call
	}
	if len(call.Args) != 1 {
		return nil
	}
	inner, ok := call.Args[0].(*ast.CallExpr)
	if !ok || !isTrimSpaceCall(inner, names) {
		return nil
	}
	// len(strings.TrimSpace(x)) == 0
	if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "len" {
		return inner
	}
	// utf8.RuneCountInString(strings.TrimSpace(x)) == 0
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "RuneCountInString" {
		return inner
	}
	return nil
}

func isTrimSpaceCall(call *ast.CallExpr, names map[string]bool) bool {
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		if fn.Sel.Name != "TrimSpace" {
			return false
		}
		id, ok := fn.X.(*ast.Ident)
		return ok && names[id.Name]
	case *ast.Ident:
		return names[""] && fn.Name == "TrimSpace"
	default:
		return false
	}
}

// ---- webserver-specific rules ----------------------------------------------

// runStoreMethodOrder enforces the webserver Store contract: the five CRUD
// methods appear in a fixed order with fixed signatures, followed by the
// embedded <Resource>Expansion interface.
func runStoreMethodOrder(path string, file *ast.File, line func(token.Pos) int, r card.Rule) []Finding {
	if strings.HasSuffix(path, "_test.go") || ast.IsGenerated(file) || !pathHasSegment(path, "store") {
		return nil
	}
	var out []Finding
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.TypeSpec)
		if !ok || spec.Name.Name == "IStore" || !strings.HasSuffix(spec.Name.Name, "Store") {
			return true
		}
		iface, ok := spec.Type.(*ast.InterfaceType)
		if !ok || iface.Methods == nil || !interfaceHasMethod(iface, "Create") {
			return true
		}
		if problem := storeInterfaceProblem(iface); problem != "" {
			out = append(out, Finding{
				RuleID: r.ID, Level: r.Level, File: path, Line: line(spec.Pos()),
				Message:    fmt.Sprintf("interface %s violates the Store contract: %s", spec.Name.Name, problem),
				Suggestion: "declare Create, Update, Delete, Get, List in this order with the documented signatures, then embed <Resource>Expansion last",
			})
		}
		return true
	})
	return out
}

func interfaceHasMethod(iface *ast.InterfaceType, name string) bool {
	for _, field := range iface.Methods.List {
		for _, n := range field.Names {
			if n.Name == name {
				return true
			}
		}
	}
	return false
}

var storeMethodOrder = []string{"Create", "Update", "Delete", "Get", "List"}

// storeInterfaceProblem returns a human-readable violation, or "" when the
// interface matches the contract. The check is structural rather than
// type-checked so it works on partially generated projects.
func storeInterfaceProblem(iface *ast.InterfaceType) string {
	var named []string
	methods := map[string]*ast.FuncType{}
	var embedded []ast.Expr
	for _, field := range iface.Methods.List {
		if len(field.Names) == 0 {
			embedded = append(embedded, field.Type)
			continue
		}
		for _, name := range field.Names {
			named = append(named, name.Name)
			if ft, ok := field.Type.(*ast.FuncType); ok {
				methods[name.Name] = ft
			}
		}
	}

	if len(named) != len(storeMethodOrder) {
		return fmt.Sprintf("expected %d CRUD methods, found %d (%s)", len(storeMethodOrder), len(named), strings.Join(named, ", "))
	}
	for i, want := range storeMethodOrder {
		if named[i] != want {
			return fmt.Sprintf("method %d is %s, want %s (order %s)", i+1, named[i], want, strings.Join(storeMethodOrder, " -> "))
		}
	}
	if len(embedded) != 1 {
		return fmt.Sprintf("expected exactly one embedded Expansion interface, found %d", len(embedded))
	}
	if !strings.HasSuffix(exprText(token.NewFileSet(), embedded[0]), "Expansion") {
		return fmt.Sprintf("embedded interface %q must be <Resource>Expansion and stay last", exprText(token.NewFileSet(), embedded[0]))
	}

	for _, name := range storeMethodOrder {
		if problem := storeSignatureProblem(name, methods[name]); problem != "" {
			return name + " signature: " + problem
		}
	}
	return ""
}

func storeSignatureProblem(name string, ft *ast.FuncType) string {
	if ft == nil {
		return "missing method"
	}
	params := flatFieldTypes(ft.Params)
	results := flatFieldTypes(ft.Results)
	if len(params) != 2 || !isContextType(params[0]) {
		return "first parameter must be context.Context"
	}
	switch name {
	case "Create", "Update":
		if !isModelPointer(params[1]) {
			return "second parameter must be *model.<Resource>M"
		}
		if len(results) != 1 || exprText(token.NewFileSet(), results[0]) != "error" {
			return "must return error"
		}
	case "Delete":
		if !isWhereOptions(params[1]) {
			return "second parameter must be *where.Options"
		}
		if len(results) != 1 || exprText(token.NewFileSet(), results[0]) != "error" {
			return "must return error"
		}
	case "Get":
		if !isWhereOptions(params[1]) {
			return "second parameter must be *where.Options"
		}
		if len(results) != 2 || !isModelPointer(results[0]) || exprText(token.NewFileSet(), results[1]) != "error" {
			return "must return (*model.<Resource>M, error)"
		}
	case "List":
		if !isWhereOptions(params[1]) {
			return "second parameter must be *where.Options"
		}
		if len(results) != 3 || exprText(token.NewFileSet(), results[0]) != "int64" || !isModelSlice(results[1]) || exprText(token.NewFileSet(), results[2]) != "error" {
			return "must return (int64, []*model.<Resource>M, error)"
		}
	}
	return ""
}

func flatFieldTypes(list *ast.FieldList) []ast.Expr {
	if list == nil {
		return nil
	}
	var out []ast.Expr
	for _, field := range list.List {
		n := len(field.Names)
		if n == 0 {
			n = 1
		}
		for range n {
			out = append(out, field.Type)
		}
	}
	return out
}

func isContextType(e ast.Expr) bool {
	t := exprText(token.NewFileSet(), e)
	return t == "context.Context" || strings.HasSuffix(t, ".Context")
}

func isWhereOptions(e ast.Expr) bool {
	return strings.HasSuffix(exprText(token.NewFileSet(), e), ".Options")
}

func isModelPointer(e ast.Expr) bool {
	t := exprText(token.NewFileSet(), e)
	return strings.HasPrefix(t, "*") && strings.HasSuffix(t, "M")
}

func isModelSlice(e ast.Expr) bool {
	t := exprText(token.NewFileSet(), e)
	return strings.HasPrefix(t, "[]*") && strings.HasSuffix(t, "M")
}

// runWhereInStore reports where.F/where.P/where.NewWhere inside the store
// layer: query conditions belong to biz, and store only receives prepared
// *where.Options.
func runWhereInStore(path string, file *ast.File, line func(token.Pos) int, r card.Rule) []Finding {
	if strings.HasSuffix(path, "_test.go") || ast.IsGenerated(file) || !pathHasSegment(path, "store") {
		return nil
	}
	var out []Finding
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if isPkgCall(call, "where", "F") || isPkgCall(call, "where", "P") || isPkgCall(call, "where", "NewWhere") {
			out = append(out, Finding{
				RuleID: r.ID, Level: r.Level, File: path, Line: line(call.Pos()),
				Message:    "where conditions are built in the store layer",
				Suggestion: "build where.F/where.P in biz and pass *where.Options into the store; document any Expansion exception",
			})
		}
		return true
	})
	return out
}

// runLayerImportBoundary enforces the one-way dependency matrix on import
// declarations. It keys off directory names, so it applies to any project that
// follows the handler/biz/store/model layout.
func runLayerImportBoundary(path string, file *ast.File, line func(token.Pos) int, r card.Rule) []Finding {
	if strings.HasSuffix(path, "_test.go") || ast.IsGenerated(file) {
		return nil
	}
	var layer string
	for _, candidate := range []string{"handler", "biz", "store", "model"} {
		if pathHasSegment(path, candidate) {
			layer = candidate
			break
		}
	}
	if layer == "" {
		return nil
	}
	var out []Finding
	for _, imp := range file.Imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		if reason := forbiddenLayerImport(layer, importPath); reason != "" {
			out = append(out, Finding{
				RuleID: r.ID, Level: r.Level, File: path, Line: line(imp.Pos()),
				Message:    fmt.Sprintf("%s layer imports %q: %s", layer, importPath, reason),
				Suggestion: "depend downward only: handler -> biz -> store -> model; move the code to the layer that owns the capability",
			})
		}
	}
	return out
}

func forbiddenLayerImport(layer, importPath string) string {
	switch layer {
	case "handler":
		switch {
		case strings.Contains(importPath, "gorm.io/gorm"):
			return "handler must not use GORM; go through biz"
		case strings.Contains(importPath, "/store"):
			return "handler must not access the store layer; go through biz"
		case strings.Contains(importPath, "/pkg/clientset"):
			return "handler must not construct clientsets; inject them into biz"
		}
	case "biz":
		if strings.Contains(importPath, "gin-gonic/gin") {
			return "biz must stay framework-independent"
		}
	case "store":
		switch {
		case strings.HasSuffix(importPath, "/errno") || strings.Contains(importPath, "/internal/pkg/errno"):
			return "store returns raw errors; biz maps errors to errno"
		case strings.Contains(importPath, "/biz"):
			return "store must not depend on biz"
		case strings.Contains(importPath, "/handler"):
			return "store must not depend on handler"
		}
	case "model":
		// onexstack/pkg/store/registry is the GORM migration registry and is
		// explicitly allowed; every other /store path is not.
		if importPath == "github.com/onexstack/onexstack/pkg/store/registry" {
			return ""
		}
		switch {
		case strings.Contains(importPath, "/biz"):
			return "model must not depend on biz"
		case strings.Contains(importPath, "/store"):
			return "model must not depend on store"
		case strings.Contains(importPath, "/handler"):
			return "model must not depend on handler"
		case strings.Contains(importPath, "/validation"):
			return "model must not depend on validation"
		case strings.Contains(importPath, "internal/registry"):
			return "model must not depend on the apiserver REST registry"
		case strings.Contains(importPath, "internal/apiserver"):
			return "model must not depend on apiserver"
		}
	}
	return ""
}

func pathHasSegment(path, segment string) bool {
	p := "/" + strings.TrimPrefix(filepath.ToSlash(path), "/")
	return strings.Contains(p, "/"+segment+"/")
}

// runNoShouldBind reports manual Gin binding: core.Handle*Request centralizes
// binding, defaults, and validation.
func runNoShouldBind(path string, file *ast.File, line func(token.Pos) int, r card.Rule) []Finding {
	if strings.HasSuffix(path, "_test.go") || ast.IsGenerated(file) {
		return nil
	}
	var out []Finding
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || !strings.HasPrefix(sel.Sel.Name, "ShouldBind") {
			return true
		}
		out = append(out, Finding{
			RuleID: r.ID, Level: r.Level, File: path, Line: line(call.Pos()),
			Message:    "manual binding bypasses core.Handle*Request",
			Suggestion: "use core.HandleJSON/Query/Uri/AllRequest and pass the matching Validate method",
		})
		return true
	})
	return out
}

func runNoGinDefault(path string, file *ast.File, line func(token.Pos) int, r card.Rule) []Finding {
	if strings.HasSuffix(path, "_test.go") || ast.IsGenerated(file) {
		return nil
	}
	var out []Finding
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if ok && isPkgCall(call, "gin", "Default") {
			out = append(out, Finding{
				RuleID: r.ID, Level: r.Level, File: path, Line: line(call.Pos()),
				Message:    "gin.Default() installs an implicit middleware stack",
				Suggestion: "use gin.New() and install Recovery/NoCache/Cors/Secure/otelgin/Observability/Context explicitly",
			})
		}
		return true
	})
	return out
}

func runNoAutoMigrate(path string, file *ast.File, line func(token.Pos) int, r card.Rule) []Finding {
	if strings.HasSuffix(path, "_test.go") || ast.IsGenerated(file) {
		return nil
	}
	var out []Finding
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "AutoMigrate" {
			out = append(out, Finding{
				RuleID: r.ID, Level: r.Level, File: path, Line: line(call.Pos()),
				Message:    "AutoMigrate is called outside the single migration entry",
				Suggestion: "register the model with registry.Register and let Config.NewDB call registry.Migrate",
			})
		}
		return true
	})
	return out
}

// ---- suppression -----------------------------------------------------------

var ignoreDirective = regexp.MustCompile(`harness:ignore\s+([A-Za-z0-9_,-]+)`)

// filterSuppressed drops findings covered by a `harness:ignore <rule-ids>`
// comment on the same line or the line above. The directive is the documented
// escape hatch for rules whose context the AST cannot see.
func filterSuppressed(findings []Finding, file *ast.File, fset *token.FileSet) []Finding {
	if len(findings) == 0 {
		return findings
	}
	suppressed := map[int]map[string]bool{}
	for _, group := range file.Comments {
		for _, comment := range group.List {
			match := ignoreDirective.FindStringSubmatch(comment.Text)
			if match == nil {
				continue
			}
			commentLine := fset.Position(comment.Pos()).Line
			for id := range strings.SplitSeq(match[1], ",") {
				id = strings.TrimSpace(id)
				if id == "" {
					continue
				}
				for _, line := range []int{commentLine, commentLine + 1} {
					if suppressed[line] == nil {
						suppressed[line] = map[string]bool{}
					}
					suppressed[line][id] = true
				}
			}
		}
	}
	if len(suppressed) == 0 {
		return findings
	}
	out := findings[:0]
	for _, finding := range findings {
		if suppressed[finding.Line][finding.RuleID] {
			continue
		}
		out = append(out, finding)
	}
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
