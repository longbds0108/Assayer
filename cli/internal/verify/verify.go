// Package verify re-runs a report published on the board and says whether
// the result is reproduced: same source, same engine, same workload, and the
// identical scores, findings and gas numbers. A reproduced report can then be
// confirmed on chain (board.Confirm) by a wallet other than its submitter.
package verify

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"assayer/internal/audit"
	"assayer/internal/chain"
	"assayer/internal/report"
	"assayer/internal/source"
)

// Published is a report as the board's JSON API returns it.
type Published struct {
	ID         int    `json:"id"`
	PkgPath    string `json:"pkgpath"`
	Version    int    `json:"version"`
	SourceHash string `json:"sourceHash"`
	Tool       string `json:"tool"`
	Submitter  string `json:"submitter"`
	Height     int64  `json:"height"`
	Workload   string `json:"workload"`
	ResultHash string `json:"resultHash"`
	Confirms   int    `json:"confirmations"`
	// Commit-reveal boards (assayer3) only: "open", "reveal", "revealed" or
	// "unrevealed", and the salted commitment to the result.
	State        string `json:"state"`
	OpenUntil    int64  `json:"openUntil"`
	RevealBy     int64  `json:"revealBy"`
	Sealed       int    `json:"sealed"`
	ResultCommit string `json:"resultCommit"`
	Scores       struct {
		Overall, Security, State, Cost, Quality int
	} `json:"scores"`
	Funcs []struct {
		Name       string `json:"name"`
		Class      string `json:"class"`
		MaxN       int    `json:"maxN"`
		GasAtMaxN  int64  `json:"gasAtMaxN"`
		GasPerItem int64  `json:"gasPerItem"`
	} `json:"funcs"`
	Findings []struct {
		Rule     string `json:"rule"`
		Severity string `json:"severity"`
		File     string `json:"file"`
		Line     int    `json:"line"`
	} `json:"findings"`
}

// Fetch reads report id from a board.
func Fetch(c *chain.Client, board string, id int) (*Published, error) {
	out, err := c.QRender(board, "api/report/"+strconv.Itoa(id))
	if err != nil {
		return nil, err
	}
	var p Published
	if err := json.Unmarshal([]byte(out), &p); err != nil {
		return nil, fmt.Errorf("board answer for report %d: %w", id, err)
	}
	if p.ID == 0 {
		return nil, fmt.Errorf("report %d not found on %s", id, board)
	}
	return &p, nil
}

// FuncDiff compares one measured function.
type FuncDiff struct {
	Name      string `json:"name"`
	Published int64  `json:"published"`
	Rerun     int64  `json:"rerun"`
	Same      bool   `json:"same"`
	Class     string `json:"class"`
	RerunCls  string `json:"rerunClass"`
}

// Result is the outcome of a re-run.
type Result struct {
	Report        *Published `json:"report"`
	DeployedHash  string     `json:"deployedHash,omitempty"` // "" when the package is not deployed
	SourceMatches bool       `json:"sourceMatches"`          // the audited source is the deployed code
	SourceFrom    string     `json:"sourceFrom"`             // "chain" or a local directory
	Engine        string     `json:"engine"`                 // this binary's engine hash
	EngineMatches bool       `json:"engineMatches"`
	Gno           string     `json:"gno,omitempty"`
	RerunTool     string     `json:"rerunTool"`
	ResultHash    string     `json:"resultHash"`
	Reproduced    bool       `json:"reproduced"` // identical result hash
	ScoresSame    bool       `json:"scoresSame"`
	FindingsSame  bool       `json:"findingsSame"`
	Funcs         []FuncDiff `json:"funcs,omitempty"`
	// ConfirmArgs are the arguments of board.Confirm(id, scores, funcs,
	// findings) after the id, set when the result is reproduced.
	ConfirmArgs []string       `json:"confirmArgs,omitempty"`
	Notes       []string       `json:"notes,omitempty"`
	Rerun       *report.Report `json:"-"`
	// Canonical is the re-run's result string, scores "\n" funcs "\n"
	// findings, which attestations on a commit-reveal board hash.
	Canonical string `json:"-"`
}

// Options configure a re-run.
type Options struct {
	Remote string // RPC of the chain the board and the package live on
	Board  string
	ID     int
	Dir    string // local source to use instead of the deployed code
	Log    func(format string, args ...any)
}

