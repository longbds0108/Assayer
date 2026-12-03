// Package audit runs the whole pipeline: load the source, static rules,
// gas measurement, cross-check, score. The CLI and the MCP server share it.
package audit

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"assayer/internal/chain"
	"assayer/internal/gas"
	"assayer/internal/report"
	"assayer/internal/rules"
	"assayer/internal/score"
	"assayer/internal/source"
)

// Options of one audit.
type Options struct {
	Target string // directory or gno.land/... path
	Remote string // RPC for remote targets (default Onyx)
	Config string // bench config; empty skips gas measurement
	// Workload is a published workload (report.json or the board) used
	// instead of Config, to re-run a report exactly.
	Workload []byte
	GasMode  string // offline (default) | chain | none
	NoLint   bool
	Gnokey   chain.Gnokey // chain mode
	Log      func(format string, args ...any)
	Runner   gas.Runner // overrides the runner (tests)
	// Workspace is an extra gno workspace for resolving local imports of
	// packages that live outside one (uploads to `assayer serve`).
	Workspace string
	// Package, when set, is audited instead of loading Target (the browser
	// build has no file system).
	Package *source.Package
}

// Load resolves a target to a package.
func Load(target, remote string) (*source.Package, error) {
	if target == "" {
		return nil, errors.New("no target: give a directory or a gno.land/... package path")
	}
	if source.IsPkgPath(target) {
		if remote == "" {
			remote = chain.OnyxRPC
		}
		return source.Fetch(chain.NewClient(remote), remote, target)
	}
	return source.LoadDir(target)
}

// Run audits one package and returns the report.
func Run(o Options) (*report.Report, error) {
	pkg := o.Package
	if pkg == nil {
		var err error
		if pkg, err = Load(o.Target, o.Remote); err != nil {
			return nil, err
		}
	}
	findings, err := rules.Analyze(pkg)
	if err != nil {
		return nil, err
	}
	r := &report.Report{
		Tool: report.ToolID(), Generated: time.Now().UTC().Format(time.RFC3339),
		Target: pkg.Target(), PkgPath: pkg.PkgPath, Remote: pkg.Remote, SourceHash: pkg.SourceHash(),
	}
	for _, f := range pkg.Sources() {
		r.Files = append(r.Files, f.Name)
	}
	if !o.NoLint {
		lint, note := rules.Lint(pkg)
		findings = append(findings, lint...)
		if note != "" {
			r.Notes = append(r.Notes, note)
		}
	}

	if (o.Config != "" || len(o.Workload) > 0) && o.GasMode != "none" {
		results, info, err := Measure(o, pkg)
		if err != nil {
			r.Notes = append(r.Notes, "gas measurement failed: "+err.Error())
		} else {
			r.Funcs, r.Gas = results, info
			r.Workload = info.Workload
			CrossCheck(findings, results)
		}
	}
	rules.Sort(findings)
	r.Findings = findings
	r.Scores, r.Deductions = score.Compute(findings, r.Funcs)
	r.SetConfidence()
	env := report.CurrentEnv(r.Gas != nil && r.Gas.Mode == "offline")
	r.Env = &env
	r.Tool = env.Tool()
	return r, nil
}

// Measure runs the gas benchmark of a package with the options' config.
func Measure(o Options, pkg *source.Package) ([]gas.Result, *report.GasInfo, error) {
	var cfg *gas.Config
	var err error
	if len(o.Workload) > 0 {
		pp := ""
		if pkg != nil {
			pp = pkg.PkgPath
		}
		cfg, err = gas.FromWorkload(pp, o.Workload)
	} else {
		cfg, err = gas.Load(o.Config)
	}
	if err != nil {
		return nil, nil, err
	}
	pkgPath := cfg.PkgPath
	if pkg != nil && pkg.PkgPath != "" {
		pkgPath = pkg.PkgPath
	}
	mode := o.GasMode
	if mode == "" {
		mode = "offline"
	}
	runner := o.Runner
	if runner == nil {
		switch mode {
		case "offline":
			r := gas.GnoTestRunner{Log: o.Log}
			if o.Workspace != "" {
				r.ExtraRoots = []string{o.Workspace}
			}
			runner = r
		case "chain":
			k := o.Gnokey
			if k.Key == "" {
				k.Key = cfg.Key
			}
			if k.Remote == "" {
				k.Remote = cfg.Remote
			}
			if k.ChainID == "" {
				k.ChainID = cfg.ChainID
			}
			c := chain.NewClient(k.Remote)
			if p, err := c.GasPrice(); err == nil && p > 0 {
				cfg.UgnotPerGas = p
			}
			if p, err := c.StoragePrice(); err == nil && p > 0 {
				cfg.StoragePrice = p
			}
			if pkg == nil {
				if fetched, err := source.Fetch(c, k.Remote, pkgPath); err == nil {
					pkg = fetched
				}
			}
			runner = gas.GnokeyRunner{Key: k, Log: o.Log}
		default:
			return nil, nil, fmt.Errorf("unknown gas mode %q (offline | chain)", mode)
		}
	}
	t, err := gas.NewTarget(pkgPath, pkg)
	if err != nil {
		return nil, nil, err
	}
	series, err := runner.Run(cfg, t)
	if err != nil {
		return nil, nil, err
	}
	info := &report.GasInfo{Mode: mode, Sizes: cfg.Sizes, ProjectTo: cfg.ProjectTo, MaxTxGas: cfg.MaxTxGas,
		UgnotPerGas: cfg.UgnotPerGas, StoragePrice: cfg.StoragePrice, Workload: cfg.Workload()}
	if mode == "chain" {
		info.Remote = cfg.Remote
	}
	return gas.Analyze(cfg, series), info, nil
}

// costRules are the static findings that a measurement can confirm.
var costRules = map[string]bool{"AS-T01": true, "AS-T03": true, "AS-G01": true, "AS-G02": true, "AS-G04": true}

// CrossCheck sets each cost finding's verdict from the measured classes: a
// related function measured O(n) or worse confirms it; related functions
// that were all measured flat mark it a possible false positive.
func CrossCheck(findings []rules.Finding, results []gas.Result) {
	byName := map[string][]gas.Result{}
	for _, r := range results {
		if r.Err != "" {
			continue
		}
		key := r.Name
		if strings.HasPrefix(key, "Render:") {
			key = "Render:"
		}
		byName[key] = append(byName[key], r)
	}
	for i := range findings {
		f := &findings[i]
		if !costRules[f.Rule] || len(f.Related) == 0 {
			continue
		}
		measured, flat := 0, 0
		var growing []string
		for _, name := range f.Related {
			for _, r := range byName[name] {
				measured++
				switch r.Class {
				case gas.ON, gas.ONLogN, gas.ON2:
					growing = append(growing, r.Name+" "+r.Class)
				default:
					flat++
				}
			}
		}
		switch {
		case len(growing) > 0:
			f.Verdict = "confirmed: measured " + strings.Join(growing, ", ")
		case measured > 0 && flat == measured:
			f.Verdict = "possible false positive: measured flat in this bench"
		}
	}
}
