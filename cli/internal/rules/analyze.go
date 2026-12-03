// Package rules runs Assayer's deterministic static checks over .gno files.
//
// Gno is syntactically Go, so files are parsed with go/parser and the checks
// walk the AST. Every check is deterministic: the same source always yields
// the same findings, in the same order.
package rules

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"sort"
	"strings"

	"assayer/internal/source"
)

// Finding is one rule hit at one source line.
type Finding struct {
	Rule     string   `json:"rule"`
	Severity string   `json:"severity"`
	Category string   `json:"category"`
	File     string   `json:"file"`
	Line     int      `json:"line"`
	Code     string   `json:"code,omitempty"`
	Func     string   `json:"func,omitempty"`
	Message  string   `json:"message"`
	Note     string   `json:"note,omitempty"`
	Related  []string `json:"related,omitempty"` // functions whose measured cost confirms or refutes this finding
	Verdict  string   `json:"verdict,omitempty"` // "confirmed" or "possible false positive", from gas measurement
}

// Loc is "file:line".
func (f Finding) Loc() string { return fmt.Sprintf("%s:%d", f.File, f.Line) }

type kind int

const (
	kValue kind = iota
	kSlice
	kMap
	kTree
	kOwnable
)

type stateVar struct {
	name   string
	kind   kind
	file   *fileInfo
	line   int
	init   ast.Expr
	fixed  bool // a fixed-size array: [8]Run
	capped bool // trimmed to a constant length after each append, or refused past one
	// trusted: every write happens in init or in a function only a trusted
	// caller (admin, role, allowlist) can reach (engine 0.5).
	trusted bool
}

type fileInfo struct {
	name    string
	ast     *ast.File
	body    string
	imports map[string]string // local name -> import path
}

type funcInfo struct {
	name     string
	decl     *ast.FuncDecl
	file     *fileInfo
	crossing bool
	exported bool
	method   bool
	locals   map[string]bool // names declared inside the function (shadow state)
	checks   bool            // direct or transitive caller check
	direct   bool            // direct caller check
	calls    map[string]bool // local functions it calls
}

type analyzer struct {
	fset            *token.FileSet
	files           []*fileInfo
	state           map[string]*stateVar
	funcs           []*funcInfo
	byName          map[string]*funcInfo
	consts          map[string]bool
	restrictedCache map[*funcInfo]bool
	adminCache      map[*funcInfo]bool
	writersOf       map[*stateVar][]*funcInfo
	findings        []Finding
	errors          []string
}

// Analyze runs every static rule except AS-Q04 (see Lint) over pkg.
func Analyze(pkg *source.Package) ([]Finding, error) {
	a := &analyzer{fset: token.NewFileSet(), state: map[string]*stateVar{}, byName: map[string]*funcInfo{}, consts: map[string]bool{}}
	for _, f := range pkg.Sources() {
		af, err := parser.ParseFile(a.fset, f.Name, f.Body, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Name, err)
		}
		fi := &fileInfo{name: f.Name, ast: af, body: f.Body, imports: map[string]string{}}
		for _, imp := range af.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			name := importName(path)
			if imp.Name != nil {
				name = imp.Name.Name
			}
			fi.imports[name] = path
		}
		a.files = append(a.files, fi)
	}
	a.collect()
	a.findCaps()
	a.securityRules()
	a.stateRules()
	a.costRules()
	a.qualityRules(pkg)
	Sort(a.findings)
	return a.findings, nil
}

var versionRe = regexp.MustCompile(`^v[0-9]+$`)

// importName is the default local name of an import path: the last element,
// skipping a trailing version element ("gno.land/p/nt/avl/v0" -> "avl").
func importName(path string) string {
	parts := strings.Split(path, "/")
	n := parts[len(parts)-1]
	if versionRe.MatchString(n) && len(parts) > 1 {
		n = parts[len(parts)-2]
	}
	return n
}

// Sort orders findings: category, severity (worst first), file, line, rule.
func Sort(fs []Finding) {
	order := map[string]int{Security: 0, State: 1, Cost: 2, Quality: 3}
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := fs[i], fs[j]
		if order[a.Category] != order[b.Category] {
			return order[a.Category] < order[b.Category]
		}
		if Rank(a.Severity) != Rank(b.Severity) {
			return Rank(a.Severity) > Rank(b.Severity)
		}
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Rule < b.Rule
	})
}

// ---------------------------------------------------------------- collect

