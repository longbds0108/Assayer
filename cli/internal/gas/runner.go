package gas

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"

	"assayer/internal/source"
)

// Point is one measurement: the cost of one call when the state holds N items.
type Point struct {
	N       int   `json:"n"`
	Gas     int64 `json:"gas"`
	Storage int64 `json:"storage"`
}

// Series is every measurement of one call.
type Series struct {
	Name     string  `json:"name"`
	Crossing bool    `json:"crossing"`
	Render   bool    `json:"render,omitempty"`
	Points   []Point `json:"points"`
	Err      string  `json:"error,omitempty"`
}

// Runner measures every call of cfg at every size.
// GnoTestRunner (offline) and GnokeyRunner (chain) run for real;
// FakeRunner returns canned series for tests.
type Runner interface {
	Run(cfg *Config, target *Target) ([]Series, error)
}

// Sig is what the generators need to know about a function.
type Sig struct {
	Crossing bool
	Params   []string // Gno type of each non-realm parameter, as written
}

// Target is the package under measurement.
type Target struct {
	PkgPath string
	Pkg     *source.Package // nil in chain mode when the source is not local
	Sigs    map[string]Sig
	Order   []string // exported functions in source order
}

// NewTarget parses the package's function signatures.
func NewTarget(pkgPath string, pkg *source.Package) (*Target, error) {
	t := &Target{PkgPath: pkgPath, Pkg: pkg, Sigs: map[string]Sig{}}
	if pkg == nil {
		return t, nil
	}
	fset := token.NewFileSet()
	for _, f := range pkg.Sources() {
		af, err := parser.ParseFile(fset, f.Name, f.Body, 0)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Name, err)
		}
		for _, d := range af.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv != nil || !fd.Name.IsExported() {
				continue
			}
			var sig Sig
			for i, fld := range fd.Type.Params.List {
				typ := exprString(fld.Type)
				if i == 0 && typ == "realm" {
					sig.Crossing = true
					continue
				}
				n := len(fld.Names)
				if n == 0 {
					n = 1
				}
				for j := 0; j < n; j++ {
					sig.Params = append(sig.Params, typ)
				}
			}
			t.Sigs[fd.Name.Name] = sig
			t.Order = append(t.Order, fd.Name.Name)
		}
	}
	return t, nil
}

// Sig returns the signature of fn, or a best guess when the source is unknown.
func (t *Target) Sig(fn string, query bool) (Sig, error) {
	if s, ok := t.Sigs[fn]; ok {
		return s, nil
	}
	if t.Pkg != nil {
		return Sig{}, fmt.Errorf("function %s not found in %s", fn, t.PkgPath)
	}
	return Sig{Crossing: !query}, nil
}

func exprString(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		return exprString(v.X) + "." + v.Sel.Name
	case *ast.StarExpr:
		return "*" + exprString(v.X)
	case *ast.ArrayType:
		if v.Len == nil {
			return "[]" + exprString(v.Elt)
		}
		return "[...]" + exprString(v.Elt)
	case *ast.Ellipsis:
		return "..." + exprString(v.Elt)
	}
	return "?"
}

// FakeRunner returns fixed series (for tests and dry runs).
type FakeRunner struct{ Series []Series }

// Run implements Runner.
func (f FakeRunner) Run(*Config, *Target) ([]Series, error) { return f.Series, nil }

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
