// Package server is `assayer serve`: the Assayer dApp. It serves the web app
// (embedded) and a JSON API that runs audits, gas benchmarks, AI reviews and
// diffs. On-chain reads go straight from the browser to the RPC, and
// submissions are signed in the browser by the user's Adena wallet; the server
// never holds a user key (an optional dev key is for local gnodev only).
package server

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"assayer/internal/ai"
	"assayer/internal/audit"
	"assayer/internal/chain"
	"assayer/internal/gas"
	"assayer/internal/report"
	"assayer/internal/rules"
	"assayer/internal/source"
	"assayer/internal/verify"
)

//go:embed web
var webFS embed.FS

// Network is one chain the dApp can talk to.
type Network struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	RPC     string `json:"rpc"`
	ChainID string `json:"chainId"`
	Board   string `json:"board"`
	// SealedBoard is the commit-reveal board (assayer3), when there is one.
	SealedBoard string `json:"sealedBoard,omitempty"`
	Indexer     string `json:"indexer,omitempty"`
	Gnoweb      string `json:"gnoweb,omitempty"`
	Faucet      string `json:"faucet,omitempty"`
	Up          bool   `json:"up"`
}

// Discover reads each network's chain ID from its RPC, since testnet IDs
// change with every testnet. Unreachable networks keep their configured ID.
func (c *Config) Discover() {
	var wg sync.WaitGroup
	for i := range c.Networks {
		wg.Add(1)
		go func(n *Network) {
			defer wg.Done()
			if id, err := chain.NewClient(n.RPC).ChainID(); err == nil {
				n.ChainID, n.Up = id, true
			}
		}(&c.Networks[i])
	}
	wg.Wait()
}

// Config of the server.
type Config struct {
	Addr      string
	Workspace string // gno workspace with demo/ and the assayer packages
	Networks  []Network
	DevKey    chain.Gnokey // optional: lets the UI submit on local gnodev without a wallet
	// Web is the browser build (WebAssembly, no file system, no gno binary):
	// uploads are audited in memory, demos come with gas measured at build
	// time, and re-runs, gas measurement and the dev key stay in the local app.
	Web      bool
	WebDemos []WebDemo
}

// WebDemo is a demo realm packed into the browser build, with its report as
// measured by `gno test` when the site was built.
type WebDemo struct {
	Name    string         `json:"name"`
	PkgPath string         `json:"pkgpath"`
	Summary string         `json:"summary"`
	Bench   string         `json:"bench"`
	Files   []fileIn       `json:"files"`
	Readme  bool           `json:"readme"`
	Report  *report.Report `json:"report"`
}

func (d WebDemo) pkg() *source.Package {
	p := &source.Package{PkgPath: d.PkgPath, HasReadme: d.Readme, HasGnomod: true}
	for _, f := range d.Files {
		p.Files = append(p.Files, source.File{Name: f.Name, Body: f.Body})
	}
	return p
}

// errLocalOnly answers the features the browser build cannot run.
var errLocalOnly = errors.New("this runs in the local app (make serve): the browser cannot run gno or hold keys")

// Server is the HTTP handler.
type Server struct {
	cfg     Config
	mu      sync.Mutex // one gas benchmark at a time
	cacheMu sync.Mutex
	cache   map[string]*entry // audit id -> package and report
	order   []string
	tmp     string
}

type entry struct {
	pkg    *source.Package
	report *report.Report
}

// New creates a server.
func New(cfg Config) (*Server, error) {
	if cfg.Web {
		return &Server{cfg: cfg, cache: map[string]*entry{}}, nil
	}
	tmp, err := os.MkdirTemp("", "assayer-serve-")
	if err != nil {
		return nil, err
	}
	return &Server{cfg: cfg, cache: map[string]*entry{}, tmp: tmp}, nil
}

// Close removes temporary uploads.
func (s *Server) Close() {
	if s.tmp != "" {
		os.RemoveAll(s.tmp)
	}
}