func (a *analyzer) collect() {
	for _, fi := range a.files {
		for _, d := range fi.ast.Decls {
			switch d := d.(type) {
			case *ast.GenDecl:
				if d.Tok == token.CONST {
					for _, spec := range d.Specs {
						for _, n := range spec.(*ast.ValueSpec).Names {
							a.consts[n.Name] = true
						}
					}
					continue
				}
				if d.Tok != token.VAR {
					continue
				}
				for _, spec := range d.Specs {
					vs := spec.(*ast.ValueSpec)
					for i, n := range vs.Names {
						if n.Name == "_" {
							continue
						}
						var init ast.Expr
						if i < len(vs.Values) {
							init = vs.Values[i]
						}
						a.state[n.Name] = &stateVar{
							name: n.Name, file: fi, line: a.line(n.Pos()), init: init,
							kind: a.classify(fi, vs.Type, init),
						}
						if at, ok := vs.Type.(*ast.ArrayType); ok && at.Len != nil {
							a.state[n.Name].fixed = true
						}
						if cl, ok := init.(*ast.CompositeLit); ok { // var ids = [8]string{…}
							if at, ok := cl.Type.(*ast.ArrayType); ok && at.Len != nil {
								a.state[n.Name].fixed = true
							}
						}
					}
				}
			case *ast.FuncDecl:
				if d.Body == nil {
					continue
				}
				f := &funcInfo{
					name: d.Name.Name, decl: d, file: fi,
					exported: ast.IsExported(d.Name.Name),
					method:   d.Recv != nil,
					locals:   map[string]bool{},
					calls:    map[string]bool{},
				}
				if ps := d.Type.Params.List; len(ps) > 0 {
					if id, ok := ps[0].Type.(*ast.Ident); ok && id.Name == "realm" {
						f.crossing = true
					}
				}
				a.funcs = append(a.funcs, f)
				if !f.method {
					a.byName[f.name] = f
				}
			}
		}
	}
	for _, f := range a.funcs {
		a.collectLocals(f)
	}
	for _, f := range a.funcs {
		f.direct = a.hasDirectCallerCheck(f)
		f.checks = f.direct
		ast.Inspect(f.decl.Body, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				if id, ok := c.Fun.(*ast.Ident); ok && a.byName[id.Name] != nil {
					f.calls[id.Name] = true
				}
			}
			return true
		})
	}
	// Propagate caller checks through local helpers until nothing changes.
	for changed := true; changed; {
		changed = false
		for _, f := range a.funcs {
			if f.checks {
				continue
			}
			for c := range f.calls {
				if g := a.byName[c]; g != nil && g.checks {
					f.checks, changed = true, true
					break
				}
			}
		}
	}
}

func (a *analyzer) classify(fi *fileInfo, typ, init ast.Expr) kind {
	if typ != nil {
		switch t := typ.(type) {
		case *ast.ArrayType:
			if t.Len == nil {
				return kSlice
			}
		case *ast.MapType:
			return kMap
		case *ast.StarExpr:
			if sel, ok := t.X.(*ast.SelectorExpr); ok {
				if pkg, ok := sel.X.(*ast.Ident); ok {
					if isAvl(fi.imports[pkg.Name]) && sel.Sel.Name == "Tree" {
						return kTree
					}
					if isOwnable(fi.imports[pkg.Name]) {
						return kOwnable
					}
				}
			}
		}
	}
	switch v := init.(type) {
	case *ast.CompositeLit:
		return a.classify(fi, v.Type, nil)
	case *ast.CallExpr:
		if id, ok := v.Fun.(*ast.Ident); ok && id.Name == "make" && len(v.Args) > 0 {
			return a.classify(fi, v.Args[0], nil)
		}
		if sel, ok := v.Fun.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok {
				path := fi.imports[pkg.Name]
				if isAvl(path) && sel.Sel.Name == "NewTree" {
					return kTree
				}
				if isOwnable(path) {
					return kOwnable
				}
			}
		}
	}
	return kValue
}

func isAvl(path string) bool {
	return path != "" && (strings.HasSuffix(path, "/avl") || strings.Contains(path, "/avl/"))
}

func isOwnable(path string) bool { return strings.Contains(path, "/ownable") }

