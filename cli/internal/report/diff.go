package report

import (
	"fmt"
	"strings"

	"assayer/internal/gas"
	"assayer/internal/rules"
)

// FuncDelta compares one function between two reports.
type FuncDelta struct {
	Name     string  `json:"name"`
	OldClass string  `json:"oldClass,omitempty"`
	NewClass string  `json:"newClass,omitempty"`
	OldGas   int64   `json:"oldGas,omitempty"`
	NewGas   int64   `json:"newGas,omitempty"`
	N        int     `json:"n,omitempty"`
	Pct      float64 `json:"pct"`
	Note     string  `json:"note,omitempty"` // new | removed | n changed
}

// Diff is the comparison of two reports.
type Diff struct {
	Old, New     *Report
	Funcs        []FuncDelta
	NewFindings  []rules.Finding
	GoneFindings []rules.Finding
	Regressions  []string
}

func findingKey(f rules.Finding) string { return f.Rule + "|" + f.Func + "|" + f.Code }

// Compare diffs old and new. A regression is: a function whose gas grew more
// than maxPct percent at the same n, a complexity class that got worse, a new
// critical or high finding, or a lower overall score.
func Compare(old, cur *Report, maxPct float64) *Diff {
	d := &Diff{Old: old, New: cur}
	oldF := map[string]gas.Result{}
	for _, f := range old.Funcs {
		oldF[f.Name] = f
	}
	seen := map[string]bool{}
	for _, f := range cur.Funcs {
		seen[f.Name] = true
		o, ok := oldF[f.Name]
		fd := FuncDelta{Name: f.Name, NewClass: f.Class, NewGas: f.GasAtMaxN, N: f.MaxN}
		switch {
		case !ok:
			fd.Note = "new"
		case o.MaxN != f.MaxN:
			fd.OldClass, fd.OldGas, fd.Note = o.Class, o.GasAtMaxN, "n changed"
		default:
			fd.OldClass, fd.OldGas = o.Class, o.GasAtMaxN
			if o.GasAtMaxN > 0 {
				fd.Pct = float64(f.GasAtMaxN-o.GasAtMaxN) * 100 / float64(o.GasAtMaxN)
			}
			if fd.Pct > maxPct {
				d.Regressions = append(d.Regressions, fmt.Sprintf("%s gas +%.1f%% at n=%d (limit +%.0f%%)", f.Name, fd.Pct, f.MaxN, maxPct))
			}
		}
		if ok && classRank(f.Class) > classRank(o.Class) {
			d.Regressions = append(d.Regressions, fmt.Sprintf("%s complexity %s → %s", f.Name, o.Class, f.Class))
		}
		d.Funcs = append(d.Funcs, fd)
	}
	for _, o := range old.Funcs {
		if !seen[o.Name] {
			d.Funcs = append(d.Funcs, FuncDelta{Name: o.Name, OldClass: o.Class, OldGas: o.GasAtMaxN, N: o.MaxN, Note: "removed"})
		}
	}
	oldK := map[string]int{}
	for _, f := range old.Findings {
		oldK[findingKey(f)]++
	}
	newK := map[string]int{}
	for _, f := range cur.Findings {
		newK[findingKey(f)]++
	}
	for _, f := range cur.Findings {
		k := findingKey(f)
		if oldK[k] > 0 {
			oldK[k]--
			continue
		}
		d.NewFindings = append(d.NewFindings, f)
		if rules.Rank(f.Severity) >= rules.Rank(rules.High) {
			d.Regressions = append(d.Regressions, fmt.Sprintf("new %s finding %s at %s", f.Severity, f.Rule, f.Loc()))
		}
	}
	for _, f := range old.Findings {
		k := findingKey(f)
		if newK[k] > 0 {
			newK[k]--
			continue
		}
		d.GoneFindings = append(d.GoneFindings, f)
	}
	if cur.Scores.Overall < old.Scores.Overall {
		d.Regressions = append(d.Regressions, fmt.Sprintf("overall score %d → %d", old.Scores.Overall, cur.Scores.Overall))
	}
	return d
}

func classRank(c string) int {
	return map[string]int{gas.O1: 1, gas.OLogN: 2, gas.ON: 3, gas.ONLogN: 4, gas.ON2: 5}[c]
}

// Arrow formats a percentage change as ▲/▼.
func Arrow(pct float64) string {
	switch {
	case pct > 0.05:
		return fmt.Sprintf("▲ +%.1f%%", pct)
	case pct < -0.05:
		return fmt.Sprintf("▼ %.1f%%", pct)
	}
	return "="
}

// Markdown renders the diff.
func (d *Diff) Markdown() string {
	var b strings.Builder
	name := d.New.PkgPath
	if d.Old.PkgPath != d.New.PkgPath {
		name = d.Old.PkgPath + " → " + d.New.PkgPath
	}
	fmt.Fprintf(&b, "# Assayer diff: `%s`\n\n", name)
	o, n := d.Old.Scores, d.New.Scores
	b.WriteString("| Score | Old | New |\n|---|---|---|\n")
	for _, row := range []struct {
		k    string
		a, c int
	}{{"Overall", o.Overall, n.Overall}, {"Security", o.Security, n.Security}, {"State", o.State, n.State},
		{"Cost", o.Cost, n.Cost}, {"Quality", o.Quality, n.Quality}} {
		fmt.Fprintf(&b, "| %s | %d | %d %s |\n", row.k, row.a, row.c, scoreArrow(row.a, row.c))
	}
	if len(d.Funcs) > 0 {
		b.WriteString("\n| Function | Complexity | Gas old | Gas new | Δ |\n|---|---|---|---|---|\n")
		var oldSum, newSum int64
		for _, f := range d.Funcs {
			delta := f.Note
			if delta == "" {
				delta = Arrow(f.Pct)
				oldSum += f.OldGas
				newSum += f.NewGas
			}
			cls := f.NewClass
			if f.OldClass != "" && f.OldClass != f.NewClass {
				cls = f.OldClass + " → " + f.NewClass
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", f.Name, cls, gasOrDash(f.OldGas), gasOrDash(f.NewGas), delta)
		}
		if oldSum > 0 {
			fmt.Fprintf(&b, "| **total** | | %s | %s | **%s** |\n", gas.Human(oldSum), gas.Human(newSum),
				Arrow(float64(newSum-oldSum)*100/float64(oldSum)))
		}
	}
	fmt.Fprintf(&b, "\nFindings: %d fixed, %d new.\n", len(d.GoneFindings), len(d.NewFindings))
	for _, f := range d.NewFindings {
		fmt.Fprintf(&b, "- new: %s %s at %s\n", f.Rule, f.Severity, f.Loc())
	}
	if len(d.Regressions) == 0 {
		b.WriteString("\n✅ No regression.\n")
	} else {
		b.WriteString("\n❌ Regressions:\n")
		for _, r := range d.Regressions {
			fmt.Fprintf(&b, "- %s\n", r)
		}
	}
	return b.String()
}

func gasOrDash(g int64) string {
	if g == 0 {
		return "—"
	}
	return gas.Human(g)
}

func scoreArrow(a, b int) string {
	switch {
	case b > a:
		return fmt.Sprintf("▲ +%d", b-a)
	case b < a:
		return fmt.Sprintf("▼ %d", b-a)
	}
	return ""
}