// Handler returns the routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/config", s.handleConfig)
	mux.HandleFunc("/api/rules", s.handleRules)
	mux.HandleFunc("/api/demos", s.handleDemos)
	mux.HandleFunc("/api/audit", s.handleAudit)
	mux.HandleFunc("/api/suggest", s.handleSuggest)
	mux.HandleFunc("/api/review", s.handleReview)
	mux.HandleFunc("/api/diff", s.handleDiff)
	mux.HandleFunc("/api/submit-args", s.handleSubmitArgs)
	mux.HandleFunc("/api/submit-dev", s.handleSubmitDev)
	mux.HandleFunc("/api/fund-dev", s.handleFundDev)
	mux.HandleFunc("/api/source", s.handleSource)
	mux.HandleFunc("/api/verify", s.handleVerify)
	sub, _ := fs.Sub(webFS, "web")
	mux.Handle("/", http.FileServer(http.FS(sub)))
	return securityHeaders(mux)
}

func securityHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		h.ServeHTTP(w, r)
	})
}

// ---------------------------------------------------------------- helpers

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func readJSON(r *http.Request, v any) error {
	if r.Method != http.MethodPost {
		return errors.New("POST only")
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 8<<20))
	return dec.Decode(v)
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Server) remember(pkg *source.Package, rep *report.Report) string {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	id := newID()
	s.cache[id] = &entry{pkg: pkg, report: rep}
	s.order = append(s.order, id)
	for len(s.order) > 64 {
		delete(s.cache, s.order[0])
		s.order = s.order[1:]
	}
	return id
}

func (s *Server) lookup(id string) *entry {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	return s.cache[id]
}

// ---------------------------------------------------------------- config & rules

func (s *Server) handleConfig(w http.ResponseWriter, _ *http.Request) {
	_, gnoErr := exec.LookPath("gno")
	writeJSON(w, http.StatusOK, map[string]any{
		"version":    report.Version,
		"networks":   s.cfg.Networks,
		"web":        s.cfg.Web,
		"gno":        !s.cfg.Web && gnoErr == nil,
		"ai":         ai.Provider(),
		"devKey":     s.cfg.DevKey.Key != "",
		"devAddress": s.devAddress(),
	})
}

func (s *Server) devAddress() string {
	if s.cfg.DevKey.Key == "" {
		return ""
	}
	if strings.HasPrefix(s.cfg.DevKey.Key, "g1") {
		return s.cfg.DevKey.Key
	}
	if s.cfg.DevKey.Key == "test1" {
		return gas.BenchUser
	}
	return ""
}

type ruleJSON struct {
	ID, Category, Severity, Title, Risk, Attacker, Check, Fix, Example string
	Confidence                                                         report.Confidence // advisory grade from the held-out evaluation
}

