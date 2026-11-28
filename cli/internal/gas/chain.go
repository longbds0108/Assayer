package gas

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"assayer/internal/chain"
)

// GnokeyRunner measures against a node: it grows the realm's state for real
// (batched `maketx run` scripts, so use gnodev or a throwaway chain), then
// measures each call at each size with `-simulate only`, which costs nothing.
type GnokeyRunner struct {
	Key   chain.Gnokey
	Start int // items already in the realm (0 on a fresh gnodev)
	Log   func(format string, args ...any)
}

// Run implements Runner.
func (r GnokeyRunner) Run(cfg *Config, t *Target) ([]Series, error) {
	if !(&gen{cfg: cfg, t: t}).legacy() {
		return nil, fmt.Errorf("chain mode signs with one key, so it cannot use setup.steps, setup.callers, before or a call caller; measure this workload offline")
	}
	setupSig, err := t.Sig(cfg.Setup.Func, false)
	if err != nil {
		return nil, err
	}
	fee := gasFee(cfg.GasWanted, cfg.UgnotPerGas)
	series := make([]Series, len(cfg.Calls))
	for i, c := range cfg.Calls {
		series[i] = Series{Name: c.Name(), Render: c.Render != nil}
		if c.Render == nil {
			sig, err := t.Sig(c.Func, c.Query)
			if err != nil {
				return nil, err
			}
			series[i].Crossing = sig.Crossing
		}
	}
	have := r.Start
	for _, n := range cfg.Sizes {
		// Grow the state from have to n.
		for have < n {
			batch := cfg.Setup.BatchSize
			if n-have < batch {
				batch = n - have
			}
			script := setupScript(cfg, t, setupSig, have, batch)
			if r.Log != nil {
				r.Log("setup: items %d..%d", have, have+batch-1)
			}
			if _, out, err := r.Key.Run(script, chain.TxOpts{GasWanted: cfg.MaxTxGas, GasFee: gasFee(cfg.MaxTxGas, cfg.UgnotPerGas)}); err != nil {
				return nil, fmt.Errorf("setup at n=%d: %w\n%s", have, err, lastLines(out, 8))
			}
			have += batch
		}
		for i, c := range cfg.Calls {
			if series[i].Err != "" {
				continue
			}
			res, out, err := r.measure(c, t, Vars{I: n, N: n}, chain.TxOpts{GasWanted: cfg.GasWanted, GasFee: fee, Simulate: "only"})
			if err != nil {
				series[i].Err = fmt.Sprintf("n=%d: %v", n, err)
				if r.Log != nil {
					r.Log("%s at n=%d failed: %s", c.Name(), n, lastLines(out, 4))
				}
				continue
			}
			series[i].Points = append(series[i].Points, Point{N: n, Gas: res.GasUsed, Storage: res.StorageDelta})
			if r.Log != nil {
				r.Log("%s @ n=%d: gas %d, storage %+d", c.Name(), n, res.GasUsed, res.StorageDelta)
			}
		}
	}
	return series, nil
}

func (r GnokeyRunner) measure(c Call, t *Target, v Vars, o chain.TxOpts) (chain.TxResult, string, error) {
	if c.Render == nil {
		sig, _ := t.Sig(c.Func, c.Query)
		if sig.Crossing {
			args := make([]string, len(c.Args))
			for i, a := range c.Args {
				args[i] = Expand(a, v)
			}
			return r.Key.Call(t.PkgPath, c.Func, args, o)
		}
	}
	stmt, err := callStmt(c, t, v)
	if err != nil {
		return chain.TxResult{}, "", err
	}
	script := "package main\n\nimport target " + strconv.Quote(t.PkgPath) + "\n\nfunc main(cur realm) {\n\t" + stmt + "\n}\n"
	return r.Key.Run(script, o)
}

// setupScript builds a `maketx run` script that makes count setup calls,
// for item indexes from..from+count-1.
func setupScript(cfg *Config, t *Target, sig Sig, from, count int) string {
	var b strings.Builder
	b.WriteString("package main\n\nimport target " + strconv.Quote(t.PkgPath) + "\n\nfunc main(cur realm) {\n")
	for i := from; i < from+count; i++ {
		var args []string
		if sig.Crossing {
			args = append(args, "cross(cur)")
		}
		for j, a := range cfg.Setup.Args {
			typ := ""
			if j < len(sig.Params) {
				typ = sig.Params[j]
			} else {
				typ = "string"
			}
			e, _ := Literal(a, typ, Vars{I: i, N: from + count}, "")
			args = append(args, e)
		}
		fmt.Fprintf(&b, "\ttarget.%s(%s)\n", cfg.Setup.Func, strings.Join(args, ", "))
	}
	b.WriteString("}\n")
	return b.String()
}

// gasFee pays for gasWanted at the given price, with a 20% margin.
func gasFee(gasWanted int64, ugnotPerGas float64) string {
	fee := int64(math.Ceil(float64(gasWanted) * ugnotPerGas * 1.2))
	if fee < 1000 {
		fee = 1000
	}
	return strconv.FormatInt(fee, 10) + "ugnot"
}
