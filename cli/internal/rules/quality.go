package rules

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"go/ast"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"assayer/internal/source"
)

func (a *analyzer) qualityRules(pkg *source.Package) {
	first := a.files[0]
	if !pkg.HasTests() {
		a.findings = append(a.findings, Finding{
			Rule: "AS-Q01", Severity: Catalog["AS-Q01"].Severity, Category: Quality,
			File: first.name, Line: 1, Message: "No *_test.gno or filetest in the package.",
		})
	}
	if !pkg.HasReadme {
		a.findings = append(a.findings, Finding{
			Rule: "AS-Q03", Severity: Catalog["AS-Q03"].Severity, Category: Quality,
			File: first.name, Line: 1, Message: "No README.md next to the package.",
		})
	}
	for _, f := range a.funcs {
		if !f.exported || f.decl.Doc != nil {
			continue
		}
		if f.method && !exportedRecv(f) {
			continue
		}
		a.add(f, f.file, "AS-Q02", f.decl.Pos(), "", fmt.Sprintf("Exported %s has no doc comment.", f.name))
	}
}

// exportedRecv reports whether a method's receiver type is exported.
func exportedRecv(f *funcInfo) bool {
	if f.decl.Recv == nil || len(f.decl.Recv.List) == 0 {
		return false
	}
	t := f.decl.Recv.List[0].Type
	if s, ok := t.(*ast.StarExpr); ok {
		t = s.X
	}
	id, ok := t.(*ast.Ident)
	return ok && ast.IsExported(id.Name)
}

var lintLine = regexp.MustCompile(`^(.+?\.gno):(\d+):(\d+):\s*(.*)$`)

// Lint runs `gno lint` on a local package directory (AS-Q04). It returns no
// findings, and a note, when the gno binary is missing or fails to start.
func Lint(pkg *source.Package) ([]Finding, string) {
	if pkg.Dir == "" {
		return nil, "gno lint skipped: remote package"
	}
	bin, err := exec.LookPath("gno")
	if err != nil {
		return nil, "gno lint skipped: `gno` not on PATH"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "lint", ".")
	cmd.Dir = pkg.Dir
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	runErr := cmd.Run()
	var fs []Finding
	seen := map[string]bool{}
	sc := bufio.NewScanner(&out)
	for sc.Scan() {
		m := lintLine.FindStringSubmatch(strings.TrimSpace(sc.Text()))
		if m == nil {
			continue
		}
		file := filepath.Base(m[1])
		ln, _ := strconv.Atoi(m[2])
		key := file + ":" + m[2]
		if seen[key] || len(fs) >= 10 {
			continue
		}
		seen[key] = true
		code := ""
		for _, f := range pkg.Files {
			if f.Name == file {
				code = source.Line(f.Body, ln)
			}
		}
		fs = append(fs, Finding{
			Rule: "AS-Q04", Severity: Catalog["AS-Q04"].Severity, Category: Quality,
			File: file, Line: ln, Code: code, Message: "gno lint: " + m[4],
		})
	}
	if runErr != nil && len(fs) == 0 {
		if _, ok := runErr.(*exec.ExitError); !ok {
			return nil, "gno lint skipped: " + runErr.Error()
		}
		return nil, "gno lint failed without file positions: " + firstLine(out.String())
	}
	return fs, ""
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