func (s *Server) handleRules(w http.ResponseWriter, _ *http.Request) {
	var out []ruleJSON
	for _, id := range rules.IDs() {
		r := rules.Catalog[id]
		out = append(out, ruleJSON{r.ID, r.Category, r.Severity, r.Title, r.Risk, r.Attacker, r.Check, r.Fix, r.Example, report.ConfidenceOf(r.ID)})
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------------------------------------------------------------- demos

type demo struct {
	Name    string `json:"name"`
	Dir     string `json:"dir"`
	PkgPath string `json:"pkgpath"`
	Summary string `json:"summary"`
	Bench   string `json:"bench,omitempty"` // bench config JSON text
}

var demoBlurb = map[string]string{
	"leakyvault": "Deliberately buggy ugnot vault: unguarded drain, negative balances, fake deposits.",
	"slowboard":  "Deliberately expensive guestbook: slice state, O(n²) query, unpaginated Render.",
	"fastboard":  "slowboard with every finding fixed: avl.Tree, pager, guard, ownable.",
}

func (s *Server) demos() []demo {
	if s.cfg.Web {
		var out []demo
		for _, d := range s.cfg.WebDemos {
			out = append(out, demo{Name: d.Name, PkgPath: d.PkgPath, Summary: d.Summary, Bench: d.Bench})
		}
		return out
	}
	if s.cfg.Workspace == "" {
		return nil
	}
	dirs, _ := filepath.Glob(filepath.Join(s.cfg.Workspace, "demo", "r", "*"))
	benches, _ := filepath.Glob(filepath.Join(s.cfg.Workspace, "demo", "bench", "*.json"))
	// A bench config written for slowboard also fits fastboard (same API).
	benchFor := func(name string) string {
		for _, b := range benches {
			if strings.TrimSuffix(filepath.Base(b), ".json") == name {
				return b
			}
		}
		if name == "fastboard" {
			for _, b := range benches {
				if strings.HasSuffix(b, "slowboard.json") {
					return b
				}
			}
		}
		return ""
	}
	var out []demo
	for _, d := range dirs {
		pkg, err := source.LoadDir(d)
		if err != nil {
			continue
		}
		name := filepath.Base(d)
		dm := demo{Name: name, Dir: d, PkgPath: pkg.PkgPath, Summary: demoBlurb[name]}
		if b := benchFor(name); b != "" {
			if raw, err := os.ReadFile(b); err == nil {
				var m map[string]any
				if json.Unmarshal(raw, &m) == nil {
					delete(m, "dir")
					m["pkgpath"] = pkg.PkgPath
					pretty, _ := json.MarshalIndent(m, "", "  ")
					dm.Bench = string(pretty)
				}
			}
		}
		out = append(out, dm)
	}
	order := map[string]int{"leakyvault": 0, "slowboard": 1, "fastboard": 2}
	sort.SliceStable(out, func(i, j int) bool {
		oi, ok1 := order[out[i].Name]
		oj, ok2 := order[out[j].Name]
		if !ok1 {
			oi = 99
		}
		if !ok2 {
			oj = 99
		}
		return oi < oj
	})
	return out
}

func (s *Server) handleDemos(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.demos())
}

// ---------------------------------------------------------------- audit

type fileIn struct {
	Name string `json:"name"`
	Body string `json:"body"`
}

type auditReq struct {
	Source  string   `json:"source"` // files | path | demo
	Files   []fileIn `json:"files"`
	PkgPath string   `json:"pkgpath"`
	Path    string   `json:"path"`
	Remote  string   `json:"remote"`
	Demo    string   `json:"demo"`
	Bench   string   `json:"bench"` // bench config JSON; empty = static only
	Gas     string   `json:"gas"`   // offline (default) | none
}

var (
	fileNameRe = regexp.MustCompile(`^[A-Za-z0-9_\-]+\.gno$`)
	pkgPathRe  = regexp.MustCompile(`^gno\.land/[rp]/[a-z0-9_]+(/[a-z0-9_]+)*$`)
	pkgNameRe  = regexp.MustCompile(`(?m)^package\s+([a-z_][a-z0-9_]*)`)
)

// stage writes uploaded files to a fresh package directory.
// collect validates an upload and returns it as a package (in memory).
func collect(req auditReq) (*source.Package, error) {
	if len(req.Files) == 0 {
		return nil, errors.New("no files")
	}
	if len(req.Files) > 40 {
		return nil, errors.New("at most 40 files")
	}
	pkgPath := strings.TrimSpace(req.PkgPath)
	p := &source.Package{HasGnomod: true}
	total, gnoFiles, pkgName := 0, 0, ""
	for _, f := range req.Files {
		name := filepath.Base(f.Name)
		total += len(f.Body)
		if total > 2<<20 {
			return nil, errors.New("upload larger than 2 MB")
		}
		switch {
		case name == "gnomod.toml":
			if pkgPath == "" {
				pkgPath = source.ModulePath(f.Body)
			}
		case strings.EqualFold(name, "README.md"):
			p.HasReadme = true
		case fileNameRe.MatchString(name):
			gnoFiles++
			if pkgName == "" && !source.IsTest(name) {
				if m := pkgNameRe.FindStringSubmatch(f.Body); m != nil {
					pkgName = m[1]
				}
			}
			p.Files = append(p.Files, source.File{Name: name, Body: f.Body})
		}
	}
	if gnoFiles == 0 {
		return nil, errors.New("no .gno files in the upload")
	}
	if pkgPath == "" {
		if pkgName == "" {
			pkgName = "upload"
		}
		pkgPath = "gno.land/r/demo/" + pkgName
	}
	if !pkgPathRe.MatchString(pkgPath) {
		return nil, fmt.Errorf("invalid package path %q (want gno.land/r/<ns>/<name>)", pkgPath)
	}
	p.PkgPath = pkgPath
	sort.Slice(p.Files, func(i, j int) bool { return p.Files[i].Name < p.Files[j].Name })
	return p, nil
}

// stage writes an upload to a temporary package directory (gas needs one).
func (s *Server) stage(req auditReq) (string, error) {
	p, err := collect(req)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(s.tmp, newID())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for _, f := range req.Files {
		name := filepath.Base(f.Name)
		if strings.EqualFold(name, "README.md") || fileNameRe.MatchString(name) {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(f.Body), 0o644); err != nil {
				return "", err
			}
		}
	}
	mod := fmt.Sprintf("module = %q\ngno = \"0.9\"\n", p.PkgPath)
	return dir, os.WriteFile(filepath.Join(dir, "gnomod.toml"), []byte(mod), 0o644)
}

