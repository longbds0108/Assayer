package gas

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"assayer/internal/source"
)

// BenchUser is the caller the generated filetests impersonate (gnodev's test1).
const BenchUser = "g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5"

// GnoTestRunner measures offline: for every size n it generates one filetest
// that only builds the state (setup_n) and one per call (setup_n + call),
// runs `gno test -v`, and takes the gas and storage difference.
type GnoTestRunner struct {
	Gno     string        // gno binary; "gno" on PATH by default
	Timeout time.Duration // whole run; 10 minutes by default
	Keep    bool          // keep the temp dir (debugging)
	Log     func(format string, args ...any)
	// ExtraRoots are more gno workspaces to resolve local imports from (for
	// packages uploaded to `assayer serve`, which live outside any workspace).
	ExtraRoots []string
}

// Run implements Runner.
func (r GnoTestRunner) Run(cfg *Config, t *Target) ([]Series, error) {
	if t.Pkg == nil || t.Pkg.Dir == "" {
		return nil, fmt.Errorf("offline mode needs the package source on disk")
	}
	bin := r.Gno
	if bin == "" {
		bin = "gno"
	}
	if _, err := exec.LookPath(bin); err != nil {
		return nil, fmt.Errorf("offline mode needs the `gno` binary (v1.8): %w", err)
	}
	ws, err := os.MkdirTemp("", "assayer-bench-")
	if err != nil {
		return nil, err
	}
	if !r.Keep {
		defer os.RemoveAll(ws)
	} else if r.Log != nil {
		r.Log("keeping %s", ws)
	}
	pkgDir, err := stageWorkspace(ws, t.Pkg, r.ExtraRoots...)
	if err != nil {
		return nil, err
	}
	files, err := Filetests(cfg, t)
	if err != nil {
		return nil, err
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(pkgDir, name), []byte(body), 0o644); err != nil {
			return nil, err
		}
	}
	timeout := r.Timeout
	if timeout == 0 {
		timeout = 10 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if r.Log != nil {
		r.Log("running %d generated filetests with gno test (sizes %v)…", len(files), cfg.Sizes)
	}
	cmd := exec.CommandContext(ctx, bin, "test", "-v", ".")
	cmd.Dir = pkgDir
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	_ = cmd.Run() // failures are reported per filetest below
	results := ParseGnoTest(out.String(), t.PkgPath)
	if len(results) == 0 {
		return nil, fmt.Errorf("gno test produced no filetest results:\n%s", lastLines(out.String(), 20))
	}
	return Assemble(cfg, t, results)
}

// FiletestResult is one parsed `--- PASS/FAIL: file (…, gas: N, storage: …)` line.
type FiletestResult struct {
	Gas     int64
	Storage int64 // bytes added to the target realm
	Err     string
}

var resultLine = regexp.MustCompile(`^--- (PASS|FAIL): (?:.*/)?(z_assayer_[A-Za-z0-9_]+_filetest\.gno) \(elapsed: [^,]+, gas: (\d+)(?:, storage: (.*))?\)$`)
var storageEntry = regexp.MustCompile(`(\S+):([+-]\d+)b`)

// ParseGnoTest parses `gno test -v` output into per-file results.
func ParseGnoTest(out, pkgPath string) map[string]FiletestResult {
	res := map[string]FiletestResult{}
	var lastFail string
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if m := resultLine.FindStringSubmatch(line); m != nil {
			gas, _ := strconv.ParseInt(m[3], 10, 64)
			r := FiletestResult{Gas: gas}
			for _, e := range storageEntry.FindAllStringSubmatch(m[4], -1) {
				if e[1] == pkgPath {
					n, _ := strconv.ParseInt(e[2], 10, 64)
					r.Storage += n
				}
			}
			lastFail = ""
			if m[1] == "FAIL" {
				r.Err = "failed"
				lastFail = m[2]
			}
			res[m[2]] = r
			continue
		}
		if lastFail != "" {
			if strings.HasPrefix(line, "=== RUN") || strings.HasPrefix(line, "--- ") {
				lastFail = ""
				continue
			}
			if r := res[lastFail]; strings.TrimSpace(line) != "" && len(r.Err) < 400 {
				if r.Err == "failed" {
					r.Err = ""
				} else {
					r.Err += " "
				}
				r.Err += strings.TrimSpace(line)
				res[lastFail] = r
			}
		}
	}
	return res
}

