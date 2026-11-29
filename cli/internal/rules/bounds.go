package rules

import (
	"go/ast"
	"go/token"
	"strings"
)

// This file holds the checks that tell a bounded pattern from an unbounded
// one: loops with a constant trip count, slices trimmed to a constant length,
// lengths checked in a helper, values read back from state, and coins sent to
// an address the caller does not choose. They were added after measuring the
// rules on realms by other builders (docs/EVALUATION.md).

// isStatic reports an expression fixed at compile time: a literal, a
// package-level constant, or arithmetic on those.
func (a *analyzer) isStatic(f *funcInfo, e ast.Expr) bool {
	switch v := e.(type) {
	case *ast.BasicLit:
		return true
	case *ast.Ident:
		return a.consts[v.Name] && (f == nil || !f.locals[v.Name])
	case *ast.ParenExpr:
		return a.isStatic(f, v.X)
	case *ast.BinaryExpr:
		return a.isStatic(f, v.X) && a.isStatic(f, v.Y)
	case *ast.UnaryExpr:
		return a.isStatic(f, v.X)
	case *ast.CallExpr: // int64(10), len of a fixed array
		if len(v.Args) == 1 {
			if id, ok := v.Fun.(*ast.Ident); ok {
				switch id.Name {
				case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64":
					return a.isStatic(f, v.Args[0])
				case "len":
					if s := a.stateOf(f, v.Args[0]); s != nil && s.fixed {
						return true
					}
				}
			}
		}
	}
	return false
}

// paramNames lists f's parameters in call order, the realm parameter included.
func paramNames(f *funcInfo) []string {
	var out []string
	for _, fld := range f.decl.Type.Params.List {
		if len(fld.Names) == 0 {
			out = append(out, "_")
		}
		for _, n := range fld.Names {
			out = append(out, n.Name)
		}
	}
	return out
}

// callSites returns every call of the plain function name in the package.
func (a *analyzer) callSites(name string) []*ast.CallExpr {
	var out []*ast.CallExpr
	for _, fi := range a.files {
		ast.Inspect(fi.ast, func(x ast.Node) bool {
			if c, ok := x.(*ast.CallExpr); ok {
				if id, ok := c.Fun.(*ast.Ident); ok && id.Name == name {
					out = append(out, c)
				}
			}
			return true
		})
	}
	return out
}

// staticAtCallers reports that unexported f is only ever called with a
// compile-time value for parameter p (meter(v, 10) for every caller).
func (a *analyzer) staticAtCallers(f *funcInfo, p string) bool {
	if f.exported || f.method {
		return false
	}
	idx := -1
	for i, n := range paramNames(f) {
		if n == p {
			idx = i
		}
	}
	sites := a.callSites(f.name)
	if idx < 0 || len(sites) == 0 {
		return false
	}
	for _, c := range sites {
		if idx >= len(c.Args) || !a.isStatic(nil, c.Args[idx]) {
			return false
		}
	}
	return true
}

// fixedVariadic reports that p is f's variadic parameter and every caller
// lists the values one by one (cards(a, b, c)), never spreads a slice.
func (a *analyzer) fixedVariadic(f *funcInfo, p string) bool {
	if f.exported || f.method {
		return false
	}
	ps := f.decl.Type.Params.List
	if len(ps) == 0 {
		return false
	}
	last := ps[len(ps)-1]
	if _, ok := last.Type.(*ast.Ellipsis); !ok || len(last.Names) != 1 || last.Names[0].Name != p {
		return false
	}
	sites := a.callSites(f.name)
	if len(sites) == 0 {
		return false
	}
	for _, c := range sites {
		if c.Ellipsis.IsValid() {
			return false
		}
	}
	return true
}

// localLiteral reports a local declared from a composite literal and never
// appended to: units := []unit{{…}, {…}}.
func localLiteral(f *funcInfo, name string) bool {
	lit, grows := false, false
	ast.Inspect(f.decl.Body, func(x ast.Node) bool {
		as, ok := x.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for i, l := range as.Lhs {
			id, ok := l.(*ast.Ident)
			if !ok || id.Name != name || i >= len(as.Rhs) {
				continue
			}
			if _, ok := as.Rhs[i].(*ast.CompositeLit); ok && as.Tok == token.DEFINE {
				lit = true
			} else {
				grows = true
			}
		}
		return true
	})
	return lit && !grows
}