// load returns the package a request names. The browser build keeps
// uploads and demos in memory.
func (s *Server) load(req auditReq) (*source.Package, string, error) {
	if s.cfg.Web {
		switch req.Source {
		case "files":
			p, err := collect(req)
			return p, "", err
		case "demo":
			if d := s.webDemo(req.Demo); d != nil {
				return d.pkg(), "", nil
			}
			return nil, "", fmt.Errorf("unknown demo %q", req.Demo)
		}
	}
	target, remote, err := s.target(req)
	if err != nil {
		return nil, "", err
	}
	p, err := audit.Load(target, remote)
	if err != nil {
		return nil, "", humanize(err, target)
	}
	return p, remote, nil
}

func (s *Server) webDemo(name string) *WebDemo {
	for i := range s.cfg.WebDemos {
		if s.cfg.WebDemos[i].Name == name {
			return &s.cfg.WebDemos[i]
		}
	}
	return nil
}

// sameBench reports two bench configs that measure the same thing.
func sameBench(a, b string) bool {
	norm := func(s string) string {
		var m map[string]any
		if json.Unmarshal([]byte(s), &m) != nil {
			return s
		}
		delete(m, "dir")
		out, _ := json.Marshal(m)
		return string(out)
	}
	return norm(a) == norm(b)
}

func (s *Server) target(req auditReq) (string, string, error) {
	switch req.Source {
	case "files":
		dir, err := s.stage(req)
		return dir, "", err
	case "path":
		p := strings.TrimSpace(req.Path)
		if !strings.HasPrefix(p, "gno.land/") {
			return "", "", errors.New("package path must start with gno.land/")
		}
		return p, req.Remote, nil
	case "demo":
		for _, d := range s.demos() {
			if d.Name == req.Demo {
				return d.Dir, "", nil
			}
		}
		return "", "", fmt.Errorf("unknown demo %q", req.Demo)
	}
	return "", "", errors.New("source must be files, path or demo")
}

type auditResp struct {
	ID       string         `json:"id"`
	Report   *report.Report `json:"report"`
	Markdown string         `json:"markdown"`
	Files    []fileIn       `json:"files"`
	Took     string         `json:"took"`
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	var req auditReq
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	if s.cfg.Web {
		s.webAudit(w, req)
		return
	}
	target, remote, err := s.target(req)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	start := time.Now()
	o := audit.Options{Target: target, Remote: remote, Workspace: s.cfg.Workspace}
	if strings.TrimSpace(req.Bench) != "" && req.Gas != "none" {
		if source.IsPkgPath(target) {
			fail(w, http.StatusBadRequest, errors.New("gas is measured on source you upload or a demo; deployed realms get the static audit"))
			return
		}
		cfgPath, err := s.writeBench(req.Bench)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		defer os.Remove(cfgPath)
		o.Config, o.GasMode = cfgPath, "offline"
		s.mu.Lock()
		defer s.mu.Unlock()
	}
	rep, err := audit.Run(o)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, humanize(err, target))
		return
	}
	pkg, _ := audit.Load(target, remote)
	resp := auditResp{Report: rep, Markdown: rep.Markdown(), Took: time.Since(start).Round(10 * time.Millisecond).String()}
	if pkg != nil {
		for _, f := range pkg.Sources() {
			resp.Files = append(resp.Files, fileIn{Name: f.Name, Body: f.Body})
		}
	}
	resp.ID = s.remember(pkg, rep)
	writeJSON(w, http.StatusOK, resp)
}