func (a *analyzer) collectLocals(f *funcInfo) {
	addFields := func(fl *ast.FieldList) {
		if fl == nil {
			return
		}
		for _, fld := range fl.List {
			for _, n := range fld.Names {
				f.locals[n.Name] = true
			}
		}
	}
	addFields(f.decl.Recv)
	addFields(f.decl.Type.Params)
	addFields(f.decl.Type.Results)
	ast.Inspect(f.decl.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			if n.Tok == token.DEFINE {
				for _, l := range n.Lhs {
					if id, ok := l.(*ast.Ident); ok {
						f.locals[id.Name] = true
					}
				}
			}
		case *ast.ValueSpec:
			for _, id := range n.Names {
				f.locals[id.Name] = true
			}
		case *ast.RangeStmt:
			if n.Tok == token.DEFINE {
				for _, e := range []ast.Expr{n.Key, n.Value} {
					if id, ok := e.(*ast.Ident); ok {
						f.locals[id.Name] = true
					}
				}
			}
		case *ast.FuncLit:
			addFields(n.Type.Params)
		}
		return true
	})
}

// ---------------------------------------------------------------- helpers

func (a *analyzer) line(p token.Pos) int { return a.fset.Position(p).Line }

func (a *analyzer) add(f *funcInfo, fi *fileInfo, rule string, pos token.Pos, sev, msg string) *Finding {
	r := Catalog[rule]
	if sev == "" {
		sev = r.Severity
	}
	ln := a.line(pos)
	fd := Finding{
		Rule: rule, Severity: sev, Category: r.Category,
		File: fi.name, Line: ln, Code: source.Line(fi.body, ln), Message: msg,
	}
	if f != nil {
		fd.Func = f.name
	}
	a.findings = append(a.findings, fd)
	return &a.findings[len(a.findings)-1]
}

// stateOf returns the state variable at the root of e, unless shadowed.
func (a *analyzer) stateOf(f *funcInfo, e ast.Expr) *stateVar {
	id := rootIdent(e)
	if id == nil {
		return nil
	}
	if f != nil && f.locals[id.Name] {
		return nil
	}
	return a.state[id.Name]
}

func rootIdent(e ast.Expr) *ast.Ident {
	for {
		switch v := e.(type) {
		case *ast.Ident:
			return v
		case *ast.SelectorExpr:
			e = v.X
		case *ast.IndexExpr:
			e = v.X
		case *ast.SliceExpr:
			e = v.X
		case *ast.StarExpr:
			e = v.X
		case *ast.ParenExpr:
			e = v.X
		default:
			return nil
		}
	}
}

// callName is the terminal name of a call: F for F(), x.y.F for x.y.F().
func callName(c *ast.CallExpr) string {
	switch fn := c.Fun.(type) {
	case *ast.Ident:
		return fn.Name
	case *ast.SelectorExpr:
		return fn.Sel.Name
	}
	return ""
}

// mentions reports whether ident name appears anywhere in n.
func mentions(n ast.Node, name string) bool {
	found := false
	ast.Inspect(n, func(x ast.Node) bool {
		if found {
			return false
		}
		if id, ok := x.(*ast.Ident); ok && id.Name == name {
			found = true
		}
		return true
	})
	return found
}

func identNames(n ast.Node) []string {
	var out []string
	ast.Inspect(n, func(x ast.Node) bool {
		if id, ok := x.(*ast.Ident); ok {
			out = append(out, id.Name)
		}
		return true
	})
	return out
}

func containsCall(n ast.Node, pred func(*ast.CallExpr) bool) *ast.CallExpr {
	var hit *ast.CallExpr
	ast.Inspect(n, func(x ast.Node) bool {
		if hit != nil {
			return false
		}
		if c, ok := x.(*ast.CallExpr); ok && pred(c) {
			hit = c
		}
		return true
	})
	return hit
}

var callerCheckNames = map[string]bool{
	"Previous": true, "PreviousRealm": true, "OriginCaller": true, "AssertOriginCall": true,
	"AssertOwnedBy": true, "OwnedBy": true, "IsUserCall": true,
}

func isCallerCheckName(name string) bool {
	if callerCheckNames[name] {
		return true
	}
	l := strings.ToLower(name)
	if strings.Contains(l, "ownable") || strings.HasPrefix(l, "only") {
		return true
	}
	if strings.Contains(l, "assert") || strings.Contains(l, "require") || strings.Contains(l, "only") {
		for _, w := range []string{"admin", "owner", "auth", "caller", "minter", "role"} {
			if strings.Contains(l, w) {
				return true
			}
		}
	}
	return false
}

func (a *analyzer) hasDirectCallerCheck(f *funcInfo) bool {
	return containsCall(f.decl.Body, func(c *ast.CallExpr) bool {
		if isCallerCheckName(callName(c)) {
			return true
		}
		if sel, ok := c.Fun.(*ast.SelectorExpr); ok {
			if id := rootIdent(sel.X); id != nil && strings.Contains(strings.ToLower(id.Name), "ownable") {
				return true
			}
		}
		return false
	}) != nil
}