// loopBounded reports a loop whose trip count is a compile-time constant.
func (a *analyzer) loopBounded(f *funcInfo, loop ast.Node) bool {
	static := func(e ast.Expr) bool {
		if a.isStatic(f, e) {
			return true
		}
		id, ok := e.(*ast.Ident)
		return ok && a.staticAtCallers(f, id.Name)
	}
	switch s := loop.(type) {
	case *ast.ForStmt:
		be, ok := s.Cond.(*ast.BinaryExpr)
		if !ok {
			return false
		}
		switch be.Op {
		case token.LSS, token.LEQ, token.GTR, token.GEQ, token.NEQ:
			return static(be.X) || static(be.Y)
		}
	case *ast.RangeStmt:
		x := s.X
		if se, ok := x.(*ast.SliceExpr); ok {
			x = se.X
		}
		switch v := x.(type) {
		case *ast.CompositeLit:
			return true
		case *ast.Ident:
			if a.isStatic(f, v) || localLiteral(f, v.Name) || a.fixedVariadic(f, v.Name) {
				return true
			}
			if sv := a.stateOf(f, v); sv != nil && sv.fixed {
				return true
			}
		case *ast.BasicLit:
			return true
		}
	}
	return false
}

// declaredIn reports that the last declaration of name before pos in f lies
// inside node n (a fresh variable for every iteration of a loop body).
func declaredIn(f *funcInfo, name string, pos token.Pos, n ast.Node) bool {
	var last token.Pos
	ast.Inspect(f.decl.Body, func(x ast.Node) bool {
		var ids []*ast.Ident
		switch s := x.(type) {
		case *ast.AssignStmt:
			if s.Tok == token.DEFINE {
				for _, l := range s.Lhs {
					if id, ok := l.(*ast.Ident); ok {
						ids = append(ids, id)
					}
				}
			}
		case *ast.ValueSpec:
			ids = s.Names
		}
		for _, id := range ids {
			if id.Name == name && id.Pos() < pos && id.Pos() > last {
				last = id.Pos()
			}
		}
		return true
	})
	return last.IsValid() && last >= n.Pos() && last < n.End()
}

// boundedExit reports a loop body that stops after a constant number of
// rounds: if shown >= maxRows { return true } (or break).
func (a *analyzer) boundedExit(f *funcInfo, body ast.Node) bool {
	found := false
	ast.Inspect(body, func(x ast.Node) bool {
		is, ok := x.(*ast.IfStmt)
		if !ok || found {
			return !found
		}
		be, ok := is.Cond.(*ast.BinaryExpr)
		if !ok {
			return true
		}
		switch be.Op {
		case token.GEQ, token.GTR, token.EQL, token.LSS, token.LEQ:
		default:
			return true
		}
		if !a.isStatic(f, be.X) && !a.isStatic(f, be.Y) {
			return true
		}
		ast.Inspect(is.Body, func(y ast.Node) bool {
			switch s := y.(type) {
			case *ast.ReturnStmt:
				found = true
			case *ast.BranchStmt:
				if s.Tok == token.BREAK {
					found = true
				}
			case *ast.FuncLit:
				return false
			}
			return !found
		})
		return !found
	})
	return found
}

// findCaps marks state slices trimmed to a constant length after they grow:
// if len(wall) > Max { wall = wall[len(wall)-Max:] }.
func (a *analyzer) findCaps() {
	// A slice given as a literal and never written afterwards is a constant
	// list: var styles = []string{"a", "b", "c"}.
	written := map[*stateVar]bool{}
	for _, f := range a.funcs {
		for _, w := range a.writes(f, f.decl.Body) {
			written[w.v] = true
		}
	}
	for _, v := range a.state {
		if _, lit := v.init.(*ast.CompositeLit); lit && v.kind == kSlice && !written[v] {
			v.fixed = true
		}
	}
	for _, f := range a.funcs {
		ast.Inspect(f.decl.Body, func(x ast.Node) bool {
			is, ok := x.(*ast.IfStmt)
			if !ok {
				return true
			}
			be, ok := is.Cond.(*ast.BinaryExpr)
			if !ok || (be.Op != token.GTR && be.Op != token.GEQ) || !a.isStatic(f, be.Y) {
				return true
			}
			if lit, ok := be.Y.(*ast.BasicLit); ok && lit.Value == "0" {
				return true // if len(q) > 0 { q = q[1:] } pops a queue, it does not cap it
			}
			c, ok := be.X.(*ast.CallExpr)
			if !ok || callName(c) != "len" || len(c.Args) != 1 {
				return true
			}
			v := a.stateOf(f, c.Args[0])
			if v == nil || v.kind != kSlice {
				return true
			}
			for _, st := range is.Body.List {
				as, ok := st.(*ast.AssignStmt)
				if !ok || len(as.Lhs) != 1 || len(as.Rhs) != 1 || a.stateOf(f, as.Lhs[0]) != v {
					continue
				}
				if se, ok := as.Rhs[0].(*ast.SliceExpr); ok && a.stateOf(f, se.X) == v {
					v.capped = true
				}
			}
			return true
		})
	}
}