// webAudit is handleAudit for the browser build: the static rules run here;
// a demo audited with its own bench config gets the gas measured when the
// site was built (gno test is deterministic, so the numbers are the ones a
// local run prints).
func (s *Server) webAudit(w http.ResponseWriter, req auditReq) {
	start := time.Now()
	pkg, remote, err := s.load(req)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, err)
		return
	}
	wantGas := strings.TrimSpace(req.Bench) != "" && req.Gas != "none"
	var rep *report.Report
	if d := s.webDemo(req.Demo); req.Source == "demo" && d != nil && d.Report != nil && wantGas && sameBench(req.Bench, d.Bench) {
		cp := *d.Report
		cp.Notes = append(append([]string{}, cp.Notes...),
			"Gas measured with gno test when this site was built; run `assayer audit` locally to reproduce it.")
		rep = &cp
	} else {
		rep, err = audit.Run(audit.Options{Package: pkg, Remote: remote, NoLint: true, GasMode: "none"})
		if err != nil {
			fail(w, http.StatusUnprocessableEntity, err)
			return
		}
		if wantGas {
			rep.Notes = append(rep.Notes, "In the browser Assayer runs the static rules; gas is measured by the local app (make serve), which runs gno test.")
		}
	}
	resp := auditResp{Report: rep, Markdown: rep.Markdown(), Took: time.Since(start).Round(10 * time.Millisecond).String()}
	for _, f := range pkg.Sources() {
		resp.Files = append(resp.Files, fileIn{Name: f.Name, Body: f.Body})
	}
	resp.ID = s.remember(pkg, rep)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) writeBench(text string) (string, error) {
	var probe map[string]any
	if err := json.Unmarshal([]byte(text), &probe); err != nil {
		return "", fmt.Errorf("bench config is not valid JSON: %w", err)
	}
	delete(probe, "dir") // never let the browser point at server paths
	b, _ := json.Marshal(probe)
	f, err := os.CreateTemp(s.tmp, "bench-*.json")
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.Write(b); err != nil {
		return "", err
	}
	if _, err := gas.Load(f.Name()); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// handleSuggest proposes a bench config for uploaded files or a demo.
func (s *Server) handleSuggest(w http.ResponseWriter, r *http.Request) {
	var req auditReq
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	pkg, _, err := s.load(req)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, err)
		return
	}
	t, err := gas.NewTarget(pkg.PkgPath, pkg)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, err)
		return
	}
	type fn struct {
		Name     string   `json:"name"`
		Crossing bool     `json:"crossing"`
		Params   []string `json:"params"`
	}
	funcs := []fn{}
	for _, name := range t.Order {
		sg := t.Sigs[name]
		params := sg.Params
		if params == nil {
			params = []string{}
		}
		funcs = append(funcs, fn{name, sg.Crossing, params})
	}
	c := gas.Suggest(t)
	bench := ""
	if c.Setup.Func != "" {
		b, _ := json.MarshalIndent(c, "", "  ")
		bench = string(b)
	}
	writeJSON(w, http.StatusOK, map[string]any{"bench": bench, "funcs": funcs, "pkgpath": pkg.PkgPath})
}

