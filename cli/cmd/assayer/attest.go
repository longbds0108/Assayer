package main

// Commit-reveal boards (assayer3): submit a sealed result, attest it blind
// from another wallet, reveal it, open the attestations.

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"assayer/internal/chain"
	"assayer/internal/gas"
	"assayer/internal/report"
	"assayer/internal/source"
	"assayer/internal/verify"
)

// SealedBoard is the commit-reveal board. It is deployed on mainnet
// (gnoland-1); see docs/BOARD.md.
const SealedBoard = "gno.land/r/g1yd9jn96nrgg8qyfkpcavxxvrp9g5u7nja3s9ex/assayer3/board"

// isSealed says whether board is a commit-reveal board (assayer3 or a local
// copy of it).
func isSealed(board string) bool { return strings.Contains(board, "/assayer3/") }

// saltPath is where submit keeps the salt of a report until it is revealed.
func saltPath(reportPath string) string { return reportPath + ".salt" }

// readOrMakeSalt returns the salt saved next to the report, or makes and
// saves a new one. Reusing it keeps the commitment the same if submit is
// run twice (for example once to print the command, once with -exec).
func readOrMakeSalt(reportPath string) (string, bool, error) {
	if b, err := os.ReadFile(saltPath(reportPath)); err == nil {
		s := strings.TrimSpace(string(b))
		if len(s) < 32 || !isHexString(s) {
			return "", false, fmt.Errorf("%s is not a hex salt", saltPath(reportPath))
		}
		return s, false, nil
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", false, err
	}
	s := hex.EncodeToString(buf)
	if err := os.WriteFile(saltPath(reportPath), []byte(s+"\n"), 0o600); err != nil {
		return "", false, err
	}
	return s, true, nil
}

func isHexString(s string) bool {
	_, err := hex.DecodeString(s)
	return err == nil && len(s)%2 == 0
}

// submitSealed sends board.Submit(pkgPath, sourceHash, tool, workload,
// resultCommit, window) to a commit-reveal board.
func submitSealed(reportPath string, r *report.Report, board string, k chain.Gnokey, exec bool, window int, gasWanted int64, gasFee, simulate string) error {
	if !strings.HasPrefix(r.PkgPath, "gno.land/") {
		return fmt.Errorf("report has no gno.land package path (%q); add a gnomod.toml", r.PkgPath)
	}
	scores, funcs, findings, warn := r.SubmitArgs()
	if warn != "" {
		fmt.Fprintln(os.Stderr, "warning:", warn)
	}
	salt, made, err := readOrMakeSalt(reportPath)
	if err != nil {
		return err
	}
	if made {
		fmt.Fprintf(os.Stderr, "salt saved to %s: keep it until you reveal (assayer reveal <id> %s)\n", saltPath(reportPath), reportPath)
	}
	commit := verify.Commit(salt, verify.Canonical(scores, funcs, findings))
	callArgs := []string{r.PkgPath, r.SourceHash, r.ToolString(), r.WorkloadString(), commit, strconv.Itoa(window)}
	return call(board, "Submit", callArgs, k, exec, chain.TxOpts{GasWanted: gasWanted, GasFee: gasFee, Simulate: simulate},
		func(res chain.TxResult) {
			id := firstField(res.Data)
			fmt.Printf("submitted %s sealed: report %s, commitment %s…\n", r.PkgPath, id, commit[:16])
			fmt.Printf("other wallets can attest it now; reveal it after the window with: assayer reveal %s %s -board %s\n", id, reportPath, board)
		})
}

// call prints the gnokey command, or runs it with -exec.
func call(board, fn string, args []string, k chain.Gnokey, run bool, opts chain.TxOpts, done func(chain.TxResult)) error {
	if !run {
		show := k
		if show.Key == "" {
			show.Key = "<key>"
		}
		fmt.Println("# run this (or add -exec):")
		fmt.Println(chain.ShellQuote("gnokey", show.CallArgs(board, fn, args, opts)))
		return nil
	}
	if k.Key == "" {
		return errors.New("-exec needs -key (or ASSAYER_KEY)")
	}
	res, out, err := k.Call(board, fn, args, opts)
	if err != nil {
		return fmt.Errorf("%w\n%s", err, out)
	}
	if opts.Simulate == "only" {
		fmt.Printf("simulated %s (not broadcast): gas used %d, storage %+d bytes\n", fn, res.GasUsed, res.StorageDelta)
		return nil
	}
	res.Data = strings.Trim(strings.TrimSpace(res.Data), "()")
	done(res)
	fmt.Printf("  gas used %d, storage %+d bytes\n", res.GasUsed, res.StorageDelta)
	return nil
}

// firstField is the value of a gnokey result such as "1 int".
func firstField(data string) string {
	if f := strings.Fields(data); len(f) > 0 {
		return f[0]
	}
	return "?"
}