// validatorName is a helper name that by convention rejects bad input:
// ValidateKeyHex, validName, cleanName, requireShort, mustParse…
func validatorName(name string) bool {
	l := strings.ToLower(name)
	for _, p := range []string{"valid", "check", "require", "must", "sanitize", "clean", "normalize", "assert", "verify", "ensure", "trunc", "clip", "limit", "parse"} {
		if strings.HasPrefix(l, p) {
			return true
		}
	}
	return false
}

// lenChecked reports that parameter p of f has its length limited: in f
// itself (len(p), RequireMaxLen(p), utf8.RuneCountInString(p)), in a local
// helper that p is passed to (followed three calls deep), or by an imported
// validator (pw.ValidateKeyHex(p)).
func (a *analyzer) lenChecked(f *funcInfo, p string, depth int) bool {
	// a check on any local derived from p counts: rs := []rune(p); len(rs) > Max
	for v, from := range strictTaint(f, p) {
		// never a state variable (len(posts)), and never a name declared
		// twice: the taint is by name, so a reused name would mix two values
		if from[p] && (v == p || (f.locals[v] && declCount(f, v) == 1)) && hasLenCheck(f, v) {
			return true
		}
	}
	if depth >= 3 {
		return false
	}
	found := false
	ast.Inspect(f.decl.Body, func(x ast.Node) bool {
		c, ok := x.(*ast.CallExpr)
		if !ok || found {
			return !found
		}
		for i, arg := range c.Args {
			if !mentions(arg, p) {
				continue
			}
			if id, ok := c.Fun.(*ast.Ident); ok {
				if g := a.byName[id.Name]; g != nil && g != f {
					if ps := paramNames(g); i < len(ps) && a.lenChecked(g, ps[i], depth+1) {
						found = true
					}
					continue
				}
			}
			if _, ok := c.Fun.(*ast.SelectorExpr); ok && validatorName(callName(c)) {
				found = true
			}
		}
		return !found
	})
	return found
}

// readsState reports a local function that reads a package-level variable:
// its result is stored data, not a value the caller picked.
func (a *analyzer) readsState(g *funcInfo) bool {
	return a.readsStateSeen(g, map[string]bool{})
}

func (a *analyzer) readsStateSeen(g *funcInfo, seen map[string]bool) bool {
	if seen[g.name] {
		return false
	}
	seen[g.name] = true
	hit := false
	ast.Inspect(g.decl.Body, func(x ast.Node) bool {
		if id, ok := x.(*ast.Ident); ok && a.state[id.Name] != nil && !g.locals[id.Name] {
			hit = true
		}
		return !hit
	})
	for c := range g.calls {
		if h := a.byName[c]; !hit && h != nil && a.readsStateSeen(h, seen) {
			hit = true
		}
	}
	return hit
}