func setupFile(n int) string { return fmt.Sprintf("z_assayer_s%d_filetest.gno", n) }
func callFile(i, n int) string {
	return fmt.Sprintf("z_assayer_c%d_%d_filetest.gno", i, n)
}

// Filetests generates every bench filetest, keyed by file name.
func Filetests(cfg *Config, t *Target) (map[string]string, error) {
	g, err := newGen(cfg, t)
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	for _, n := range cfg.Sizes {
		files[setupFile(n)] = g.file(n, -1)
		for i := range cfg.Calls {
			files[callFile(i, n)] = g.file(n, i)
		}
	}
	return files, g.err
}

// gen writes the bench filetests for one config.
type gen struct {
	cfg    *Config
	t      *Target
	before []string // statements, run once as the bench user
	loop   []string // statements of one setup iteration ({i} is the loop variable)
	strc   bool     // the loop uses strconv
	err    error
}

// benchCallerExpr is the address of setup iteration i (or "fresh").
func benchCallerExpr(i string) string {
	return `chain.PackageAddress("assayer/bench/caller/" + ` + i + `)`
}

func newGen(cfg *Config, t *Target) (*gen, error) {
	g := &gen{cfg: cfg, t: t}
	for _, st := range cfg.Before {
		stmt, _, err := stepStmt(st, t, Vars{}, "")
		if err != nil {
			return nil, fmt.Errorf("before: %w", err)
		}
		g.before = append(g.before, stmt)
	}
	for _, st := range cfg.Setup.AllSteps() {
		stmt, uses, err := stepStmt(st, t, Vars{}, "i")
		if err != nil {
			return nil, fmt.Errorf("setup: %w", err)
		}
		g.loop = append(g.loop, stmt)
		g.strc = g.strc || uses
	}
	return g, nil
}

// stepStmt renders one setup or before call. Vars are filled per size by
// the caller of Literal; here only {i} (the loop variable) and {caller} vary.
func stepStmt(st Step, t *Target, v Vars, loopVar string) (string, bool, error) {
	sig, err := t.Sig(st.Func, false)
	if err != nil {
		return "", false, err
	}
	if len(st.Args) != len(sig.Params) {
		return "", false, fmt.Errorf("%s: %d args given, function takes %d", st.Func, len(st.Args), len(sig.Params))
	}
	var args []string
	if sig.Crossing {
		args = append(args, "cross(cur)")
	}
	uses := false
	for j, a := range st.Args {
		e, u := Literal(a, sig.Params[j], v, loopVar)
		uses = uses || u
		args = append(args, e)
	}
	return "target." + st.Func + "(" + strings.Join(args, ", ") + ")", uses, nil
}

// legacy reports whether the config uses none of the multi-caller features,
// so the generated code stays byte-identical to earlier versions (and so do
// the measured numbers).
func (g *gen) legacy() bool {
	if g.cfg.Setup.Distinct() || len(g.cfg.Before) > 0 || len(g.cfg.Setup.Steps) > 0 {
		return false
	}
	for _, c := range g.cfg.Calls {
		if c.Caller == "first" || c.Caller == "fresh" {
			return false
		}
		for _, a := range c.Args {
			if UsesCaller(a) {
				return false
			}
		}
	}
	for _, a := range g.cfg.Setup.Args {
		if UsesCaller(a) {
			return false
		}
	}
	return true
}