// sealedFlags are the flags of reveal, attest and open.
type sealedFlags struct {
	board    *string
	exec     *bool
	gasFee   *string
	simulate *string
	key      *chain.Gnokey
}

func addSealedFlags(fs *flag.FlagSet) sealedFlags {
	return sealedFlags{
		board:    fs.String("board", envOr("ASSAYER_SEALED_BOARD", SealedBoard), "commit-reveal board realm path"),
		exec:     fs.Bool("exec", false, "broadcast with gnokey instead of printing the command"),
		gasFee:   fs.String("gas-fee", "1000000ugnot", "gas fee"),
		simulate: fs.String("simulate", "test", "gnokey -simulate: test | only | skip"),
		key:      keyFlags(fs),
	}
}

// gnokey fills in the network: the sealed board is on mainnet, so that is
// the default (-net onyx or -remote selects another chain).
func (s sealedFlags) gnokey() chain.Gnokey {
	k := *s.key
	if k.Remote == "" {
		k.Remote, k.ChainID = chain.MainnetRPC, chain.MainnetChainID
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

func reportID(s string) (int, error) {
	id, err := strconv.Atoi(s)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%q is not a report id", s)
	}
	return id, nil
}

// cmdReveal publishes a sealed report's result: Reveal(id, salt, scores,
// funcs, findings), from the submitter's wallet, after the window.
func cmdReveal(args []string) error {
	fs := flag.NewFlagSet("reveal", flag.ExitOnError)
	sf := addSealedFlags(fs)
	saltFile := fs.String("salt", "", "salt file (default: report.json.salt)")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 2 {
		return errors.New("usage: assayer reveal <report-id> report.json [-salt file] [-exec -key k]")
	}
	id, err := reportID(pos[0])
	if err != nil {
		return err
	}
	r, err := report.Load(pos[1])
	if err != nil {
		return err
	}
	sp := *saltFile
	if sp == "" {
		sp = saltPath(pos[1])
	}
	b, err := os.ReadFile(sp)
	if err != nil {
		return fmt.Errorf("salt: %w (it was saved by assayer submit next to the report)", err)
	}
	salt := strings.TrimSpace(string(b))
	scores, funcs, findings, _ := r.SubmitArgs()
	k := sf.gnokey()
	// Check the commitment first, so a wrong file fails here, not on chain.
	if pub, err := verify.Fetch(chain.NewClient(k.Remote), *sf.board, id); err == nil && pub.ResultCommit != "" {
		if got := verify.Commit(salt, verify.Canonical(scores, funcs, findings)); got != pub.ResultCommit {
			return fmt.Errorf("%s with this salt hashes to %s…, but report %d committed to %s…: wrong report or salt", pos[1], got[:16], id, pub.ResultCommit[:16])
		}
		if pub.State == "open" {
			fmt.Fprintf(os.Stderr, "note: report %d is open for attestations until block %d; Reveal is refused before then\n", id, pub.OpenUntil)
		}
	}
	return call(*sf.board, "Reveal", []string{strconv.Itoa(id), salt, scores, funcs, findings}, k, *sf.exec,
		chain.TxOpts{GasWanted: 60_000_000, GasFee: *sf.gasFee, Simulate: *sf.simulate},
		func(chain.TxResult) {
			fmt.Printf("revealed report %d; attesters can now run: assayer open %d -board %s\n", id, id, *sf.board)
		})
}

// cmdAttest re-runs a sealed report without seeing its result and sends
// Attest(id, sha256(result "\n" address)) from the caller's wallet.
func cmdAttest(args []string) error {
	fs := flag.NewFlagSet("attest", flag.ExitOnError)
	sf := addSealedFlags(fs)
	dir := fs.String("dir", "", "audited source, when it is not the deployed code")
	addr := fs.String("addr", "", "your wallet address (default: -key if it is an address, else from gnokey list)")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("usage: assayer attest <report-id> [-dir src] [-addr g1…] [-exec -key k]")
	}
	id, err := reportID(pos[0])
	if err != nil {
		return err
	}
	k := sf.gnokey()
	who := *addr
	if who == "" {
		if who, err = keyAddress(k); err != nil {
			return err
		}
	}
	fmt.Fprintf(os.Stderr, "re-running report %d from %s blind…\n", id, *sf.board)
	res, err := verify.Run(verify.Options{Remote: k.Remote, Board: *sf.board, ID: id, Dir: *dir, Log: logf})
	if err != nil {
		return err
	}
	p := res.Report
	if p.State != "" && p.State != "open" {
		return fmt.Errorf("report %d is %s: attestations were accepted until block %d", id, p.State, p.OpenUntil)
	}
	if strings.EqualFold(who, p.Submitter) {
		return errors.New("you submitted this report: attest it from another wallet")
	}
	if !res.EngineMatches {
		fmt.Fprintln(os.Stderr, "warning: this build's engine differs from the report's ("+p.Tool+"); your attestation will only open if the result is identical")
	}
	c := verify.Attestation(res.Canonical, who)
	fmt.Fprintf(os.Stderr, "your result: sha256 %s… · attestation for %s: %s…\n", res.ResultHash[:16], who, c[:16])
	return call(*sf.board, "Attest", []string{strconv.Itoa(id), c}, k, *sf.exec,
		chain.TxOpts{GasWanted: 20_000_000, GasFee: *sf.gasFee, Simulate: *sf.simulate},
		func(res chain.TxResult) {
			fmt.Printf("attested report %d sealed (%s sealed so far); after the reveal run: assayer open %d -board %s\n", id, firstField(res.Data), id, *sf.board)
		})
}