// handleSource returns the files of a deployed package (for the board view).
func (s *Server) handleSource(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	remote := r.URL.Query().Get("remote")
	if !strings.HasPrefix(path, "gno.land/") {
		fail(w, http.StatusBadRequest, errors.New("path must start with gno.land/"))
		return
	}
	pkg, err := audit.Load(path, remote)
	if err != nil {
		fail(w, http.StatusNotFound, err)
		return
	}
	var files []fileIn
	for _, f := range pkg.Sources() {
		files = append(files, fileIn{Name: f.Name, Body: f.Body})
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": files, "sourceHash": pkg.SourceHash()})
}

// ---------------------------------------------------------------- review, diff

func (s *Server) handleReview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	e := s.lookup(req.ID)
	if e == nil {
		fail(w, http.StatusNotFound, errors.New("audit expired: run it again"))
		return
	}
	if ai.Provider() == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ai": false, "markdown": ai.Offline(e.report)})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	rv, err := ai.Run(ctx, e.report, e.pkg)
	if err != nil {
		fail(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ai": true, "review": rv, "markdown": rv.Markdown(e.report)})
}

func (s *Server) handleDiff(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Old    *report.Report `json:"old"`
		New    *report.Report `json:"new"`
		MaxPct float64        `json:"maxPct"`
	}
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	if req.Old == nil || req.New == nil {
		fail(w, http.StatusBadRequest, errors.New("need old and new reports"))
		return
	}
	if req.MaxPct == 0 {
		req.MaxPct = 10
	}
	d := report.Compare(req.Old, req.New, req.MaxPct)
	writeJSON(w, http.StatusOK, map[string]any{
		"funcs": d.Funcs, "newFindings": d.NewFindings, "goneFindings": d.GoneFindings,
		"regressions": d.Regressions, "markdown": d.Markdown(),
	})
}

// ---------------------------------------------------------------- submit

type submitReq struct {
	Report  *report.Report `json:"report"`
	Network string         `json:"network"`
}

func (s *Server) network(id string) (Network, bool) {
	for _, n := range s.cfg.Networks {
		if n.ID == id {
			return n, true
		}
	}
	return Network{}, false
}

func submitArgs(rep *report.Report) ([]string, string, error) {
	if rep == nil || !strings.HasPrefix(rep.PkgPath, "gno.land/") {
		return nil, "", errors.New("report has no gno.land package path")
	}
	if len(rep.SourceHash) != 64 {
		return nil, "", errors.New("report has no source hash")
	}
	scores, funcs, findings, warn := rep.SubmitArgs()
	return []string{rep.PkgPath, rep.SourceHash, rep.ToolString(), scores, funcs, findings, rep.WorkloadString()}, warn, nil
}

// handleSubmitArgs returns the MsgCall the wallet should sign.
func (s *Server) handleSubmitArgs(w http.ResponseWriter, r *http.Request) {
	var req submitReq
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	n, ok := s.network(req.Network)
	if !ok || n.Board == "" {
		fail(w, http.StatusBadRequest, errors.New("this network has no board configured"))
		return
	}
	args, warn, err := submitArgs(req.Report)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	k := chain.Gnokey{Key: "<your-key>", Remote: n.RPC, ChainID: n.ChainID}
	cmd := chain.ShellQuote("gnokey", k.CallArgs(n.Board, "Submit", args, chain.TxOpts{GasWanted: 80_000_000, GasFee: "1000000ugnot"}))
	writeJSON(w, http.StatusOK, map[string]any{"pkg_path": n.Board, "func": "Submit", "args": args, "warning": warn, "gnokey": cmd})
}

// handleSubmitDev submits with the server's dev key (local gnodev only).
func (s *Server) handleSubmitDev(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Web {
		fail(w, http.StatusBadRequest, errLocalOnly)
		return
	}
	if s.cfg.DevKey.Key == "" {
		fail(w, http.StatusForbidden, errors.New("server started without -dev-key"))
		return
	}
	var req submitReq
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	n, ok := s.network(req.Network)
	if !ok || n.ID != "local" {
		fail(w, http.StatusForbidden, errors.New("the dev key only submits to the local network"))
		return
	}
	args, _, err := submitArgs(req.Report)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	k := s.cfg.DevKey
	k.Remote, k.ChainID = n.RPC, n.ChainID
	res, out, err := k.Call(n.Board, "Submit", args, chain.TxOpts{GasWanted: 80_000_000, GasFee: "10000000ugnot"})
	if err != nil {
		msg := err.Error()
		if strings.Contains(out, "already submitted") {
			msg = "this exact source was already submitted by this key"
		}
		fail(w, http.StatusBadGateway, errors.New(msg))
		return
	}
	id := strings.TrimSuffix(strings.TrimSpace(res.Data), " int")
	writeJSON(w, http.StatusOK, map[string]any{"gasUsed": res.GasUsed, "storage": res.StorageDelta, "id": id, "hash": res.Hash, "height": res.Height})
}

// handleFundDev sends local GNOT from the dev key to the user's wallet, so an
// Adena account can pay gas on gnodev. Local network only.
func (s *Server) handleFundDev(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Web {
		fail(w, http.StatusBadRequest, errLocalOnly)
		return
	}
	if s.cfg.DevKey.Key == "" {
		fail(w, http.StatusForbidden, errors.New("server started without -dev-key"))
		return
	}
	var req struct {
		Address string `json:"address"`
		Network string `json:"network"`
	}
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	n, ok := s.network(req.Network)
	if !ok || n.ID != "local" {
		fail(w, http.StatusForbidden, errors.New("funding is for the local network only; use the faucet on testnet"))
		return
	}
	if !addrRe.MatchString(req.Address) {
		fail(w, http.StatusBadRequest, errors.New("not a g1 address"))
		return
	}
	k := s.cfg.DevKey
	k.Remote, k.ChainID = n.RPC, n.ChainID
	res, out, err := k.Send(req.Address, "10000000000ugnot", chain.TxOpts{GasWanted: 2_000_000, GasFee: "1000000ugnot"})
	if err != nil {
		fail(w, http.StatusBadGateway, fmt.Errorf("%v %s", err, strings.TrimSpace(out)))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sent": "10000 GNOT", "hash": res.Hash, "height": res.Height})
}

var addrRe = regexp.MustCompile(`^g1[02-9ac-hj-np-z]{38}$`)

// humanize turns loader and chain errors into a sentence a user can act on.
func humanize(err error, target string) error {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "is not available") || strings.Contains(msg, "package not found") ||
		strings.Contains(msg, "no .gno files on chain"):
		return fmt.Errorf("No package at %s on this network. Check the path, or switch network.", target)
	case strings.Contains(msg, "connection refused") || strings.Contains(msg, "no such host") || strings.Contains(msg, "timeout"):
		return errors.New("The network's RPC did not answer. Check that the node is running, or switch network.")
	case strings.HasPrefix(msg, "parse "):
		return fmt.Errorf("The code does not parse: %s", strings.TrimPrefix(msg, "parse "))
	}
	return err
}

