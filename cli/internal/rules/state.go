package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"sort"
	"strings"
)

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// isAppendTo reports whether e is append(x, …) for the state slice v.
func (a *analyzer) isAppendTo(f *funcInfo, e ast.Expr, v *stateVar) (*ast.CallExpr, bool) {
	c, ok := e.(*ast.CallExpr)
	if !ok || callName(c) != "append" || len(c.Args) == 0 {
		return nil, false
	}
	return c, a.stateOf(f, c.Args[0]) == v
}

func (a *analyzer) stateRules() {
	type site struct {
		fn   string
		file string
		line int
	}
	growth := map[string][]site{}

	for _, f := range a.funcs {
		ast.Inspect(f.decl.Body, func(x ast.Node) bool {
			switch s := x.(type) {
			case *ast.AssignStmt:
				for i, l := range s.Lhs {
					v := a.stateOf(f, l)
					if v == nil {
						continue
					}
					switch v.kind {
					case kSlice:
						id, plain := l.(*ast.Ident)
						if !plain || id.Name != v.name || i >= len(s.Rhs) {
							continue
						}
						c, ok := a.isAppendTo(f, s.Rhs[i], v)
						if !ok {
							continue
						}
						if f.crossing {
							growth[v.name] = append(growth[v.name], site{f.name, f.file.name, a.line(s.Pos())})
						}
						// AS-T03: append(x[:i], x[i+1:]...)
						if c.Ellipsis.IsValid() && len(c.Args) == 2 {
							_, a0 := c.Args[0].(*ast.SliceExpr)
							_, a1 := c.Args[1].(*ast.SliceExpr)
							if a0 && a1 {
								a.add(f, f.file, "AS-T03", s.Pos(), "",
									fmt.Sprintf("Removing from state slice `%s` by shifting is O(n) and re-saves the whole slice.", v.name))
							}
						}
					case kMap:
						if _, idx := l.(*ast.IndexExpr); idx && f.crossing {
							growth[v.name] = append(growth[v.name], site{f.name, f.file.name, a.line(s.Pos())})
						}
					}
				}
			case *ast.IncDecStmt:
				if v := a.stateOf(f, s.X); v != nil && v.kind == kMap && f.crossing {
					if _, idx := s.X.(*ast.IndexExpr); idx {
						growth[v.name] = append(growth[v.name], site{f.name, f.file.name, a.line(s.Pos())})
					}
				}
			case *ast.CallExpr:
				if id, ok := s.Fun.(*ast.Ident); ok && id.Name == "delete" && len(s.Args) > 0 && f.crossing {
					if v := a.stateOf(f, s.Args[0]); v != nil && v.kind == kMap {
						growth[v.name] = append(growth[v.name], site{f.name, f.file.name, a.line(s.Pos())})
					}
				}
			}
			return true
		})

		if f.crossing && f.exported && !f.method {
			a.ruleT02(f)
			a.ruleT04(f)
		}
	}

	// AS-T01: one finding per collection, at its declaration.
	for _, name := range sortedKeys(growth) {
		v := a.state[name]
		if v.capped || v.fixed || v.trusted {
			continue
		}
		sites := growth[name]
		sev, what := Medium, "map"
		if v.kind == kSlice {
			sev, what = High, "slice"
		}
		var where []string
		var related []string
		seen := map[string]bool{}
		for _, s := range sites {
			where = append(where, fmt.Sprintf("%s (%s:%d)", s.fn, s.file, s.line))
			if !seen[s.fn] {
				related = append(related, s.fn)
				seen[s.fn] = true
			}
		}
		a.findings = append(a.findings, Finding{
			Rule: "AS-T01", Severity: sev, Category: State,
			File: v.file.name, Line: v.line, Code: lineOf(v.file, v.line),
			Message: fmt.Sprintf("Package-level %s `%s` is re-saved whole on every write; written by %s.",
				what, name, strings.Join(where, ", ")),
			Related: related,
		})
	}
}