// cmdOpen counts the caller's sealed attestation once the report is revealed.
func cmdOpen(args []string) error {
	fs := flag.NewFlagSet("open", flag.ExitOnError)
	sf := addSealedFlags(fs)
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("usage: assayer open <report-id> [-exec -key k]")
	}
	id, err := reportID(pos[0])
	if err != nil {
		return err
	}
	return call(*sf.board, "Open", []string{strconv.Itoa(id)}, sf.gnokey(), *sf.exec,
		chain.TxOpts{GasWanted: 20_000_000, GasFee: *sf.gasFee, Simulate: *sf.simulate},
		func(res chain.TxResult) {
			fmt.Printf("opened: report %d now has %s attestation(s) from other wallets\n", id, firstField(res.Data))
		})
}

var reAddr = regexp.MustCompile(`\bg1[02-9ac-hj-np-z]{38}\b`)

// keyAddress is the address of -key: the key itself when it is an address,
// else the line of `gnokey list` that names it. It reads public data only.
func keyAddress(k chain.Gnokey) (string, error) {
	if reAddr.MatchString(k.Key) && len(k.Key) == 40 {
		return k.Key, nil
	}
	if k.Key == "" {
		return "", errors.New("pass -addr g1… (or -key with your key name)")
	}
	args := []string{"list"}
	if k.Home != "" {
		args = append(args, "-home", k.Home)
	}
	bin := k.Bin
	if bin == "" {
		bin = "gnokey"
	}
	out, err := exec.Command(bin, args...).Output()
	if err != nil {
		return "", fmt.Errorf("gnokey list: %w (pass -addr g1…)", err)
	}
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		line := sc.Text()
		// "0. deployer (local) - addr: g1… pub: …"
		if f := strings.Fields(line); len(f) > 1 && f[1] == k.Key {
			if a := reAddr.FindString(line); a != "" {
				return a, nil
			}
		}
	}
	return "", fmt.Errorf("no key %q in gnokey list (pass -addr g1…)", k.Key)
}

// cmdInit writes a starter bench config for a realm directory: a setup that
// grows the state with one write function, and one measured call per
// exported function whose arguments it can fill.
func cmdInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	out := fs.String("o", "bench.json", "where to write the config")
	force := fs.Bool("force", false, "overwrite the file if it exists")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("usage: assayer init <realm dir> [-o bench.json] [-force]")
	}
	pkg, err := source.LoadDir(pos[0])
	if err != nil {
		return err
	}
	var files []gas.File
	for _, f := range pkg.Sources() {
		files = append(files, gas.File{Name: f.Name, Body: f.Body})
	}
	res, err := gas.Starter(pkg.PkgPath, files)
	if err != nil {
		return err
	}
	c := res.Config
	if c.Setup.Func == "" {
		return errors.New("no exported crossing function (func F(cur realm, …)) with string, int, bool or address arguments to grow the state with: write the setup by hand (docs/GAS.md)")
	}
	absOut, _ := filepath.Abs(*out)
	absDir, _ := filepath.Abs(pos[0])
	if rel, err := filepath.Rel(filepath.Dir(absOut), absDir); err == nil {
		c.Dir = filepath.ToSlash(rel)
	}
	if _, err := os.Stat(*out); err == nil && !*force {
		return fmt.Errorf("%s exists (add -force to overwrite)", *out)
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(*out, append(b, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "wrote %s for %s: setup %s(%s), %d call(s) measured\n", *out, c.PkgPath, c.Setup.Func, strings.Join(c.Setup.Args, ", "), len(c.Calls))
	for _, s := range res.Skipped {
		fmt.Fprintln(os.Stderr, "  not measured:", s)
	}
	fmt.Fprintln(os.Stderr, "check that the setup adds one item per call and that the arguments make sense ({i} item index, {n} size, {mid} n/2, {caller} the caller), then:")
	fmt.Fprintf(os.Stderr, "  assayer audit %s -config %s\n", pos[0], *out)
	return nil
}