type verifyReq struct {
	Network string `json:"network"`
	ID      int    `json:"id"`
}

// handleVerify re-runs a board report on this machine (fetch the deployed
// code, check its hash, repeat the audit with the published workload) and
// returns the comparison plus the Confirm call when the result is identical.
func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Web {
		fail(w, http.StatusBadRequest, errLocalOnly)
		return
	}
	var req verifyReq
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	n, ok := s.network(req.Network)
	if !ok || n.Board == "" {
		fail(w, http.StatusBadRequest, errors.New("this network has no board configured"))
		return
	}
	if req.ID <= 0 {
		fail(w, http.StatusBadRequest, errors.New("bad report id"))
		return
	}
	if !s.mu.TryLock() {
		fail(w, http.StatusTooManyRequests, errors.New("another measurement is running on this server; try again in a minute"))
		return
	}
	defer s.mu.Unlock()
	res, err := verify.Run(verify.Options{Remote: n.RPC, Board: n.Board, ID: req.ID})
	out := map[string]any{"result": res}
	if err != nil {
		out["problem"] = humanize(err, n.Name).Error()
	}
	if res != nil && res.Reproduced {
		k := chain.Gnokey{Key: "<your-key>", Remote: n.RPC, ChainID: n.ChainID}
		out["confirm"] = map[string]any{"pkg_path": n.Board, "func": "Confirm", "args": res.ConfirmArgs,
			"gnokey": chain.ShellQuote("gnokey", k.CallArgs(n.Board, "Confirm", res.ConfirmArgs, chain.TxOpts{GasWanted: 20_000_000, GasFee: "1000000ugnot"}))}
	}
	writeJSON(w, http.StatusOK, out)
}

// BuildWebDemos audits every demo of the workspace with its bench config and
// gno test, for the browser build (see cmd/assayer-web).
func BuildWebDemos(workspace string, log func(format string, args ...any)) ([]WebDemo, error) {
	s := &Server{cfg: Config{Workspace: workspace}}
	var out []WebDemo
	for _, d := range s.demos() {
		pkg, err := source.LoadDir(d.Dir)
		if err != nil {
			return nil, err
		}
		o := audit.Options{Target: d.Dir, Workspace: workspace, NoLint: true, Log: log}
		var tmp string
		if d.Bench != "" {
			f, err := os.CreateTemp("", "bench-*.json")
			if err != nil {
				return nil, err
			}
			f.WriteString(d.Bench)
			f.Close()
			tmp = f.Name()
			o.Config, o.GasMode = tmp, "offline"
		}
		rep, err := audit.Run(o)
		if tmp != "" {
			os.Remove(tmp)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", d.Name, err)
		}
		rep.Target = pkg.PkgPath // not the build machine's directory
		wd := WebDemo{Name: d.Name, PkgPath: pkg.PkgPath, Summary: d.Summary, Bench: d.Bench, Readme: pkg.HasReadme, Report: rep}
		for _, f := range pkg.Files {
			wd.Files = append(wd.Files, fileIn{Name: f.Name, Body: f.Body})
		}
		out = append(out, wd)
	}
	return out, nil
}