// file renders the filetest for size n: the setup only (call < 0) or the
// setup followed by call number `call`.
func (g *gen) file(n, call int) string {
	stmt := ""
	var c Call
	if call >= 0 {
		c = g.cfg.Calls[call]
		var err error
		stmt, err = callStmt(c, g.t, Vars{I: n, N: n})
		if err != nil && g.err == nil {
			g.err = err
		}
	}
	// Per-size values ({n}, {mid}, {last}) are constants in the loop body.
	loop := make([]string, len(g.loop))
	strc := false
	for k, st := range g.cfg.Setup.AllSteps() {
		s, u, _ := stepStmt(st, g.t, Vars{N: n}, "i")
		loop[k] = s
		strc = strc || u
	}
	var b strings.Builder
	b.WriteString("// PKGPATH: gno.land/r/assayer/bench\n\n")
	b.WriteString("// Generated by assayer: do not edit.\n")
	b.WriteString("package bench\n\nimport (\n")
	if g.legacy() {
		if strc && n > 0 {
			b.WriteString("\t\"strconv\"\n")
		}
		b.WriteString("\t\"testing\"\n\n")
		fmt.Fprintf(&b, "\ttarget %q\n)\n\n", g.t.PkgPath)
		b.WriteString("func main(cur realm) {\n")
		fmt.Fprintf(&b, "\ttesting.SetRealm(testing.NewUserRealm(address(%q)))\n", BenchUser)
		if n > 0 {
			fmt.Fprintf(&b, "\tfor i := 0; i < %d; i++ {\n", n)
			for _, s := range loop {
				b.WriteString("\t\t" + s + "\n")
			}
			b.WriteString("\t}\n")
		}
		if stmt != "" {
			b.WriteString("\t" + stmt + "\n")
		}
		b.WriteString("}\n")
		return b.String()
	}
	b.WriteString("\t\"chain\"\n\t\"strconv\"\n\t\"testing\"\n\n")
	fmt.Fprintf(&b, "\ttarget %q\n)\n\n", g.t.PkgPath)
	b.WriteString("func main(cur realm) {\n")
	fmt.Fprintf(&b, "\tcaller := address(%q)\n", BenchUser)
	b.WriteString("\ttesting.SetRealm(testing.NewUserRealm(caller))\n")
	for _, s := range g.before {
		b.WriteString("\t" + s + "\n")
	}
	if n > 0 {
		fmt.Fprintf(&b, "\tfor i := 0; i < %d; i++ {\n", n)
		if g.cfg.Setup.Distinct() {
			b.WriteString("\t\tcaller = " + benchCallerExpr("strconv.Itoa(i)") + "\n")
			b.WriteString("\t\ttesting.SetRealm(testing.NewUserRealm(caller))\n")
		}
		for _, s := range loop {
			b.WriteString("\t\t" + s + "\n")
		}
		b.WriteString("\t}\n")
	}
	if stmt != "" {
		switch c.Caller {
		case "first":
			b.WriteString("\tcaller = " + benchCallerExpr(`"0"`) + "\n")
		case "fresh":
			b.WriteString("\tcaller = " + benchCallerExpr(`"fresh"`) + "\n")
		default:
			fmt.Fprintf(&b, "\tcaller = address(%q)\n", BenchUser)
		}
		b.WriteString("\ttesting.SetRealm(testing.NewUserRealm(caller))\n")
		b.WriteString("\t" + stmt + "\n")
	}
	// Keep every import and variable used whatever the config holds.
	b.WriteString("\t_ = caller\n\t_ = strconv.Itoa\n\t_ = chain.PackageAddress\n")
	b.WriteString("}\n")
	return b.String()
}

func callStmt(c Call, t *Target, v Vars) (string, error) {
	if c.Render != nil {
		return fmt.Sprintf("target.Render(%s)", strconv.Quote(Expand(*c.Render, v))), nil
	}
	sig, err := t.Sig(c.Func, c.Query)
	if err != nil {
		return "", err
	}
	if len(c.Args) != len(sig.Params) {
		return "", fmt.Errorf("call %s: %d args given, function takes %d", c.Func, len(c.Args), len(sig.Params))
	}
	var args []string
	if sig.Crossing {
		args = append(args, "cross(cur)")
	}
	for j, a := range c.Args {
		e, _ := Literal(a, sig.Params[j], v, "")
		args = append(args, e)
	}
	return "target." + c.Func + "(" + strings.Join(args, ", ") + ")", nil
}