var stateWriteMethods = map[string]bool{
	"Set": true, "Remove": true, "Delete": true, "Insert": true, "Append": true,
	"Push": true, "Put": true, "Add": true, "Update": true,
}

type write struct {
	v    *stateVar
	node ast.Node // the statement or call that writes
	rhs  []ast.Expr
}

// writes lists the state writes inside n (not inside nested func literals'
// own params, but including their bodies, e.g. Iterate callbacks).
func (a *analyzer) writes(f *funcInfo, n ast.Node) []write {
	var out []write
	ast.Inspect(n, func(x ast.Node) bool {
		switch s := x.(type) {
		case *ast.AssignStmt:
			if s.Tok == token.DEFINE {
				return true
			}
			for _, l := range s.Lhs {
				if v := a.stateOf(f, l); v != nil {
					out = append(out, write{v: v, node: s, rhs: s.Rhs})
				}
			}
		case *ast.IncDecStmt:
			if v := a.stateOf(f, s.X); v != nil {
				out = append(out, write{v: v, node: s})
			}
		case *ast.CallExpr:
			if sel, ok := s.Fun.(*ast.SelectorExpr); ok && stateWriteMethods[sel.Sel.Name] {
				if v := a.stateOf(f, sel.X); v != nil {
					out = append(out, write{v: v, node: s, rhs: s.Args})
				}
			}
			if id, ok := s.Fun.(*ast.Ident); ok && id.Name == "delete" && len(s.Args) > 0 {
				if v := a.stateOf(f, s.Args[0]); v != nil {
					out = append(out, write{v: v, node: s, rhs: s.Args[1:]})
				}
			}
		}
		return true
	})
	return out
}

// taint maps local variables to the parameters their values derive from.
func taint(f *funcInfo, params map[string]bool) map[string]map[string]bool {
	t := map[string]map[string]bool{}
	for p := range params {
		t[p] = map[string]bool{p: true}
	}
	for changed := true; changed; {
		changed = false
		ast.Inspect(f.decl.Body, func(x ast.Node) bool {
			as, ok := x.(*ast.AssignStmt)
			if !ok || len(as.Lhs) != len(as.Rhs) {
				return true
			}
			for i, l := range as.Lhs {
				id, ok := l.(*ast.Ident)
				if !ok {
					continue
				}
				for _, n := range identNames(as.Rhs[i]) {
					for p := range t[n] {
						if t[id.Name] == nil {
							t[id.Name] = map[string]bool{}
						}
						if !t[id.Name][p] {
							t[id.Name][p] = true
							changed = true
						}
					}
				}
			}
			return true
		})
	}
	return t
}

// sources returns the parameters that flow into expression e.
func sources(e ast.Node, t map[string]map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, n := range identNames(e) {
		for p := range t[n] {
			out[p] = true
		}
	}
	return out
}

func paramsOfType(f *funcInfo, match func(ast.Expr) bool) []string {
	var out []string
	for _, fld := range f.decl.Type.Params.List {
		if match(fld.Type) {
			for _, n := range fld.Names {
				out = append(out, n.Name)
			}
		}
	}
	return out
}

func isIdentType(names ...string) func(ast.Expr) bool {
	return func(e ast.Expr) bool {
		id, ok := e.(*ast.Ident)
		if !ok {
			return false
		}
		for _, n := range names {
			if id.Name == n {
				return true
			}
		}
		return false
	}
}

func isByteSlice(e ast.Expr) bool {
	at, ok := e.(*ast.ArrayType)
	if !ok || at.Len != nil {
		return false
	}
	id, ok := at.Elt.(*ast.Ident)
	return ok && (id.Name == "byte" || id.Name == "uint8")
}

func isSliceParam(e ast.Expr) bool {
	at, ok := e.(*ast.ArrayType)
	return ok && at.Len == nil && !isByteSlice(e)
}

// hasLenCheck reports whether the function calls len(p), or passes p to a
// helper whose name mentions Len/Items (guard.RequireMaxLen, …).
func hasLenCheck(f *funcInfo, p string) bool {
	return containsCall(f.decl.Body, func(c *ast.CallExpr) bool {
		name := callName(c)
		if name == "len" || strings.Contains(name, "Len") || strings.Contains(name, "Items") || strings.HasPrefix(name, "RuneCount") {
			for _, arg := range c.Args {
				if mentions(arg, p) {
					return true
				}
			}
		}
		return false
	}) != nil
}
