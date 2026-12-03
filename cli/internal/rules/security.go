package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"strings"
)

var privilegedWords = []string{
	"Set", "Update", "Delete", "Remove", "Withdraw", "Mint", "Burn",
	"Pause", "Unpause", "Admin", "Config",
}

// camelWords splits "UpdateFee" into ["Update", "Fee"].
func camelWords(s string) []string {
	var out []string
	start := 0
	for i := 1; i < len(s); i++ {
		if s[i] >= 'A' && s[i] <= 'Z' && !(s[i-1] >= 'A' && s[i-1] <= 'Z') {
			out = append(out, s[start:i])
			start = i
		}
	}
	return append(out, s[start:])
}

func isPrivilegedName(name string) bool {
	for _, w := range camelWords(name) {
		for _, p := range privilegedWords {
			// a whole word: SetFee and Settings' "Set", never Settle
			if w == p || w == p+"s" {
				return true
			}
		}
	}
	return false
}

var moneyParam = []string{"amount", "amt", "value", "qty", "coins", "deposit", "sum"}
var moneyFunc = []string{"Deposit", "Fund", "Stake", "Pay", "Buy", "Credit", "TopUp"}

func hasAny(s string, words []string, lower bool) bool {
	if lower {
		s = strings.ToLower(s)
	}
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

func (a *analyzer) securityRules() {
	for _, f := range a.funcs {
		fired := map[string]bool{}

		// AS-S01 / AS-S02: fund movement or minting reachable from an
		// exported crossing function (directly or through local helpers)
		// without a caller check on the way.
		entry := f.crossing && f.exported && !f.method
		if entry && !f.checks {
			ctl := map[string]bool{}
			for i, p := range paramNames(f) {
				if i > 0 && p != "_" {
					ctl[p] = true
				}
			}
			// Only a payout whose recipient or amount the caller picks: coins
			// sent to addresses read from state are a design choice.
			if site, direct := a.reach(f, func(c *ast.CallExpr) bool { return callName(c) == "SendCoins" }); site != "" && a.callerChosenPayout(f, ctl, map[string]bool{}) != "" {
				sev, note := "", ""
				if !direct {
					sev, note = High, "through helpers: check whether triggering the payout is meant to be public"
				}
				fd := a.add(f, f.file, "AS-S01", f.decl.Pos(), sev,
					fmt.Sprintf("%s is a crossing function that reaches SendCoins (%s) without checking the caller.", f.name, site))
				fd.Note = note
				fired["AS-S01"] = true
			}
			if site, direct := a.reach(f, func(c *ast.CallExpr) bool {
				n := callName(c)
				return n == "Mint" || n == "IssueCoin"
			}); site != "" {
				sev, note := "", ""
				if !direct {
					sev, note = High, "through helpers: check whether this mint is meant to be public"
				}
				fd := a.add(f, f.file, "AS-S02", f.decl.Pos(), sev,
					fmt.Sprintf("%s reaches a mint (%s) without checking the caller.", f.name, site))
				fd.Note = note
				fired["AS-S02"] = true
			}
		}

		if f.exported && !f.method {
			a.ruleS03(f)
		}
		if entry {
			a.ruleS04(f)
		}

		// AS-S06: privileged-looking name, writes state, no caller check.
		if f.crossing && f.exported && !f.checks && !fired["AS-S01"] && !fired["AS-S02"] &&
			isPrivilegedName(f.name) && len(a.writes(f, f.decl.Body)) > 0 {
			a.add(f, f.file, "AS-S06", f.decl.Pos(), "",
				fmt.Sprintf("%s looks admin-only but anyone can call it and it writes state.", f.name))
		}

		// AS-S08: unchecked type assertion on state, in exported functions.
		if f.exported && !f.method {
			a.ruleS08(f)
		}

		// AS-S09: address argument used without IsValid. An unguarded
		// SendCoins (AS-S01) already covers the worse problem.
		if entry && !fired["AS-S01"] {
			a.ruleS09(f)
		}
	}
	a.ruleS05()
	a.ruleS07()
}

// flowsToState reports whether expression e ends up in a state write in f:
// directly in a write's right-hand side or arguments, or through a local
// variable that does.
func (a *analyzer) flowsToState(f *funcInfo, e ast.Expr, ws []write) bool {
	for _, w := range ws {
		for _, r := range w.rhs {
			if contains(r, e) {
				return true
			}
		}
	}
	// e assigned to a local that is later written.
	var local string
	ast.Inspect(f.decl.Body, func(x ast.Node) bool {
		as, ok := x.(*ast.AssignStmt)
		if !ok || len(as.Lhs) != len(as.Rhs) {
			return true
		}
		for i, r := range as.Rhs {
			if contains(r, e) {
				if id, ok := as.Lhs[i].(*ast.Ident); ok && f.locals[id.Name] {
					local = id.Name
				}
			}
		}
		return true
	})
	if local == "" {
		return false
	}
	for _, w := range ws {
		for _, r := range w.rhs {
			if mentions(r, local) {
				return true
			}
		}
	}
	return false
}

func contains(root, target ast.Node) bool {
	found := false
	ast.Inspect(root, func(x ast.Node) bool {
		if x == target {
			found = true
		}
		return !found
	})
	return found
}

// AS-S03: subtraction written to state without a prior comparison.
func (a *analyzer) ruleS03(f *funcInfo) {
	ws := a.writes(f, f.decl.Body)
	if len(ws) == 0 {
		return
	}
	// Only caller-controlled amounts: the subtrahend must derive from a
	// parameter. Internal bookkeeping (totals of stored values) is not flagged.
	params := map[string]bool{}
	for i, fld := range f.decl.Type.Params.List {
		if i == 0 && f.crossing {
			continue
		}
		for _, n := range fld.Names {
			params[n.Name] = true
		}
	}
	if len(params) == 0 {
		return
	}
	t := a.valueTaint(f, params)
	compared := func(names []string, before token.Pos) bool {
		hit := false
		ast.Inspect(f.decl.Body, func(x ast.Node) bool {
			be, ok := x.(*ast.BinaryExpr)
			if !ok || be.Pos() >= before {
				return true
			}
			switch be.Op {
			case token.LSS, token.LEQ, token.GTR, token.GEQ:
				for _, n := range names {
					if mentions(be, n) {
						hit = true
					}
				}
			}
			return !hit
		})
		return hit
	}
	ast.Inspect(f.decl.Body, func(x ast.Node) bool {
		var sub ast.Expr
		var pos token.Pos
		switch s := x.(type) {
		case *ast.BinaryExpr:
			if s.Op != token.SUB {
				return true
			}
			if !a.flowsToState(f, s, ws) {
				return true
			}
			sub, pos = s.Y, s.OpPos
		case *ast.AssignStmt:
			if s.Tok != token.SUB_ASSIGN || len(s.Lhs) != 1 || a.stateOf(f, s.Lhs[0]) == nil {
				return true
			}
			sub, pos = s.Rhs[0], s.TokPos
		default:
			return true
		}
		if _, lit := sub.(*ast.BasicLit); lit {
			return true
		}
		if c, ok := sub.(*ast.CallExpr); ok && callName(c) == "len" {
			return true
		}
		if len(a.valueSources(f, sub, t)) == 0 {
			return true
		}
		var names []string
		for _, n := range identNames(sub) {
			if a.state[n] == nil || f.locals[n] {
				names = append(names, n)
			}
		}
		if len(names) == 0 || compared(names, pos) || a.comparedInHelper(f, names, pos) {
			return true
		}
		a.add(f, f.file, "AS-S03", pos, "",
			fmt.Sprintf("`%s` is subtracted and written to state with no prior comparison against the balance.",
				strings.Join(names, ", ")))
		return true
	})
}

// AS-S04: credit from an amount argument without reading the coins sent.
func (a *analyzer) ruleS04(f *funcInfo) {
	if containsCall(f.decl.Body, func(c *ast.CallExpr) bool {
		n := callName(c)
		// TransferFrom: a GRC20 deposit pulled from the caller (engine 0.5)
		return n == "OriginSend" || n == "GetCoins" || n == "TransferFrom"
	}) != nil {
		return
	}
	// A trusted caller may credit freely; a function that pays coins out is a
	// withdrawal, not a deposit.
	if a.restricted(f) {
		return
	}
	if site, _ := a.reach(f, func(c *ast.CallExpr) bool { return callName(c) == "SendCoins" }); site != "" {
		return
	}
	ints := paramsOfType(f, isIdentType("int", "int64", "int32", "uint", "uint64", "uint32"))
	ws := a.writes(f, f.decl.Body)
	for _, p := range ints {
		if !hasAny(p, moneyParam, true) && !hasAny(f.name, moneyFunc, false) {
			continue
		}
		if a.pinned(f, p) {
			continue // only accepted at constant values (an allocation, a fixed fee)
		}
		credited := false
		ast.Inspect(f.decl.Body, func(x ast.Node) bool {
			switch s := x.(type) {
			case *ast.BinaryExpr:
				if s.Op == token.ADD && mentions(s, p) && a.flowsToState(f, s, ws) {
					credited = true
				}
			case *ast.AssignStmt:
				if s.Tok == token.ADD_ASSIGN && len(s.Lhs) == 1 && a.stateOf(f, s.Lhs[0]) != nil && mentions(s.Rhs[0], p) {
					credited = true
				}
			}
			return !credited
		})
		if credited {
			a.add(f, f.file, "AS-S04", f.decl.Pos(), "",
				fmt.Sprintf("%s credits state with the `%s` argument but never reads banker.OriginSend().", f.name, p))
			return
		}
	}
}

// AS-S05: block height or time used in a modulo.
func (a *analyzer) ruleS05() {
	for _, f := range a.funcs {
		ast.Inspect(f.decl.Body, func(x ast.Node) bool {
			be, ok := x.(*ast.BinaryExpr)
			if !ok || be.Op != token.REM {
				return true
			}
			if c := containsCall(be, func(c *ast.CallExpr) bool {
				n := callName(c)
				if n == "ChainHeight" {
					return true
				}
				if sel, ok := c.Fun.(*ast.SelectorExpr); ok && n == "Now" {
					if id, ok := sel.X.(*ast.Ident); ok && f.file.imports[id.Name] == "time" {
						return true
					}
				}
				return false
			}); c != nil {
				a.add(f, f.file, "AS-S05", be.OpPos, "",
					fmt.Sprintf("%s() %% n is predictable; it is not a source of randomness.", callName(c)))
			}
			return true
		})
	}
}

// AS-S07: admin/owner fixed at init and never reassigned.
func (a *analyzer) ruleS07() {
	for _, name := range sortedKeys(a.state) {
		v := a.state[name]
		l := strings.ToLower(name)
		if v.init == nil || !(strings.Contains(l, "admin") || strings.Contains(l, "owner")) || !isAddressValue(v) {
			continue
		}
		reassigned := false
		for _, f := range a.funcs {
			for _, w := range a.writes(f, f.decl.Body) {
				if w.v == v {
					reassigned = true
				}
			}
			if v.kind == kOwnable && containsCall(f.decl.Body, func(c *ast.CallExpr) bool {
				sel, ok := c.Fun.(*ast.SelectorExpr)
				return ok && sel.Sel.Name == "TransferOwnership" && a.stateOf(f, sel.X) == v
			}) != nil {
				reassigned = true
			}
		}
		if !reassigned {
			fi := v.file
			a.findings = append(a.findings, Finding{
				Rule: "AS-S07", Severity: Low, Category: Security,
				File: fi.name, Line: v.line, Code: lineOf(fi, v.line),
				Message: fmt.Sprintf("`%s` is set once and no function can change it.", name),
			})
		}
	}
}

// AS-S08: v.(T) without comma-ok on a value read from state.
func (a *analyzer) ruleS08(f *funcInfo) {
	fromState := map[string]bool{}
	isStateRead := func(e ast.Expr) bool {
		c, ok := e.(*ast.CallExpr)
		if !ok {
			return false
		}
		sel, ok := c.Fun.(*ast.SelectorExpr)
		return ok && a.stateOf(f, sel.X) != nil
	}
	commaOK := map[ast.Expr]bool{}
	ast.Inspect(f.decl.Body, func(x ast.Node) bool {
		switch s := x.(type) {
		case *ast.AssignStmt:
			if len(s.Rhs) == 1 && isStateRead(s.Rhs[0]) {
				if id, ok := s.Lhs[len(s.Lhs)-1].(*ast.Ident); ok {
					fromState[id.Name] = true
				}
			}
			if len(s.Lhs) == 2 && len(s.Rhs) == 1 {
				commaOK[s.Rhs[0]] = true
			}
		case *ast.ValueSpec:
			if len(s.Names) == 2 && len(s.Values) == 1 {
				commaOK[s.Values[0]] = true
			}
		}
		return true
	})
	ast.Inspect(f.decl.Body, func(x ast.Node) bool {
		ta, ok := x.(*ast.TypeAssertExpr)
		if !ok || ta.Type == nil || commaOK[ta] {
			return true
		}
		id, isID := ta.X.(*ast.Ident)
		if isID && (checkedBefore(f.decl.Body, id.Name, ta.Pos()) || callbackParam(f.decl.Body, id.Name, ta.Pos())) {
			return true // if v == nil { panic(...) } handles the missing value
		}
		if (isID && fromState[id.Name]) || isStateRead(ta.X) {
			a.add(f, f.file, "AS-S08", ta.Lparen, "",
				fmt.Sprintf("Unchecked type assertion in exported %s panics if the stored value is missing or of another type.", f.name))
		}
		return true
	})
}

// AS-S09: address argument sent coins or stored without IsValid().
func (a *analyzer) ruleS09(f *funcInfo) {
	addrs := paramsOfType(f, isIdentType("address"))
	if len(addrs) == 0 || a.restricted(f) {
		return
	}
	ws := a.writes(f, f.decl.Body)
	for _, p := range addrs {
		validated := containsCall(f.decl.Body, func(c *ast.CallExpr) bool {
			if !strings.Contains(callName(c), "Valid") {
				return false
			}
			if sel, ok := c.Fun.(*ast.SelectorExpr); ok && mentions(sel.X, p) {
				return true
			}
			for _, arg := range c.Args {
				if mentions(arg, p) {
					return true
				}
			}
			return false
		}) != nil
		if validated {
			continue
		}
		used := containsCall(f.decl.Body, func(c *ast.CallExpr) bool {
			if callName(c) != "SendCoins" {
				return false
			}
			for _, arg := range c.Args {
				if mentions(arg, p) {
					return true
				}
			}
			return false
		}) != nil
		for _, w := range ws {
			for _, r := range w.rhs {
				if mentions(r, p) {
					used = true
				}
			}
			if as, ok := w.node.(*ast.AssignStmt); ok {
				for _, l := range as.Lhs {
					if mentions(l, p) {
						used = true
					}
				}
			}
		}
		if used {
			a.add(f, f.file, "AS-S09", f.decl.Pos(), "",
				fmt.Sprintf("Address argument `%s` of %s is used without `%s.IsValid()`.", p, f.name, p))
		}
	}
}

func lineOf(fi *fileInfo, n int) string {
	lines := strings.Split(fi.body, "\n")
	if n <= 0 || n > len(lines) {
		return ""
	}
	return strings.TrimSpace(lines[n-1])
}

// isAddressValue reports whether a state variable holds an address or an
// ownable: address("g1…"), a "g1…" literal, chain.PackageAddress(…), or an
// ownable.New… value.
func isAddressValue(v *stateVar) bool {
	if v.kind == kOwnable {
		return true
	}
	switch e := v.init.(type) {
	case *ast.BasicLit:
		return e.Kind == token.STRING && strings.HasPrefix(strings.Trim(e.Value, "\"`"), "g1")
	case *ast.CallExpr:
		switch callName(e) {
		case "address", "PackageAddress", "Address", "DerivePkgAddr":
			return true
		}
	}
	return false
}

// reach looks for a call matching pred in f or in the local functions it
// calls (transitively), skipping helpers that check the caller themselves.
// It returns "file:line" of the first hit with the helper chain, and whether
// the call sits directly in f.
func (a *analyzer) reach(f *funcInfo, pred func(*ast.CallExpr) bool) (string, bool) {
	if c := containsCall(f.decl.Body, pred); c != nil {
		return fmt.Sprintf("%s:%d", f.file.name, a.line(c.Pos())), true
	}
	seen := map[string]bool{f.name: true}
	var walk func(g *funcInfo, chain string) string
	walk = func(g *funcInfo, chain string) string {
		for _, name := range sortedKeys(g.calls) {
			h := a.byName[name]
			if h == nil || h.checks || seen[name] {
				continue
			}
			seen[name] = true
			via := chain + " via " + name
			if c := containsCall(h.decl.Body, pred); c != nil {
				return fmt.Sprintf("%s:%d%s", h.file.name, a.line(c.Pos()), via)
			}
			if r := walk(h, via); r != "" {
				return r
			}
		}
		return ""
	}
	return walk(f, ""), false
}

// valueSources is sources() for the value of e: identifiers used only as a
// key to read state (balances[key], tree.Get(key)) do not count.
func (a *analyzer) valueSources(f *funcInfo, e ast.Expr, t map[string]map[string]bool) map[string]bool {
	out := map[string]bool{}
	ast.Inspect(e, func(x ast.Node) bool {
		switch v := x.(type) {
		case *ast.IndexExpr:
			if a.stateOf(f, v.X) != nil {
				return false
			}
		case *ast.CallExpr:
			if sel, ok := v.Fun.(*ast.SelectorExpr); ok && a.stateOf(f, sel.X) != nil {
				return false
			}
		case *ast.Ident:
			for p := range t[v.Name] {
				out[p] = true
			}
		}
		return true
	})
	return out
}

// checkedBefore reports a nil check of name (v == nil, v != nil) or a
// tree.Has(…) guard before pos: the missing value is already handled.
func checkedBefore(body ast.Node, name string, pos token.Pos) bool {
	found := false
	ast.Inspect(body, func(x ast.Node) bool {
		if found || x == nil || x.Pos() >= pos {
			return !found
		}
		switch v := x.(type) {
		case *ast.BinaryExpr:
			if v.Op == token.EQL || v.Op == token.NEQ {
				l, lok := v.X.(*ast.Ident)
				r, rok := v.Y.(*ast.Ident)
				if lok && rok && ((l.Name == name && r.Name == "nil") || (r.Name == name && l.Name == "nil")) {
					found = true
				}
			}
		case *ast.IfStmt:
			if c := containsCall(v.Cond, func(c *ast.CallExpr) bool { return callName(c) == "Has" }); c != nil && v.Body.Pos() < pos && pos < v.Body.End() {
				found = true
			}
		}
		return !found
	})
	return found
}

// callbackParam reports that name at pos is a parameter of an enclosing
// function literal (an Iterate callback's value, which is never missing),
// not the variable of the same name outside it.
func callbackParam(body ast.Node, name string, pos token.Pos) bool {
	found := false
	ast.Inspect(body, func(x ast.Node) bool {
		fl, ok := x.(*ast.FuncLit)
		if !ok || pos < fl.Body.Pos() || pos >= fl.Body.End() {
			return !found
		}
		for _, fld := range fl.Type.Params.List {
			for _, n := range fld.Names {
				if n.Name == name {
					found = true
				}
			}
		}
		return !found
	})
	return found
}