// AS-T02: string/[]byte argument stored into a collection with no length check.
func (a *analyzer) ruleT02(f *funcInfo) {
	params := map[string]bool{}
	for _, p := range paramsOfType(f, func(e ast.Expr) bool { return isIdentType("string")(e) || isByteSlice(e) }) {
		params[p] = true
	}
	if len(params) == 0 || a.restricted(f) {
		return // only a trusted caller (admin, oracle, DAO) can store here
	}
	t := a.valueTaint(f, params) // a record looked up by the argument is not the argument
	stored := map[string]bool{}
	for _, w := range a.writes(f, f.decl.Body) {
		if w.v.kind == kValue || w.v.kind == kOwnable {
			continue
		}
		var exprs []ast.Expr
		exprs = append(exprs, w.rhs...)
		if as, ok := w.node.(*ast.AssignStmt); ok {
			for _, l := range as.Lhs {
				if ix, ok := l.(*ast.IndexExpr); ok && !a.keyMustExist(f, w.v, ix.Index) {
					exprs = append(exprs, ix.Index)
				}
			}
		}
		for _, e := range exprs {
			for p := range sources(e, t) {
				stored[p] = true
			}
		}
	}
	var bad []string
	for _, p := range sortedKeys(stored) {
		if !a.lenChecked(f, p, 0) {
			bad = append(bad, p)
		}
	}
	if len(bad) > 0 {
		a.add(f, f.file, "AS-T02", f.decl.Pos(), "",
			fmt.Sprintf("%s stores `%s` into state with no length limit.", f.name, strings.Join(bad, "`, `")))
	}
}

// AS-T04: slice argument iterated or stored with no length check.
func (a *analyzer) ruleT04(f *funcInfo) {
	if a.restricted(f) {
		return
	}
	for _, p := range paramsOfType(f, isSliceParam) {
		if hasLenCheck(f, p) {
			continue
		}
		// Iterating the caller's own slice only costs the caller; it matters
		// when each element writes state or the slice itself is stored.
		used := false
		ast.Inspect(f.decl.Body, func(x ast.Node) bool {
			if r, ok := x.(*ast.RangeStmt); ok && mentions(r.X, p) && len(a.writes(f, r.Body)) > 0 {
				used = true
			}
			return !used
		})
		for _, w := range a.writes(f, f.decl.Body) {
			for _, r := range w.rhs {
				if mentions(r, p) {
					used = true
				}
			}
		}
		if used {
			a.add(f, f.file, "AS-T04", f.decl.Pos(), "",
				fmt.Sprintf("Slice argument `%s` of %s has no length limit.", p, f.name))
		}
	}
}

// ---------------------------------------------------------------- cost

type stateLoop struct {
	node      ast.Node  // RangeStmt, ForStmt or the Iterate CallExpr
	body      ast.Node  // loop body (or callback body)
	pos       token.Pos // where to report
	what      string    // collection name
	earlyExit bool
}

// stateLoops finds loops in n that walk a whole state collection.
func (a *analyzer) stateLoops(f *funcInfo, n ast.Node) []stateLoop {
	var out []stateLoop
	ast.Inspect(n, func(x ast.Node) bool {
		switch s := x.(type) {
		case *ast.RangeStmt:
			if v := a.stateOf(f, s.X); v != nil && !v.fixed && !v.capped && !v.trusted {
				out = append(out, stateLoop{s, s.Body, s.For, v.name, hasEarlyExit(s.Body)})
			}
		case *ast.ForStmt:
			if s.Cond == nil {
				return true
			}
			var hit *stateVar
			ast.Inspect(s.Cond, func(y ast.Node) bool {
				c, ok := y.(*ast.CallExpr)
				if !ok {
					return true
				}
				if callName(c) == "len" && len(c.Args) == 1 {
					if v := a.stateOf(f, c.Args[0]); v != nil && !v.fixed && !v.capped && !v.trusted {
						hit = v
					}
				}
				if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Size" {
					if v := a.stateOf(f, sel.X); v != nil {
						hit = v
					}
				}
				return hit == nil
			})
			if hit != nil {
				out = append(out, stateLoop{s, s.Body, s.For, hit.name, hasEarlyExit(s.Body)})
			}
		case *ast.CallExpr:
			sel, ok := s.Fun.(*ast.SelectorExpr)
			if !ok || (sel.Sel.Name != "Iterate" && sel.Sel.Name != "ReverseIterate") || len(s.Args) != 3 {
				return true
			}
			v := a.stateOf(f, sel.X)
			if v == nil || v.capped || v.trusted || v.fixed || !isEmptyString(s.Args[0]) || !isEmptyString(s.Args[1]) {
				return true
			}
			l := stateLoop{node: s, body: s.Args[2], pos: s.Pos(), what: v.name}
			if fl, ok := s.Args[2].(*ast.FuncLit); ok {
				l.body = fl.Body
				l.earlyExit = callbackStops(fl.Body)
			}
			out = append(out, l)
		}
		return true
	})
	return out
}

