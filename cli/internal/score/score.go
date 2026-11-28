// Package score turns findings and measurements into deterministic 0–100
// scores. The AI review never touches these numbers.
package score

import (
	"fmt"
	"math"

	"assayer/internal/gas"
	"assayer/internal/rules"
)

// Scores per category and overall.
type Scores struct {
	Overall  int `json:"overall"`
	Security int `json:"security"`
	State    int `json:"state"`
	Cost     int `json:"cost"`
	Quality  int `json:"quality"`
}

// Deduction explains one subtraction from a category.
type Deduction struct {
	Category string `json:"category"`
	Points   int    `json:"points"`
	Reason   string `json:"reason"`
}

// Penalty per severity.
var Penalty = map[string]int{
	rules.Critical: 25, rules.High: 15, rules.Medium: 8, rules.Low: 3, rules.Info: 0,
}

// Measured penalties (SPEC §5).
const (
	TxLinear       = 15
	TxNLogN        = 20
	TxQuadratic    = 35
	QueryLinear    = 8
	QueryNLogN     = 14
	QueryQuadratic = 20
	ExceedsLimit   = 20
	StorageGrowth  = 15
	CriticalCap    = 49
)

// Weights of the overall score.
const (
	WSecurity = 0.35
	WState    = 0.25
	WCost     = 0.25
	WQuality  = 0.15
)

// Compute scores findings and gas results.
func Compute(findings []rules.Finding, results []gas.Result) (Scores, []Deduction) {
	var ds []Deduction
	critical := false
	for _, f := range findings {
		if f.Severity == rules.Critical {
			critical = true
		}
		if p := Penalty[f.Severity]; p > 0 {
			ds = append(ds, Deduction{f.Category, p, fmt.Sprintf("%s %s at %s", f.Rule, f.Severity, f.Loc())})
		}
	}
	for _, r := range results {
		if r.Err != "" {
			continue
		}
		var p int
		switch {
		case r.Crossing && r.Class == gas.ON:
			p = TxLinear
		case r.Crossing && r.Class == gas.ONLogN:
			p = TxNLogN
		case r.Crossing && r.Class == gas.ON2:
			p = TxQuadratic
		case !r.Crossing && r.Class == gas.ON:
			p = QueryLinear
		case !r.Crossing && r.Class == gas.ONLogN:
			p = QueryNLogN
		case !r.Crossing && r.Class == gas.ON2:
			p = QueryQuadratic
		}
		if p > 0 {
			ds = append(ds, Deduction{rules.Cost, p, fmt.Sprintf("%s measured %s (%s)", r.Name, r.Class, r.Kind())})
		}
		if r.Exceeds() {
			ds = append(ds, Deduction{rules.Cost, ExceedsLimit,
				fmt.Sprintf("%s exceeds %s gas after ~%s items (≤ projectTo %s)", r.Name, gas.Human(r.MaxTxGas), gas.Group(r.BreaksAtN), gas.Group(int64(r.ProjectTo)))})
		}
		if r.StorageClass != gas.O1 && r.StorageClass != gas.OUnk && r.StorageBytes > 0 {
			ds = append(ds, Deduction{rules.State, StorageGrowth,
				fmt.Sprintf("%s storage per call grows %s", r.Name, r.StorageClass)})
		}
	}
	cat := map[string]int{rules.Security: 100, rules.State: 100, rules.Cost: 100, rules.Quality: 100}
	for _, d := range ds {
		cat[d.Category] -= d.Points
	}
	for k, v := range cat {
		if v < 0 {
			cat[k] = 0
		}
	}
	s := Scores{Security: cat[rules.Security], State: cat[rules.State], Cost: cat[rules.Cost], Quality: cat[rules.Quality]}
	s.Overall = int(math.Round(WSecurity*float64(s.Security) + WState*float64(s.State) +
		WCost*float64(s.Cost) + WQuality*float64(s.Quality)))
	if critical && s.Overall > CriticalCap {
		s.Overall = CriticalCap
	}
	return s, ds
}

// Mark is the traffic light of a score.
func Mark(s int) string {
	switch {
	case s < 50:
		return "🔴"
	case s < 80:
		return "🟡"
	}
	return "🟢"
}