// valueTaint is taint() where a lookup through a local function that reads
// state (q := mustOpen(id)) yields stored data, not the parameter.
func (a *analyzer) valueTaint(f *funcInfo, params map[string]bool) map[string]map[string]bool {
	t := map[string]map[string]bool{}
	for p := range params {
		t[p] = map[string]bool{p: true}
	}
	names := func(e ast.Expr) []string {
		var out []string
		ast.Inspect(e, func(x ast.Node) bool {
			switch v := x.(type) {
			case *ast.CallExpr:
				if id, ok := v.Fun.(*ast.Ident); ok {
					if g := a.byName[id.Name]; g != nil && a.readsState(g) {
						return false
					}
				}
				if sel, ok := v.Fun.(*ast.SelectorExpr); ok && a.stateOf(f, sel.X) != nil {
					return false // tree.Get(key)
				}
			case *ast.IndexExpr:
				if a.stateOf(f, v.X) != nil {
					return false // balances[key]
				}
			case *ast.Ident:
				out = append(out, v.Name)
			}
			return true
		})
		return out
	}
	for changed := true; changed; {
		changed = false
		ast.Inspect(f.decl.Body, func(x ast.Node) bool {
			var lhs []ast.Expr
			var rhs []ast.Expr
			switch s := x.(type) {
			case *ast.AssignStmt:
				if len(s.Lhs) != len(s.Rhs) {
					return true
				}
				lhs, rhs = s.Lhs, s.Rhs
			case *ast.RangeStmt: // for _, c := range q.Contribs
				if s.Value != nil {
					lhs, rhs = []ast.Expr{s.Value}, []ast.Expr{s.X}
				}
			default:
				return true
			}
			for i, l := range lhs {
				id, ok := l.(*ast.Ident)
				if !ok {
					continue
				}
				for _, n := range names(rhs[i]) {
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

// callerChosenPayout reports a SendCoins reachable from g whose recipient or
// amount derives from a caller-controlled parameter of g (ctl), following
// local helpers that receive such values. Coins sent to addresses read from
// state (refunds to stored contributors, payouts to stored seats) are not
// caller-chosen. It returns the call site.
func (a *analyzer) callerChosenPayout(g *funcInfo, ctl map[string]bool, seen map[string]bool) string {
	if len(ctl) == 0 || seen[g.name] {
		return ""
	}
	seen[g.name] = true
	t := a.valueTaint(g, ctl)
	site := ""
	ast.Inspect(g.decl.Body, func(x ast.Node) bool {
		c, ok := x.(*ast.CallExpr)
		if !ok || site != "" {
			return site == ""
		}
		if callName(c) == "SendCoins" && len(c.Args) >= 3 {
			for _, arg := range c.Args[1:3] {
				if len(sources(arg, t)) > 0 {
					site = g.file.name + ":" + itoa(a.line(c.Pos()))
				}
			}
			return true
		}
		id, ok := c.Fun.(*ast.Ident)
		if !ok {
			return true
		}
		h := a.byName[id.Name]
		if h == nil || h.checks {
			return true
		}
		ps := paramNames(h)
		next := map[string]bool{}
		for i, arg := range c.Args {
			if i < len(ps) && len(sources(arg, t)) > 0 {
				next[ps[i]] = true
			}
		}
		if s := a.callerChosenPayout(h, next, seen); s != "" {
			site = s + " via " + h.name
		}
		return true
	})
	return site
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// declCount counts the declarations of name inside f's body.
func declCount(f *funcInfo, name string) int {
	n := 0
	ast.Inspect(f.decl.Body, func(x ast.Node) bool {
		switch s := x.(type) {
		case *ast.AssignStmt:
			if s.Tok == token.DEFINE {
				for _, l := range s.Lhs {
					if id, ok := l.(*ast.Ident); ok && id.Name == name {
						n++
					}
				}
			}
		case *ast.ValueSpec:
			for _, id := range s.Names {
				if id.Name == name {
					n++
				}
			}
		case *ast.RangeStmt:
			if s.Tok == token.DEFINE {
				for _, e := range []ast.Expr{s.Key, s.Value} {
					if id, ok := e.(*ast.Ident); ok && id.Name == name {
						n++
					}
				}
			}
		}
		return true
	})
	return n
}

// strictTaint is taint() from one parameter that never flows through a name
// declared more than once in f (two different variables called p).
func strictTaint(f *funcInfo, p string) map[string]map[string]bool {
	t := map[string]map[string]bool{p: {p: true}}
	ok := func(name string) bool { return name == p || declCount(f, name) == 1 }
	for changed := true; changed; {
		changed = false
		ast.Inspect(f.decl.Body, func(x ast.Node) bool {
			as, isAs := x.(*ast.AssignStmt)
			if !isAs || len(as.Lhs) != len(as.Rhs) {
				return true
			}
			for i, l := range as.Lhs {
				id, isID := l.(*ast.Ident)
				if !isID || !ok(id.Name) || t[id.Name] != nil {
					continue
				}
				for _, n := range identNames(as.Rhs[i]) {
					if t[n] != nil && ok(n) {
						t[id.Name] = map[string]bool{p: true}
						changed = true
						break
					}
				}
			}
			return true
		})
	}
	return t
}

// growingLoop returns the body of loop when its trip count grows with state
// (a state loop, or a range over what a state-walking local function
// returns), else nil.
func (a *analyzer) growingLoop(f *funcInfo, loop ast.Node, growing map[ast.Node]bool) ast.Node {
	body := innerBody(loop)
	if growing[loop] {
		return body
	}
	rs, ok := loop.(*ast.RangeStmt)
	if !ok {
		return nil
	}
	x := rs.X
	if id, ok := x.(*ast.Ident); ok && f.locals[id.Name] && declCount(f, id.Name) == 1 {
		x = nil // list := Leaderboard(); for _, p := range list
		ast.Inspect(f.decl.Body, func(n ast.Node) bool {
			if as, ok := n.(*ast.AssignStmt); ok && len(as.Lhs) == len(as.Rhs) {
				for i, l := range as.Lhs {
					if lid, ok := l.(*ast.Ident); ok && lid.Name == id.Name {
						x = as.Rhs[i]
					}
				}
			}
			return x == nil
		})
	}
	c, ok := x.(*ast.CallExpr)
	if !ok {
		return nil
	}
	fn, ok := c.Fun.(*ast.Ident)
	if !ok {
		return nil
	}
	if g := a.byName[fn.Name]; g != nil && g != f && len(a.stateLoops(g, g.decl.Body)) > 0 {
		return body
	}
	return nil
}