func isEmptyString(e ast.Expr) bool {
	bl, ok := e.(*ast.BasicLit)
	return ok && bl.Kind == token.STRING && (bl.Value == `""` || bl.Value == "``")
}

// hasEarlyExit reports a break or return in a loop body (ignoring nested
// function literals and breaks that belong to inner loops/switches).
func hasEarlyExit(body ast.Node) bool {
	found := false
	var walk func(n ast.Node, inner bool)
	walk = func(n ast.Node, inner bool) {
		ast.Inspect(n, func(x ast.Node) bool {
			if found || x == nil {
				return false
			}
			switch s := x.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ReturnStmt:
				found = true
			case *ast.BranchStmt:
				if s.Tok == token.BREAK && (!inner || s.Label != nil) {
					found = true
				}
			case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
				if x != body {
					walk(innerBody(x), true)
					return false
				}
			}
			return true
		})
	}
	walk(body, false)
	return found
}

func innerBody(n ast.Node) ast.Node {
	switch s := n.(type) {
	case *ast.ForStmt:
		return s.Body
	case *ast.RangeStmt:
		return s.Body
	case *ast.SwitchStmt:
		return s.Body
	case *ast.TypeSwitchStmt:
		return s.Body
	case *ast.SelectStmt:
		return s.Body
	}
	return n
}

// callbackStops reports an Iterate callback that can return true (stop).
func callbackStops(body *ast.BlockStmt) bool {
	stops := false
	ast.Inspect(body, func(x ast.Node) bool {
		if _, ok := x.(*ast.FuncLit); ok {
			return false
		}
		if r, ok := x.(*ast.ReturnStmt); ok && len(r.Results) == 1 {
			if id, ok := r.Results[0].(*ast.Ident); !ok || id.Name != "false" {
				stops = true
			}
		}
		return true
	})
	return stops
}

func (a *analyzer) costRules() {
	for _, f := range a.funcs {
		loops := a.stateLoops(f, f.decl.Body)
		nested := map[ast.Node]bool{}
		for _, outer := range loops {
			for _, inner := range loops {
				if inner.node != outer.node && contains(outer.body, inner.node) {
					if !nested[outer.node] {
						sev, note := High, ""
						if outer.earlyExit && inner.earlyExit {
							sev, note = Lower(sev), "has early exit"
						}
						fd := a.add(f, f.file, "AS-G04", outer.pos, sev,
							fmt.Sprintf("%s nests a loop over `%s` inside a loop over `%s`: O(n²).", f.name, inner.what, outer.what))
						fd.Note = note
						fd.Related = []string{measuredName(f)}
					}
					nested[outer.node], nested[inner.node] = true, true
				}
			}
		}
		for _, l := range loops {
			// init runs once, at deploy; a loop that stops after a constant
			// number of rounds is bounded however large the collection gets.
			if nested[l.node] || (f.name == "init" && !f.method) || (l.earlyExit && a.boundedExit(f, l.body)) {
				continue
			}
			rule, sev := "AS-G01", Medium
			if f.name == "Render" && !f.method {
				rule = "AS-G02"
			} else if f.crossing {
				sev = High
			}
			note := ""
			if l.earlyExit {
				sev, note = Lower(sev), "has early exit"
			}
			fd := a.add(f, f.file, rule, l.pos, sev,
				fmt.Sprintf("%s walks all of `%s`; gas grows with its size.", f.name, l.what))
			fd.Note = note
			fd.Related = []string{measuredName(f)}
		}
		a.ruleG03(f)
	}
}

// measuredName is how a function appears in gas results ("Render:" for Render).
func measuredName(f *funcInfo) string {
	if f.name == "Render" {
		return "Render:"
	}
	return f.name
}