// Assemble turns per-file results into one series per call.
func Assemble(cfg *Config, t *Target, res map[string]FiletestResult) ([]Series, error) {
	var out []Series
	for i, c := range cfg.Calls {
		s := Series{Name: c.Name(), Render: c.Render != nil}
		if c.Render == nil {
			sig, _ := t.Sig(c.Func, c.Query)
			s.Crossing = sig.Crossing
		}
		for _, n := range cfg.Sizes {
			base, okB := res[setupFile(n)]
			call, okC := res[callFile(i, n)]
			switch {
			case !okB || !okC:
				s.Err = fmt.Sprintf("no result at n=%d", n)
			case base.Err != "":
				s.Err = fmt.Sprintf("setup failed at n=%d: %s", n, base.Err)
			case call.Err != "":
				s.Err = fmt.Sprintf("call failed at n=%d: %s", n, call.Err)
			default:
				s.Points = append(s.Points, Point{N: n, Gas: call.Gas - base.Gas, Storage: call.Storage - base.Storage})
				continue
			}
			break
		}
		out = append(out, s)
	}
	return out, nil
}

// stageWorkspace copies the package (without its tests) into ws, plus every
// package it imports from its gno workspace, so local imports keep resolving.
// It returns the staged package directory.
func stageWorkspace(ws string, pkg *source.Package, extraRoots ...string) (string, error) {
	if err := os.WriteFile(filepath.Join(ws, "gnowork.toml"), nil, 0o644); err != nil {
		return "", err
	}
	modules := map[string]string{}
	for _, root := range extraRoots {
		for k, v := range scanModules(root) {
			modules[k] = v
		}
	}
	if root := workspaceRoot(pkg.Dir); root != "" {
		for k, v := range scanModules(root) {
			modules[k] = v
		}
	}
	dst := filepath.Join(ws, "target")
	if err := copyPkg(pkg.Dir, dst); err != nil {
		return "", err
	}
	// Copy local dependencies transitively.
	done := map[string]bool{pkg.PkgPath: true}
	queue := imports(pkg.Dir)
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if done[p] {
			continue
		}
		done[p] = true
		dir, ok := modules[p]
		if !ok {
			continue // resolved by gno from GNOROOT or the network
		}
		if err := copyPkg(dir, filepath.Join(ws, "deps", strings.ReplaceAll(p, "/", "_"))); err != nil {
			return "", err
		}
		queue = append(queue, imports(dir)...)
	}
	return dst, nil
}

func workspaceRoot(dir string) string {
	for d := dir; ; {
		if _, err := os.Stat(filepath.Join(d, "gnowork.toml")); err == nil {
			return d
		}
		parent := filepath.Dir(d)
		if parent == d {
			return ""
		}
		d = parent
	}
}

func scanModules(root string) map[string]string {
	mods := map[string]string{}
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == "gnomod.toml" {
			if b, err := os.ReadFile(path); err == nil {
				if m := source.ModulePath(string(b)); m != "" {
					mods[m] = filepath.Dir(path)
				}
			}
		}
		return nil
	})
	return mods
}

var importRe = regexp.MustCompile(`"(gno\.land/[^"]+)"`)

func imports(dir string) []string {
	entries, _ := os.ReadDir(dir)
	seen := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".gno") || source.IsTest(e.Name()) {
			continue
		}
		b, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		for _, m := range importRe.FindAllStringSubmatch(string(b), -1) {
			seen[m[1]] = true
		}
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func copyPkg(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || source.IsTest(name) || !(strings.HasSuffix(name, ".gno") || name == "gnomod.toml") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dst, name), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}
