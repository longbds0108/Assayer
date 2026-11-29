// Package source loads the .gno files of one package, from a local directory
// or straight from a chain by package path.
package source

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// File is one source file of a package.
type File struct {
	Name string `json:"name"`
	Body string `json:"-"`
}

// Package is the unit Assayer audits.
type Package struct {
	PkgPath   string // module path, e.g. gno.land/r/demo/slowboard
	Dir       string // local directory; empty for a remote package
	Remote    string // RPC endpoint the files came from; empty for local
	Files     []File // .gno files (including tests), sorted by name
	HasReadme bool
	HasGnomod bool
	Gnomod    string // gnomod.toml body (remote packages)
}

// IsTest reports whether a file name is a unit test or a filetest.
func IsTest(name string) bool {
	return strings.HasSuffix(name, "_test.gno") || strings.HasSuffix(name, "_filetest.gno")
}

// Sources returns the non-test .gno files.
func (p *Package) Sources() []File {
	var out []File
	for _, f := range p.Files {
		if strings.HasSuffix(f.Name, ".gno") && !IsTest(f.Name) {
			out = append(out, f)
		}
	}
	return out
}

// HasTests reports whether the package ships any *_test.gno or filetest.
func (p *Package) HasTests() bool {
	for _, f := range p.Files {
		if IsTest(f.Name) {
			return true
		}
	}
	return false
}

// SourceHash is the hash board.Submit expects: sha256 (hex) over the non-test
// .gno files sorted by name, each serialized as "name\ncontent\n".
func (p *Package) SourceHash() string {
	files := p.Sources()
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	h := sha256.New()
	for _, f := range files {
		h.Write([]byte(f.Name + "\n" + f.Body + "\n"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Target is what the user named on the command line: a directory or a path.
func (p *Package) Target() string {
	if p.Dir != "" {
		return p.Dir
	}
	return p.PkgPath
}

// IsPkgPath reports whether arg names an on-chain package rather than a dir.
func IsPkgPath(arg string) bool {
	if _, err := os.Stat(arg); err == nil {
		return false
	}
	return strings.HasPrefix(arg, "gno.land/")
}

var moduleRe = regexp.MustCompile(`(?m)^\s*module\s*=\s*"([^"]+)"`)

// ModulePath reads the module path from a gnomod.toml body.
func ModulePath(gnomod string) string {
	if m := moduleRe.FindStringSubmatch(gnomod); m != nil {
		return m[1]
	}
	return ""
}

// LoadDir reads a package directory.
func LoadDir(dir string) (*Package, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}
	p := &Package{Dir: abs}
	for _, e := range entries {
		if e.IsDir() {
			if e.Name() == "filetests" {
				sub, _ := os.ReadDir(filepath.Join(abs, e.Name()))
				for _, s := range sub {
					if strings.HasSuffix(s.Name(), "_filetest.gno") {
						p.Files = append(p.Files, File{Name: "filetests/" + s.Name()})
					}
				}
			}
			continue
		}
		name := e.Name()
		switch {
		case strings.EqualFold(name, "README.md"):
			p.HasReadme = true
		case name == "gnomod.toml":
			p.HasGnomod = true
			b, err := os.ReadFile(filepath.Join(abs, name))
			if err != nil {
				return nil, err
			}
			p.PkgPath = ModulePath(string(b))
		case strings.HasSuffix(name, ".gno"):
			b, err := os.ReadFile(filepath.Join(abs, name))
			if err != nil {
				return nil, err
			}
			p.Files = append(p.Files, File{Name: name, Body: string(b)})
		}
	}
	if len(p.Sources()) == 0 {
		return nil, fmt.Errorf("%s: no .gno source files", dir)
	}
	sort.Slice(p.Files, func(i, j int) bool { return p.Files[i].Name < p.Files[j].Name })
	return p, nil
}

// Fetcher reads files of an on-chain package (see chain.Client).
type Fetcher interface {
	QFile(path string) (string, error)
}

// Fetch downloads a deployed package with vm/qfile.
func Fetch(f Fetcher, remote, pkgPath string) (*Package, error) {
	list, err := f.QFile(pkgPath)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", pkgPath, err)
	}
	p := &Package{PkgPath: pkgPath, Remote: remote}
	for _, name := range strings.Split(strings.TrimSpace(list), "\n") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		switch {
		case strings.EqualFold(name, "README.md"):
			p.HasReadme = true
			continue
		case name == "gnomod.toml":
			p.HasGnomod = true
			if body, err := f.QFile(pkgPath + "/" + name); err == nil {
				p.Gnomod = body
			}
			continue
		case !strings.HasSuffix(name, ".gno"):
			continue
		}
		body, err := f.QFile(pkgPath + "/" + name)
		if err != nil {
			return nil, fmt.Errorf("read %s/%s: %w", pkgPath, name, err)
		}
		p.Files = append(p.Files, File{Name: name, Body: body})
	}
	if len(p.Sources()) == 0 {
		return nil, errors.New(pkgPath + ": no .gno files on chain (wrong path or remote?)")
	}
	sort.Slice(p.Files, func(i, j int) bool { return p.Files[i].Name < p.Files[j].Name })
	return p, nil
}

// Save writes a fetched package under root/<path without gno.land/>, byte
// for byte, with its gnomod.toml, and returns the directory.
func (p *Package) Save(root string) (string, error) {
	dir := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(p.PkgPath, "gno.land/")))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	gnomod := p.Gnomod
	if gnomod == "" {
		gnomod = "module = \"" + p.PkgPath + "\"\ngno = \"0.9\"\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "gnomod.toml"), []byte(gnomod), 0o644); err != nil {
		return "", err
	}
	for _, f := range p.Files {
		if err := os.WriteFile(filepath.Join(dir, f.Name), []byte(f.Body), 0o644); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// OnChainImports lists the gno.land imports of the non-test files that are
// not shipped with gno itself (gno.land/p/nt/..., p/demo/..., r/sys/...).
func (p *Package) OnChainImports() []string {
	seen := map[string]bool{}
	fset := token.NewFileSet()
	for _, f := range p.Sources() {
		// the import declarations only: a string like "gno.land/r/" in the
		// code is not an import
		af, err := parser.ParseFile(fset, f.Name, f.Body, parser.ImportsOnly)
		if err != nil {
			continue
		}
		for _, spec := range af.Imports {
			imp := strings.Trim(spec.Path.Value, "`\"")
			if !strings.HasPrefix(imp, "gno.land/") {
				continue
			}
			if strings.HasPrefix(imp, "gno.land/p/nt/") || strings.HasPrefix(imp, "gno.land/p/demo/") || strings.HasPrefix(imp, "gno.land/r/sys/") {
				continue
			}
			seen[imp] = true
		}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// FetchTree downloads a package and every on-chain package it imports,
// transitively, in breadth-first order (the root first).
func FetchTree(f Fetcher, remote, root string) ([]*Package, error) {
	var out []*Package
	done := map[string]bool{}
	queue := []string{root}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if done[p] {
			continue
		}
		done[p] = true
		pkg, err := Fetch(f, remote, p)
		if err != nil {
			return nil, err
		}
		out = append(out, pkg)
		queue = append(queue, pkg.OnChainImports()...)
	}
	return out, nil
}

// Line returns line n (1-based) of a file body, trimmed.
func Line(body string, n int) string {
	if n <= 0 {
		return ""
	}
	lines := strings.Split(body, "\n")
	if n > len(lines) {
		return ""
	}
	return strings.TrimSpace(lines[n-1])
}