// Run re-runs one published report.
func Run(o Options) (*Result, error) {
	c := chain.NewClient(o.Remote)
	pub, err := Fetch(c, o.Board, o.ID)
	if err != nil {
		return nil, err
	}
	res := &Result{Report: pub, Engine: report.EngineHash()}
	res.EngineMatches = strings.Contains(pub.Tool, "engine:"+res.Engine)
	if !res.EngineMatches {
		res.Notes = append(res.Notes, "this Assayer build has a different engine than the report ("+pub.Tool+"); "+
			"findings or gas may legitimately differ. Build the commit the report names to compare like with like.")
	}

	// The deployed code, with its on-chain imports, in a temporary workspace.
	ws, err := os.MkdirTemp("", "assayer-verify-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(ws)
	pkgDir := ""
	if pkgs, ferr := source.FetchTree(c, o.Remote, pub.PkgPath); ferr == nil {
		if err := os.WriteFile(filepath.Join(ws, "gnowork.toml"), nil, 0o644); err != nil {
			return nil, err
		}
		for i, p := range pkgs {
			d, err := p.Save(ws)
			if err != nil {
				return nil, err
			}
			if i == 0 {
				pkgDir = d
				res.DeployedHash = p.SourceHash()
			}
		}
		res.SourceMatches = res.DeployedHash == pub.SourceHash
	} else {
		res.Notes = append(res.Notes, pub.PkgPath+" is not deployed on this chain ("+ferr.Error()+")")
	}

	dir := pkgDir
	res.SourceFrom = "chain"
	if o.Dir != "" {
		dir, res.SourceFrom = o.Dir, o.Dir
	} else if !res.SourceMatches {
		if res.DeployedHash != "" {
			return res, errors.New("the deployed code does not hash to the report's source (" + short(res.DeployedHash) + " vs " +
				short(pub.SourceHash) + "): the report is about other code, for example a version before deploy. Pass -dir with that code")
		}
		return res, errors.New("the package is not deployed here: pass -dir with the audited code")
	}

	opts := audit.Options{Target: dir, Log: o.Log}
	if pub.Workload != "" {
		opts.Workload = []byte(pub.Workload)
		opts.GasMode = "offline"
	}
	if o.Dir != "" {
		opts.Workspace = ws // the deployed imports, for a local copy that lives outside a workspace
	}
	rerun, err := audit.Run(opts)
	if err != nil {
		return res, err
	}
	res.Rerun = rerun
	if rerun.SourceHash != pub.SourceHash {
		return res, errors.New("the code given hashes to " + short(rerun.SourceHash) + ", not to the report's " + short(pub.SourceHash))
	}
	if rerun.Env != nil {
		res.Gno = rerun.Env.Gno
	}
	res.RerunTool = rerun.ToolString()
	scores, funcs, findings, _ := rerun.SubmitArgs()
	res.ResultHash = Hash(scores, funcs, findings)
	res.Canonical = Canonical(scores, funcs, findings)
	res.Reproduced = res.ResultHash == pub.ResultHash
	s := pub.Scores
	res.ScoresSame = scores == fmt.Sprintf("%d,%d,%d,%d,%d", s.Overall, s.Security, s.State, s.Cost, s.Quality)
	var pf []string
	for _, f := range pub.Findings {
		pf = append(pf, strings.Join([]string{f.Rule, f.Severity, f.File, strconv.Itoa(f.Line)}, "|"))
	}
	res.FindingsSame = strings.Join(pf, ";") == findings
	for _, pfn := range pub.Funcs {
		d := FuncDiff{Name: pfn.Name, Published: pfn.GasAtMaxN, Class: pfn.Class}
		for _, rf := range rerun.Funcs {
			if rf.Name == pfn.Name {
				d.Rerun, d.RerunCls = rf.GasAtMaxN, rf.Class
			}
		}
		d.Same = d.Rerun == d.Published && d.Class == d.RerunCls
		res.Funcs = append(res.Funcs, d)
	}
	if res.Reproduced && pub.State == "" { // assayer2 has Confirm; assayer3 counts sealed attestations only
		res.ConfirmArgs = []string{strconv.Itoa(pub.ID), scores, funcs, findings}
	}
	return res, nil
}

// Hash is board.resultHash: sha256(scores "\n" funcs "\n" findings).
func Hash(scores, funcs, findings string) string {
	sum := sha256.Sum256([]byte(scores + "\n" + funcs + "\n" + findings))
	return hex.EncodeToString(sum[:])
}

// Canonical is the result string the boards hash.
func Canonical(scores, funcs, findings string) string {
	return scores + "\n" + funcs + "\n" + findings
}

// Commit is a submitter's commitment on a commit-reveal board:
// sha256(salt "\n" result).
func Commit(salt, canonical string) string { return sha(salt + "\n" + canonical) }

// Attestation is an attester's commitment on a commit-reveal board:
// sha256(result "\n" address). It names the address, so it cannot be reused
// by another wallet.
func Attestation(canonical, addr string) string { return sha(canonical + "\n" + addr) }

func sha(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func short(h string) string {
	if len(h) > 12 {
		return h[:12] + "…"
	}
	return h
}
