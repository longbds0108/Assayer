// Command assayer analyzes Gno realms before deploy: logic bugs, state
// layout, measured gas cost, with an optional AI review and an on-chain
// report board.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"assayer/internal/ai"
	"assayer/internal/audit"
	"assayer/internal/chain"
	"assayer/internal/gas"
	"assayer/internal/mcp"
	"assayer/internal/report"
	"assayer/internal/rules"
	"assayer/internal/score"
	"assayer/internal/server"
	"assayer/internal/source"
	"assayer/internal/verify"
)

const usage = `assayer: test your Gno realm before you deploy it.

Usage:
  assayer audit <dir | gno.land/r/...> [-gas offline|chain|none] [-config bench.json] [-out dir]
  assayer lint <dir | gno.land/r/...> [-fail-on high]
  assayer gas -config bench.json [-mode offline|chain] [-dir pkgdir]
  assayer explain [RULE]
  assayer init <dir> [-o bench.json]   (a starter bench config from the realm's exported functions)
  assayer review report.json [-out dir]
  assayer diff old.json new.json [-max 10]
  assayer submit report.json [-exec] [-board path] [-key k] [-remote r] [-chainid c]
  assayer watch [-since height] [-max 10] [-submit] [-out dir]
  assayer verify <report-id> [-board path] [-dir src] [-confirm [-exec -key k]]
  assayer attest <report-id> [-dir src] [-addr g1…] [-exec -key k]   (commit-reveal board: sealed attestation)
  assayer reveal <report-id> report.json [-exec -key k]              (commit-reveal board: publish your result)
  assayer open <report-id> [-exec -key k]                            (commit-reveal board: count your attestation)
  assayer fetch <gno.land/r/...> <dir>   (the package and its on-chain imports, byte for byte)
  assayer mcp
  assayer serve [-addr 127.0.0.1:8080] [-dev-key test1] [-testnet-board path]
  assayer version

Remote packages are fetched from Onyx (` + chain.OnyxRPC + `) unless -remote is set.
AI review: set ANTHROPIC_API_KEY (Claude) or GROQ_API_KEY (free tier). Scores never depend on it.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	var err error
	code := 0
	switch cmd {
	case "audit":
		err = cmdAudit(args)
	case "lint":
		code, err = cmdLint(args)
	case "gas":
		err = cmdGas(args)
	case "explain":
		err = cmdExplain(args)
	case "init":
		err = cmdInit(args)
	case "review":
		err = cmdReview(args)
	case "diff":
		code, err = cmdDiff(args)
	case "submit":
		err = cmdSubmit(args)
	case "watch":
		err = cmdWatch(args)
	case "fetch":
		err = cmdFetch(args)
	case "verify":
		code, err = cmdVerify(args)
	case "attest":
		err = cmdAttest(args)
	case "reveal":
		err = cmdReveal(args)
	case "open":
		err = cmdOpen(args)
	case "mcp":
		err = mcp.Serve(os.Stdin, os.Stdout)
	case "serve":
		err = cmdServe(args)
	case "web-demos": // build step of the browser version (make web)
		err = cmdWebDemos(args)
	case "version", "-v", "--version":
		fmt.Println(report.ToolID())
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", cmd, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "assayer:", err)
		os.Exit(1)
	}
	os.Exit(code)
}

// parse lets flags and positional arguments come in any order.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func logf(format string, a ...any) { fmt.Fprintf(os.Stderr, "  · "+format+"\n", a...) }

func keyFlags(fs *flag.FlagSet) *chain.Gnokey {
	k := &chain.Gnokey{}
	fs.StringVar(&k.Key, "key", envOr("ASSAYER_KEY", ""), "gnokey key name or address")
	fs.StringVar(&k.Remote, "remote", envOr("ASSAYER_REMOTE", ""), "RPC endpoint")
	fs.StringVar(&k.ChainID, "chainid", envOr("ASSAYER_CHAINID", ""), "chain id")
	fs.StringVar(&k.Home, "home", os.Getenv("ASSAYER_GNOKEY_HOME"), "gnokey home (keybase dir)")
	k.Password = os.Getenv("ASSAYER_KEY_PASSWORD")
	setNet := func(v string) error {
		rpc, id, ok := chain.NetEndpoints(v)
		if !ok {
			return fmt.Errorf("unknown network %q: use mainnet or onyx", v)
		}
		k.Remote, k.ChainID = rpc, id
		return nil
	}
	if n := os.Getenv("ASSAYER_NET"); n != "" && k.Remote == "" {
		if err := setNet(n); err != nil {
			fmt.Fprintln(os.Stderr, "ASSAYER_NET:", err)
		}
	}
	fs.Func("net", "network: mainnet | onyx (sets -remote and -chainid; also ASSAYER_NET)", setNet)
	return k
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// ---------------------------------------------------------------- audit

func cmdAudit(args []string) error {
	fs := flag.NewFlagSet("audit", flag.ExitOnError)
	gasMode := fs.String("gas", "", "gas measurement: offline | chain | none (default offline when -config is set)")
	cfg := fs.String("config", "", "bench config JSON")
	out := fs.String("out", ".", "directory for report.md and report.json")
	noLint := fs.Bool("no-lint", false, "skip `gno lint`")
	quiet := fs.Bool("q", false, "print only the summary line")
	k := keyFlags(fs)
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("usage: assayer audit <dir | gno.land/r/...> [flags]")
	}
	o := audit.Options{Target: pos[0], Remote: k.Remote, Config: *cfg, GasMode: *gasMode, NoLint: *noLint, Gnokey: *k, Log: logf}
	if *cfg != "" && *gasMode != "none" {
		mode := *gasMode
		if mode == "" {
			mode = "offline"
		}
		fmt.Fprintf(os.Stderr, "measuring gas (%s)…\n", mode)
	}
	r, err := audit.Run(o)
	if err != nil {
		return err
	}
	if err := writeReport(r, *out, "report"); err != nil {
		return err
	}
	printReport(r, *quiet)
	fmt.Printf("\nwrote %s and %s\n", filepath.Join(*out, "report.md"), filepath.Join(*out, "report.json"))
	return nil
}

func writeReport(r *report.Report, dir, base string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, base+".json"), r.JSON(), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, base+".md"), []byte(r.Markdown()), 0o644)
}

func printReport(r *report.Report, quiet bool) {
	name := r.PkgPath
	if name == "" {
		name = r.Target
	}
	fmt.Printf("%s  %s\n", name, r.Summary())
	if quiet {
		return
	}
	s := r.Scores
	fmt.Printf("  security %s %d · state %s %d · cost %s %d · quality %s %d\n",
		score.Mark(s.Security), s.Security, score.Mark(s.State), s.State, score.Mark(s.Cost), s.Cost, score.Mark(s.Quality), s.Quality)
	if len(r.Funcs) > 0 {
		fmt.Println("\nMeasured gas (authoritative: run with gno test, identical to the unit on a re-run)")
		fmt.Printf("  %-14s %-6s %-11s %-14s %-12s %s\n", "function", "kind", "complexity", "gas @ n", "per item", "forecast")
		for _, f := range r.Funcs {
			if f.Err != "" {
				fmt.Printf("  %-14s %-6s %-11s %s\n", f.Name, f.Kind(), "?", f.Err)
				continue
			}
			fc := "no limit risk"
			if f.BreaksAtN > 0 {
				fc = "breaks at ~" + gas.Group(f.BreaksAtN) + " items"
				if f.Exceeds() {
					fc += " ⚠"
				}
			}
			fmt.Printf("  %-14s %-6s %-11s %-14s %-12s %s\n", f.Name, f.Kind(), f.Class,
				fmt.Sprintf("%s @ %d", gas.Human(f.GasAtMaxN), f.MaxN), gas.Human(f.GasPerItem), fc)
		}
		for _, f := range r.Funcs {
			if f.Err == "" && f.BreaksAtN > 0 && f.Crossing {
				fmt.Printf("\n  → %s\n", f.Sentence())
			}
		}
	}
	fmt.Println("\nAdvisory findings (static rules; they read the code and can be wrong)")
	printFindings(r.Findings)
	for _, n := range r.Notes {
		fmt.Printf("\n  note: %s\n", n)
	}
}

func printFindings(fs []rules.Finding) {
	if len(fs) == 0 {
		fmt.Println("  no findings")
		return
	}
	icon := map[string]string{rules.Critical: "🔴", rules.High: "🟠", rules.Medium: "🟡", rules.Low: "🔵", rules.Info: "⚪"}
	for _, f := range fs {
		fmt.Printf("  %s %-7s %-8s %-8s %-18s %s\n", icon[f.Severity], f.Rule, f.Severity, "["+report.ConfidenceOf(f.Rule).Short()+"]", f.Loc(), f.Message)
		if f.Code != "" {
			fmt.Printf("      │ %s\n", f.Code)
		}
		if f.Verdict != "" {
			fmt.Printf("      └ %s\n", f.Verdict)
		} else if f.Note != "" {
			fmt.Printf("      └ %s\n", f.Note)
		}
	}
	fmt.Println("  [high|medium|low|n/a]: confidence, how often the rule was right on a held-out sample of other builders' realms (docs/EVALUATION.md); [fact]: a check of fact")
}

// ---------------------------------------------------------------- lint

func cmdLint(args []string) (int, error) {
	fs := flag.NewFlagSet("lint", flag.ExitOnError)
	remote := fs.String("remote", "", "RPC for remote packages")
	failOn := fs.String("fail-on", "", "exit 1 if a finding is at least this severe (critical|high|medium|low)")
	asJSON := fs.Bool("json", false, "print findings as JSON")
	noLint := fs.Bool("no-lint", false, "skip `gno lint`")
	pos, err := parse(fs, args)
	if err != nil {
		return 0, err
	}
	if len(pos) != 1 {
		return 0, errors.New("usage: assayer lint <dir | gno.land/r/...>")
	}
	pkg, err := audit.Load(pos[0], *remote)
	if err != nil {
		return 0, err
	}
	fsnd, err := rules.Analyze(pkg)
	if err != nil {
		return 0, err
	}
	if !*noLint {
		l, _ := rules.Lint(pkg)
		fsnd = append(fsnd, l...)
		rules.Sort(fsnd)
	}
	if *asJSON {
		b, _ := json.MarshalIndent(fsnd, "", "  ")
		fmt.Println(string(b))
	} else {
		fmt.Printf("%s: %d findings\n", pkg.Target(), len(fsnd))
		printFindings(fsnd)
	}
	if *failOn != "" {
		for _, f := range fsnd {
			if rules.Rank(f.Severity) >= rules.Rank(*failOn) {
				return 1, nil
			}
		}
	}
	return 0, nil
}

// ---------------------------------------------------------------- gas

func cmdGas(args []string) error {
	fs := flag.NewFlagSet("gas", flag.ExitOnError)
	cfgPath := fs.String("config", "", "bench config JSON (required)")
	mode := fs.String("mode", "offline", "offline | chain")
	dir := fs.String("dir", "", "package directory (default: the config's dir)")
	asJSON := fs.Bool("json", false, "print results as JSON")
	check := fs.String("check", "", "comma-separated sizes beyond the config's to measure and compare with the forecast (offline), e.g. 800,1200")
	k := keyFlags(fs)
	if _, err := parse(fs, args); err != nil {
		return err
	}
	if *cfgPath == "" {
		return errors.New("usage: assayer gas -config bench.json [-mode offline|chain]")
	}
	cfg, err := gas.Load(*cfgPath)
	if err != nil {
		return err
	}
	pkgDir := *dir
	if pkgDir == "" {
		pkgDir = cfg.SourceDir()
	}
	var pkg *source.Package
	if pkgDir != "" {
		if pkg, err = source.LoadDir(pkgDir); err != nil {
			return err
		}
	} else if *mode == "offline" {
		return errors.New("offline mode needs the source: set \"dir\" in the config or pass -dir")
	}
	fmt.Fprintf(os.Stderr, "measuring gas (%s)…\n", *mode)
	results, info, err := audit.Measure(audit.Options{Config: *cfgPath, GasMode: *mode, Gnokey: *k, Log: logf}, pkg)
	if err != nil {
		return err
	}
	if *asJSON {
		b, _ := json.MarshalIndent(results, "", "  ")
		fmt.Println(string(b))
		return nil
	}
	r := &report.Report{Funcs: results, Gas: info}
	if pkg != nil {
		r.PkgPath = pkg.PkgPath
	}
	fmt.Print(r.Markdown())
	if *check == "" {
		return nil
	}
	var sizes []int
	for _, f := range strings.Split(*check, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(f))
		if err != nil || n <= 0 {
			return fmt.Errorf("-check: %q is not a size", f)
		}
		sizes = append(sizes, n)
	}
	if pkg == nil {
		return errors.New("-check needs the source (offline)")
	}
	t, err := gas.NewTarget(pkg.PkgPath, pkg)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "checking the forecast at %v…\n", sizes)
	checks, err := gas.CheckForecast(gas.GnoTestRunner{Log: logf, Timeout: 60 * time.Minute}, cfg, t, results, sizes)
	if err != nil {
		return err
	}
	fmt.Printf("\n## Forecast check\n\nFitted on sizes %v, then measured at %v with the same workload.\n\n", cfg.Sizes, sizes)
	fmt.Println("| Function | n | Forecast | Measured | Forecast error |\n|---|---|---|---|---|")
	for _, c := range checks {
		if c.Err != "" {
			fmt.Printf("| %s | | | | %s |\n", c.Name, c.Err)
			continue
		}
		fmt.Printf("| %s | %d | %s | %s | %+.1f%% |\n", c.Name, c.N, gas.Human(c.Predicted), gas.Human(c.Measured), c.ErrPct)
	}
	return nil
}

// ---------------------------------------------------------------- explain

func cmdExplain(args []string) error {
	if len(args) == 0 {
		fmt.Println("Rules (assayer explain <RULE> for the full card):")
		cat := ""
		for _, id := range rules.IDs() {
			r := rules.Catalog[id]
			if r.Category != cat {
				cat = r.Category
				fmt.Printf("\n%s\n", strings.ToUpper(cat))
			}
			fmt.Printf("  %-7s %-8s %s\n", r.ID, r.Severity, r.Title)
		}
		return nil
	}
	for _, id := range args {
		r, ok := rules.Lookup(id)
		if !ok {
			return fmt.Errorf("unknown rule %q (run `assayer explain` for the list)", id)
		}
		fmt.Println(r.Card())
	}
	return nil
}

// ---------------------------------------------------------------- review

func cmdReview(args []string) error {
	fs := flag.NewFlagSet("review", flag.ExitOnError)
	out := fs.String("out", "", "directory for review.md and review.json (default: next to the report)")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("usage: assayer review report.json")
	}
	r, err := report.Load(pos[0])
	if err != nil {
		return err
	}
	dir := *out
	if dir == "" {
		dir = filepath.Dir(pos[0])
	}
	if ai.Provider() == "" {
		md := ai.Offline(r)
		fmt.Print(md)
		return os.WriteFile(filepath.Join(dir, "review.md"), []byte(md), 0o644)
	}
	pkg, err := audit.Load(r.Target, r.Remote)
	if err != nil {
		fmt.Fprintln(os.Stderr, "warning: source not available, reviewing findings only:", err)
		pkg = nil
	}
	fmt.Fprintf(os.Stderr, "asking %s for a review (AI-generated, does not change the score)…\n", ai.Provider())
	rv, err := ai.Run(context.Background(), r, pkg)
	if err != nil {
		return err
	}
	md := rv.Markdown(r)
	fmt.Print(md)
	b, _ := json.MarshalIndent(rv, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "review.json"), append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "review.md"), []byte(md), 0o644)
}

// ---------------------------------------------------------------- diff

func cmdDiff(args []string) (int, error) {
	fs := flag.NewFlagSet("diff", flag.ExitOnError)
	maxPct := fs.Float64("max", 10, "allowed gas increase per function, in percent")
	pos, err := parse(fs, args)
	if err != nil {
		return 0, err
	}
	if len(pos) != 2 {
		return 0, errors.New("usage: assayer diff old.json new.json [-max 10]")
	}
	old, err := report.Load(pos[0])
	if err != nil {
		return 0, err
	}
	cur, err := report.Load(pos[1])
	if err != nil {
		return 0, err
	}
	d := report.Compare(old, cur, *maxPct)
	fmt.Print(d.Markdown())
	if len(d.Regressions) > 0 {
		return 1, nil
	}
	return 0, nil
}

// ---------------------------------------------------------------- submit

const defaultBoard = "gno.land/r/assayer/board"

// AssayerBoard is the Assayer board's path. It is the same on mainnet
// (gnoland-1) and on the Onyx testnet: the same address deployed both.
const AssayerBoard = "gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer2/board"

// TestnetBoard and MainnetBoard name the same board on each network.
const (
	TestnetBoard = AssayerBoard
	MainnetBoard = AssayerBoard
)

func submitOne(r *report.Report, board string, k chain.Gnokey, exec bool, gasWanted int64, gasFee, simulate string) error {
	if !strings.HasPrefix(r.PkgPath, "gno.land/") {
		return fmt.Errorf("report has no gno.land package path (%q); add a gnomod.toml", r.PkgPath)
	}
	scores, funcs, findings, warn := r.SubmitArgs()
	if warn != "" {
		fmt.Fprintln(os.Stderr, "warning:", warn)
	}
	callArgs := []string{r.PkgPath, r.SourceHash, r.ToolString(), scores, funcs, findings, r.WorkloadString()}
	opts := chain.TxOpts{GasWanted: gasWanted, GasFee: gasFee, Simulate: simulate}
	if !exec {
		show := k
		if show.Key == "" {
			show.Key = "<key>"
		}
		fmt.Println("# run this (or add -exec):")
		fmt.Println(chain.ShellQuote("gnokey", show.CallArgs(board, "Submit", callArgs, opts)))
		return nil
	}
	if k.Key == "" {
		return errors.New("-exec needs -key (or ASSAYER_KEY)")
	}
	res, out, err := k.Call(board, "Submit", callArgs, opts)
	if err != nil {
		return fmt.Errorf("%w\n%s", err, out)
	}
	verb := "submitted"
	if simulate == "only" {
		verb = "simulated (not broadcast)"
	}
	fmt.Printf("%s %s: gas used %d, storage %+d bytes, result %s\n", verb, r.PkgPath, res.GasUsed, res.StorageDelta, res.Data)
	fmt.Printf("view on gnoweb: %s:pkg/%s\n", strings.TrimPrefix(board, "gno.land"), r.PkgPath)
	return nil
}

type submitFlags struct {
	board     *string
	exec      *bool
	gasWanted *int64
	gasFee    *string
	simulate  *string
	key       *chain.Gnokey
}

func addSubmitFlags(fs *flag.FlagSet) submitFlags {
	return submitFlags{
		board:     fs.String("board", os.Getenv("ASSAYER_BOARD"), "board realm path (default: the Assayer board, or "+defaultBoard+" on a local node)"),
		exec:      fs.Bool("exec", false, "broadcast with gnokey instead of printing the command"),
		gasWanted: fs.Int64("gas-wanted", 80_000_000, "gas wanted (one Submit uses ~15-45M)"),
		gasFee:    fs.String("gas-fee", "1000000ugnot", "gas fee"),
		simulate:  fs.String("simulate", "test", "gnokey -simulate: test | only | skip"),
		key:       keyFlags(fs),
	}
}

// boardPath is -board, else the local gnodev board when -remote points at
// this machine, else the Assayer board (same path on mainnet and Onyx).
func (s submitFlags) boardPath() string {
	if *s.board != "" {
		return *s.board
	}
	if r := s.key.Remote; strings.Contains(r, "127.0.0.1") || strings.Contains(r, "localhost") {
		return defaultBoard
	}
	return AssayerBoard
}

func (s submitFlags) gnokey() chain.Gnokey {
	k := *s.key
	if k.Remote == "" {
		k.Remote, k.ChainID = chain.MainnetRPC, chain.MainnetChainID // default: mainnet (-net onyx for the testnet)
	}
	if k.ChainID == "" {
		k.ChainID = chain.KnownChainID(k.Remote)
		if k.ChainID == "" {
			if id, err := chain.NewClient(k.Remote).ChainID(); err == nil {
				k.ChainID = id
			}
		}
	}
	return k
}

func cmdSubmit(args []string) error {
	fs := flag.NewFlagSet("submit", flag.ExitOnError)
	sf := addSubmitFlags(fs)
	window := fs.Int("window", 0, "commit-reveal board only: attestation window in blocks (0: the board's default, about a day)")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("usage: assayer submit report.json [-exec]")
	}
	r, err := report.Load(pos[0])
	if err != nil {
		return err
	}
	if b := sf.boardPath(); isSealed(b) {
		return submitSealed(pos[0], r, b, sf.gnokey(), *sf.exec, *window, *sf.gasWanted, *sf.gasFee, *sf.simulate)
	}
	return submitOne(r, sf.boardPath(), sf.gnokey(), *sf.exec, *sf.gasWanted, *sf.gasFee, *sf.simulate)
}

// ---------------------------------------------------------------- verify

// cmdVerify re-runs a published report and exits 0 only when the result is
// identical. With -confirm it prints (or, with -exec, sends) board.Confirm.
func cmdVerify(args []string) (int, error) {
	fs := flag.NewFlagSet("verify", flag.ExitOnError)
	board := fs.String("board", envOr("ASSAYER_BOARD", AssayerBoard), "board realm path")
	dir := fs.String("dir", "", "audited source, when it is not the deployed code")
	confirm := fs.Bool("confirm", false, "if reproduced, confirm the report on chain (board.Confirm)")
	exec := fs.Bool("exec", false, "with -confirm: broadcast with gnokey instead of printing the command")
	asJSON := fs.Bool("json", false, "print the result as JSON")
	engineOnly := fs.Bool("engine", false, "print the engine hash the report names and exit (see scripts/reproduce.sh)")
	k := keyFlags(fs)
	pos, err := parse(fs, args)
	if err != nil {
		return 2, err
	}
	if len(pos) != 1 {
		return 2, errors.New("usage: assayer verify <report-id> [-board path] [-dir src] [-confirm]")
	}
	id, err := strconv.Atoi(pos[0])
	if err != nil || id <= 0 {
		return 2, fmt.Errorf("%q is not a report id", pos[0])
	}
	remote := k.Remote
	if remote == "" {
		remote = chain.MainnetRPC // default: mainnet (-net onyx for the testnet)
	}
	if *engineOnly {
		pub, err := verify.Fetch(chain.NewClient(remote), *board, id)
		if err != nil {
			return 1, err
		}
		for _, f := range strings.Fields(pub.Tool) {
			if strings.HasPrefix(f, "engine:") {
				fmt.Println(strings.TrimPrefix(f, "engine:"))
				return 0, nil
			}
		}
		return 1, fmt.Errorf("report %d names no engine (tool %q)", id, pub.Tool)
	}
	fmt.Fprintf(os.Stderr, "re-running report %d from %s…\n", id, *board)
	res, err := verify.Run(verify.Options{Remote: remote, Board: *board, ID: id, Dir: *dir, Log: logf})
	if *asJSON && res != nil {
		b, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(b))
	}
	if err != nil {
		return 1, err
	}
	if !*asJSON {
		printVerify(res)
	}
	if !res.Reproduced {
		return 1, nil
	}
	if !*confirm {
		return 0, nil
	}
	if res.Report.State != "" {
		fmt.Println("# this is a commit-reveal board: it counts only attestations sealed before the reveal (assayer attest), not confirmations after it")
		return 0, nil
	}
	g := *k
	g.Remote = remote
	if g.ChainID == "" {
		if id := chain.KnownChainID(remote); id != "" {
			g.ChainID = id
		} else if id, err := chain.NewClient(remote).ChainID(); err == nil {
			g.ChainID = id
		} else {
			return 1, fmt.Errorf("chain id of %s: %w (pass -chainid)", remote, err)
		}
	}
	callArgs := res.ConfirmArgs
	opts := chain.TxOpts{GasWanted: 20_000_000, GasFee: "1000000ugnot", Simulate: "test"}
	if !*exec {
		show := g
		if show.Key == "" {
			show.Key = "<key>"
		}
		fmt.Println("# attest it on chain with board.Confirm (from a wallet other than the submitter):")
		fmt.Println(chain.ShellQuote("gnokey", show.CallArgs(*board, "Confirm", callArgs, opts)))
		return 0, nil
	}
	if g.Key == "" {
		return 1, errors.New("-exec needs -key")
	}
	out, raw, err := g.Call(*board, "Confirm", callArgs, opts)
	if err != nil {
		return 1, fmt.Errorf("%w\n%s", err, raw)
	}
	n := strings.Fields(strings.Trim(strings.TrimSpace(out.Data), "()"))
	count := "?"
	if len(n) > 0 {
		count = n[0]
	}
	fmt.Printf("attested: report %d now has %s attestation(s) from other wallets\n", id, count)
	return 0, nil
}

func printVerify(r *verify.Result) {
	p := r.Report
	yes := func(b bool) string {
		if b {
			return "yes"
		}
		return "NO"
	}
	fmt.Printf("\nReport %d · %s · version %d · reported by %s\n", p.ID, p.PkgPath, p.Version, p.Submitter)
	fmt.Printf("  published with  %s\n  re-run with     %s\n", p.Tool, r.RerunTool)
	if r.DeployedHash != "" {
		fmt.Printf("  source matches the deployed code: %s (%s)\n", yes(r.SourceMatches), r.DeployedHash[:16])
	}
	fmt.Printf("  source used: %s\n", r.SourceFrom)
	fmt.Printf("  same engine: %s · scores identical: %s · findings identical: %s\n", yes(r.EngineMatches), yes(r.ScoresSame), yes(r.FindingsSame))
	for _, f := range r.Funcs {
		fmt.Printf("  gas %-22s published %-12s re-run %-12s %s\n", f.Name, gas.Human(f.Published)+" "+f.Class, gas.Human(f.Rerun)+" "+f.RerunCls, map[bool]string{true: "identical", false: "DIFFERENT"}[f.Same])
	}
	for _, n := range r.Notes {
		fmt.Println("  note:", n)
	}
	if r.Reproduced {
		fmt.Printf("\nREPRODUCED: the re-run gives the identical result (sha256 %s…).\n", r.ResultHash[:16])
	} else {
		fmt.Printf("\nNOT REPRODUCED: result sha256 %s… vs published %s….\n", r.ResultHash[:16], p.ResultHash[:min(16, len(p.ResultHash))])
	}
}

// ---------------------------------------------------------------- fetch

// cmdFetch saves a deployed package and its on-chain imports as a local gno
// workspace, so it can be measured offline with the same bytes that are on
// chain (the source hash of the saved copy equals the deployed one).
func cmdFetch(args []string) error {
	fs := flag.NewFlagSet("fetch", flag.ExitOnError)
	remote := fs.String("remote", chain.OnyxRPC, "RPC endpoint")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 2 || !source.IsPkgPath(pos[0]) {
		return errors.New("usage: assayer fetch gno.land/r/<ns>/<name> <dir>")
	}
	pkgs, err := source.FetchTree(chain.NewClient(*remote), *remote, pos[0])
	if err != nil {
		return err
	}
	if err := os.MkdirAll(pos[1], 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(pos[1], "gnowork.toml"), nil, 0o644); err != nil {
		return err
	}
	for _, p := range pkgs {
		dir, err := p.Save(pos[1])
		if err != nil {
			return err
		}
		fmt.Printf("%-70s %d files  sha256 %s\n", p.PkgPath, len(p.Files), p.SourceHash())
		_ = dir
	}
	return nil
}

// ---------------------------------------------------------------- watch

type watchState struct {
	LastHeight int64             `json:"lastHeight"`
	Audited    map[string]string `json:"audited"` // pkgpath -> source hash
}

func cmdWatch(args []string) error {
	fs := flag.NewFlagSet("watch", flag.ExitOnError)
	indexer := fs.String("indexer", chain.OnyxIndexer, "tx-indexer GraphQL endpoint")
	statePath := fs.String("state", ".assayer-watch.json", "state file (last height, audited hashes)")
	since := fs.Int64("since", 0, "start height (default: state file, else latest - lookback)")
	lookback := fs.Int64("lookback", 20000, "blocks to look back on the first run")
	prefix := fs.String("prefix", "gno.land/r/", "only packages under this path")
	maxN := fs.Int("max", 10, "audit at most this many packages per run")
	out := fs.String("out", "assayer-watch", "directory for reports")
	submit := fs.Bool("submit", false, "submit each report to the board (needs -key)")
	sf := addSubmitFlags(fs)
	if _, err := parse(fs, args); err != nil {
		return err
	}
	st := watchState{Audited: map[string]string{}}
	if b, err := os.ReadFile(*statePath); err == nil {
		_ = json.Unmarshal(b, &st)
		if st.Audited == nil {
			st.Audited = map[string]string{}
		}
	}
	from := st.LastHeight
	if *since > 0 {
		from = *since
	}
	if from == 0 {
		latest, err := chain.LatestHeight(*indexer)
		if err != nil {
			return fmt.Errorf("latest height: %w", err)
		}
		from = latest - *lookback
	}
	deps, err := chain.RecentDeployments(*indexer, from, *prefix, 0)
	if err != nil {
		return err
	}
	fmt.Printf("%d new deployments under %s since height %d\n", len(deps), *prefix, from)
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	remote := sf.key.Remote
	if remote == "" {
		remote = chain.OnyxRPC
	}
	var rows []string
	done := 0
	for _, d := range deps {
		if done >= *maxN {
			break
		}
		st.LastHeight = d.Height - 1 // revisit this block if we stop mid-way
		r, err := audit.Run(audit.Options{Target: d.PkgPath, Remote: remote, NoLint: true})
		if err != nil {
			fmt.Printf("  skip %s: %v\n", d.PkgPath, err)
			continue
		}
		if st.Audited[d.PkgPath] == r.SourceHash {
			continue
		}
		st.Audited[d.PkgPath] = r.SourceHash
		done++
		base := strings.NewReplacer("/", "_", ".", "_").Replace(strings.TrimPrefix(d.PkgPath, "gno.land/"))
		if err := writeReport(r, *out, base); err != nil {
			return err
		}
		fmt.Printf("  %-60s %s\n", d.PkgPath, r.Summary())
		rows = append(rows, fmt.Sprintf("| %d | `%s` | %s | %d | %d | %d | %d |", d.Height, d.PkgPath, r.Summary(),
			r.Scores.Security, r.Scores.State, r.Scores.Cost, r.Scores.Quality))
		if *submit {
			if err := submitOne(r, sf.boardPath(), sf.gnokey(), true, *sf.gasWanted, *sf.gasFee, *sf.simulate); err != nil {
				fmt.Printf("    submit failed: %v\n", err)
			}
		}
	}
	if len(deps) > 0 && done < *maxN {
		st.LastHeight = deps[len(deps)-1].Height
	}
	summary := "# Assayer watch\n\n"
	if len(rows) == 0 {
		summary += "No new packages to audit.\n"
	} else {
		summary += "| Height | Package | Verdict | Security | State | Cost | Quality |\n|---|---|---|---|---|---|---|\n" + strings.Join(rows, "\n") + "\n"
	}
	if err := os.WriteFile(filepath.Join(*out, "SUMMARY.md"), []byte(summary), 0o644); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(st, "", "  ")
	return os.WriteFile(*statePath, append(b, '\n'), 0o644)
}

// ---------------------------------------------------------------- serve

func findWorkspace() string {
	starts := []string{}
	if wd, err := os.Getwd(); err == nil {
		starts = append(starts, wd)
	}
	if exe, err := os.Executable(); err == nil {
		starts = append(starts, filepath.Dir(exe))
	}
	for _, s := range starts {
		for d := s; ; {
			if _, err := os.Stat(filepath.Join(d, "gnowork.toml")); err == nil {
				return d
			}
			parent := filepath.Dir(d)
			if parent == d {
				break
			}
			d = parent
		}
	}
	return ""
}

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", "127.0.0.1:8080", "listen address (keep it on localhost: audits run uploaded code in the GnoVM)")
	ws := fs.String("workspace", "", "gno workspace with demo/ and the assayer packages (default: found from the current dir)")
	localRPC := fs.String("local-rpc", chain.LocalRPC, "gnodev RPC")
	localBoard := fs.String("local-board", defaultBoard, "board realm on gnodev")
	testnetBoard := fs.String("testnet-board", envOr("ASSAYER_BOARD", TestnetBoard), "board realm on the testnet")
	fs.StringVar(testnetBoard, "onyx-board", *testnetBoard, "alias of -testnet-board")
	mainnetBoard := fs.String("mainnet-board", MainnetBoard, "board realm on mainnet (empty: mainnet is audit-only)")
	testnetSealed := fs.String("testnet-sealed-board", SealedBoard, "commit-reveal board on the testnet (empty: none)")
	mainnetSealed := fs.String("mainnet-sealed-board", "", "commit-reveal board on mainnet (empty: none)")
	localSealed := fs.String("local-sealed-board", "gno.land/r/assayer3/board", "commit-reveal board on gnodev")
	devKey := fs.String("dev-key", "", "gnokey key the UI may use to submit on the LOCAL network only (e.g. test1)")
	home := fs.String("home", os.Getenv("ASSAYER_GNOKEY_HOME"), "gnokey home for -dev-key")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	if *ws == "" {
		*ws = findWorkspace()
	}
	cfg := server.Config{
		Addr:      *addr,
		Workspace: *ws,
		Networks: []server.Network{
			{ID: "local", Name: "Local gnodev", RPC: *localRPC, ChainID: "dev", Board: *localBoard, SealedBoard: *localSealed, Gnoweb: chain.LocalGnoweb},
			{ID: "testnet", Name: "Testnet", RPC: chain.LatestTestnetRPC, ChainID: chain.OnyxChainID, Board: *testnetBoard,
				SealedBoard: *testnetSealed, Indexer: chain.OnyxIndexer, Gnoweb: chain.TestnetGnoweb, Faucet: chain.TestnetFaucet},
			{ID: "mainnet", Name: "Mainnet", RPC: chain.MainnetRPC, ChainID: chain.MainnetChainID, Board: *mainnetBoard, SealedBoard: *mainnetSealed, Gnoweb: chain.MainnetGnoweb},
		},
	}
	cfg.Discover()
	for i, n := range cfg.Networks {
		if n.ID == "testnet" {
			cfg.Networks[i].Name = "Testnet (" + n.ChainID + ")"
		}
		state := "unreachable"
		if n.Up {
			state = "chain " + n.ChainID
		}
		fmt.Printf("  %-18s %-42s %s\n", cfg.Networks[i].Name, n.RPC, state)
	}
	if *devKey != "" {
		cfg.DevKey = chain.Gnokey{Key: *devKey, Home: *home, Password: os.Getenv("ASSAYER_KEY_PASSWORD")}
	}
	srv, err := server.New(cfg)
	if err != nil {
		return err
	}
	defer srv.Close()
	host := *addr
	if strings.HasPrefix(host, ":") {
		host = "127.0.0.1" + host
	}
	fmt.Printf("Assayer dApp on http://%s\n", host)
	if *ws != "" {
		fmt.Printf("  workspace %s\n", *ws)
	} else {
		fmt.Println("  no gno workspace found: demos disabled (use -workspace)")
	}
	if *devKey != "" {
		fmt.Printf("  dev key %q may submit to the local network\n", *devKey)
	}
	if !strings.HasPrefix(host, "127.0.0.1") && !strings.HasPrefix(host, "localhost") {
		fmt.Println("  warning: listening beyond localhost; anyone who can reach it can run audits on this machine")
	}
	return http.ListenAndServe(*addr, srv.Handler())
}

// cmdWebDemos writes the demo realms and their measured reports as JSON for
// the browser build (cmd/assayer-web embeds it).
func cmdWebDemos(args []string) error {
	ws := findWorkspace()
	if len(args) > 0 {
		ws = args[0]
	}
	demos, err := server.BuildWebDemos(ws, func(format string, a ...any) { fmt.Fprintf(os.Stderr, format+"\n", a...) })
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", " ")
	return enc.Encode(demos)
}