// AS-G03: s += … on a string inside a loop.
func (a *analyzer) ruleG03(f *funcInfo) {
	strs := map[string]bool{}
	for _, fl := range []*ast.FieldList{f.decl.Type.Params, f.decl.Type.Results} {
		if fl == nil {
			continue
		}
		for _, fld := range fl.List {
			if isIdentType("string")(fld.Type) {
				for _, n := range fld.Names {
					strs[n.Name] = true
				}
			}
		}
	}
	ast.Inspect(f.decl.Body, func(x ast.Node) bool {
		switch s := x.(type) {
		case *ast.AssignStmt:
			if s.Tok == token.DEFINE && len(s.Lhs) == len(s.Rhs) {
				for i, l := range s.Lhs {
					if id, ok := l.(*ast.Ident); ok && looksString(s.Rhs[i]) {
						strs[id.Name] = true
					}
				}
			}
		case *ast.ValueSpec:
			if isIdentType("string")(s.Type) {
				for _, n := range s.Names {
					strs[n.Name] = true
				}
			}
			for i, v := range s.Values {
				if i < len(s.Names) && looksString(v) {
					strs[s.Names[i].Name] = true
				}
			}
		}
		return true
	})
	for name, v := range a.state {
		if v.kind == kValue && looksString(v.init) && !f.locals[name] {
			strs[name] = true
		}
	}
	var sites []*ast.AssignStmt
	var names []string
	// The copying only adds up when the loop's trip count grows with the
	// realm's state: a loop over a state collection (or an Iterate callback
	// on one), or over what a local function that walks state returns. And
	// the string must be declared outside the loop, so it grows across
	// iterations instead of starting fresh in each one.
	growing := map[ast.Node]bool{}
	for _, l := range a.stateLoops(f, f.decl.Body) {
		growing[l.node] = true
	}
	var visit func(n ast.Node, loop ast.Node)
	visit = func(n ast.Node, loop ast.Node) {
		ast.Inspect(n, func(x ast.Node) bool {
			switch s := x.(type) {
			case *ast.FuncLit:
				visit(s.Body, nil)
				return false
			case *ast.CallExpr:
				if growing[s] {
					if fl, ok := s.Args[2].(*ast.FuncLit); ok {
						visit(fl.Body, fl.Body)
						return false
					}
				}
			case *ast.ForStmt:
				visit(s.Body, a.growingLoop(f, s, growing))
				return false
			case *ast.RangeStmt:
				visit(s.Body, a.growingLoop(f, s, growing))
				return false
			case *ast.AssignStmt:
				if loop == nil || s.Tok != token.ADD_ASSIGN || len(s.Lhs) != 1 {
					return true
				}
				id, ok := s.Lhs[0].(*ast.Ident)
				if !ok || !(strs[id.Name] || looksString(s.Rhs[0])) {
					return true
				}
				if declaredIn(f, id.Name, s.Pos(), loop) {
					return true
				}
				sites = append(sites, s)
				names = append(names, id.Name)
			}
			return true
		})
	}
	visit(f.decl.Body, nil)
	if len(sites) == 0 {
		return
	}
	sort.Slice(sites, func(i, j int) bool { return sites[i].Pos() < sites[j].Pos() })
	msg := fmt.Sprintf("`%s += …` in a loop copies the whole string every iteration.", names[0])
	if len(sites) > 1 {
		var lines []string
		for _, s := range sites[1:] {
			lines = append(lines, fmt.Sprint(a.line(s.Pos())))
		}
		msg = fmt.Sprintf("%d string concatenations in loops in %s (also lines %s); each copies the whole string.",
			len(sites), f.name, strings.Join(lines, ", "))
	}
	a.add(f, f.file, "AS-G03", sites[0].Pos(), "", msg)
}

// looksString guesses whether e is a string expression.
func looksString(e ast.Expr) bool {
	if e == nil {
		return false
	}
	switch v := e.(type) {
	case *ast.BasicLit:
		return v.Kind == token.STRING
	case *ast.BinaryExpr:
		return v.Op == token.ADD && (looksString(v.X) || looksString(v.Y))
	case *ast.ParenExpr:
		return looksString(v.X)
	case *ast.CallExpr:
		switch callName(v) {
		case "Sprintf", "Sprint", "Sprintln", "Itoa", "FormatInt", "FormatUint", "Quote", "String", "Join", "Repeat", "TrimSpace":
			return true
		}
		if id, ok := v.Fun.(*ast.Ident); ok && id.Name == "string" {
			return true
		}
	}
	return false
}
