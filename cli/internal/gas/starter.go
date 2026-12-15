package gas

import (
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"strings"
)

// File is one source file for Starter.
type File struct {
	Name, Body string
}

// StarterResult is a first bench config for a realm, with what Starter could
// not decide.
type StarterResult struct {
	Config  Config
	Skipped []string // "Func: reason"
}

// setupPrefixes rank the write functions that most likely add one item.
var setupPrefixes = []string{"Add", "Create", "New", "Register", "Post", "Submit", "Mint", "Deposit", "Insert", "Put", "Set"}

// Starter reads a realm's exported functions and writes a bench config that
// grows the state with one write function and measures every exported
// function whose arguments it can fill. Crossing functions (first parameter
// `cur realm`) are measured as transactions, the others as queries. It is a
// starting point: the setup must add one item per iteration, and the
// argument values are placeholders.
func Starter(pkgPath string, files []File) (StarterResult, error) {
	type fn struct {
		name     string
		crossing bool
		setup    []string // argument templates while growing the state
		call     []string // argument templates for the measured call
	}
	var res StarterResult
	var fns []fn
	hasRender := false
	fset := token.NewFileSet()
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	for _, f := range files {
		if !strings.HasSuffix(f.Name, ".gno") || strings.HasSuffix(f.Name, "_test.gno") || strings.HasSuffix(f.Name, "_filetest.gno") {
			continue
		}
		af, err := parser.ParseFile(fset, f.Name, f.Body, 0)
		if err != nil {
			return res, err
		}
		for _, d := range af.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv != nil || !fd.Name.IsExported() {
				continue
			}
			if fd.Name.Name == "Render" {
				hasRender = true
				continue
			}
			x := fn{name: fd.Name.Name}
			params := fd.Type.Params.List
			if len(params) > 0 {
				if id, ok := params[0].Type.(*ast.Ident); ok && id.Name == "realm" {
					x.crossing = true
					params = params[1:]
				}
			}
			bad := ""
			for _, p := range params {
				s, c, ok := argTemplates(p.Type)
				if !ok {
					bad = "argument type " + typeString(p.Type) + " has no placeholder"
					break
				}
				n := len(p.Names)
				if n == 0 {
					n = 1
				}
				for i := 0; i < n; i++ {
					x.setup = append(x.setup, s)
					x.call = append(x.call, c)
				}
			}
			if bad != "" {
				res.Skipped = append(res.Skipped, x.name+": "+bad)
				continue
			}
			fns = append(fns, x)
		}
	}

	// The setup: the best-named crossing function, else the first one.
	setup := -1
	for _, pre := range setupPrefixes {
		for i, f := range fns {
			if f.crossing && strings.HasPrefix(f.name, pre) {
				setup = i
				break
			}
		}
		if setup >= 0 {
			break
		}
	}
	if setup < 0 {
		for i, f := range fns {
			if f.crossing {
				setup = i
				break
			}
		}
	}
	c := Config{
		PkgPath:   pkgPath,
		Sizes:     []int{10, 50, 100, 200, 400},
		ProjectTo: DefaultProjectTo,
		MaxTxGas:  DefaultMaxTxGas,
	}
	if setup >= 0 {
		c.Setup = Setup{Func: fns[setup].name, Args: fns[setup].setup}
	}
	for _, f := range fns {
		c.Calls = append(c.Calls, Call{Func: f.name, Args: f.call, Query: !f.crossing})
	}
	if hasRender {
		empty := ""
		c.Calls = append(c.Calls, Call{Render: &empty})
	}
	res.Config = c
	return res, nil
}

// argTemplates gives the argument templates for a parameter type: one while
// growing the state ({i}: the item index) and one for the measured call
// ({n}: the size, {mid}: n/2, {caller}: the caller's address).
func argTemplates(t ast.Expr) (setup, call string, ok bool) {
	switch typeString(t) {
	case "string":
		return "item {i}", "bench {n}", true
	case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64":
		return "{i}", "{mid}", true
	case "bool":
		return "true", "true", true
	case "address", "std.Address":
		return "{caller}", "{caller}", true
	}
	return "", "", false
}

func typeString(t ast.Expr) string {
	switch x := t.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return typeString(x.X) + "." + x.Sel.Name
	case *ast.StarExpr:
		return "*" + typeString(x.X)
	case *ast.ArrayType:
		return "[]" + typeString(x.Elt)
	case *ast.Ellipsis:
		return "..." + typeString(x.Elt)
	case *ast.MapType:
		return "map[" + typeString(x.Key) + "]" + typeString(x.Value)
	case *ast.FuncType:
		return "func"
	}
	return "?"
}
