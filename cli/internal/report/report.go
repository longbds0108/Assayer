// Package report holds the audit result and renders it as JSON, Markdown and
// the compact strings board.Submit takes.
package report

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"assayer/internal/gas"
	"assayer/internal/rules"
	"assayer/internal/score"
)

// Version of the tool, also sent to the board as "assayer/<Version>".
const Version = "0.1.0"

// GasInfo records how the cost was measured.
type GasInfo struct {
	Mode         string  `json:"mode"` // offline | chain
	Sizes        []int   `json:"sizes"`
	ProjectTo    int     `json:"projectTo"`
	MaxTxGas     int64   `json:"maxTxGas"`
	UgnotPerGas  float64 `json:"ugnotPerGas"`
	StoragePrice int64   `json:"storagePrice"`
	Remote       string  `json:"remote,omitempty"`
}

// Report is the full audit result (report.json).
type Report struct {
	Tool       string            `json:"tool"`
	Generated  string            `json:"generated,omitempty"`
	Target     string            `json:"target"`
	PkgPath    string            `json:"pkgpath"`
	Remote     string            `json:"remote,omitempty"`
	SourceHash string            `json:"sourceHash"`
	Files      []string          `json:"files"`
	Scores     score.Scores      `json:"scores"`
	Deductions []score.Deduction `json:"deductions"`
	Findings   []rules.Finding   `json:"findings"`
	Funcs      []gas.Result      `json:"funcs,omitempty"`
	Gas        *GasInfo          `json:"gas,omitempty"`
	Notes      []string          `json:"notes,omitempty"`
}

// ToolID is the tool string stored on chain.
func ToolID() string { return "assayer/" + Version }

// Load reads report.json.
func Load(path string) (*Report, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var r Report
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &r, nil
}

// JSON renders the report.
func (r *Report) JSON() []byte {
	b, _ := json.MarshalIndent(r, "", "  ")
	return append(b, '\n')
}

// Counts returns the number of findings per severity.
func (r *Report) Counts() map[string]int {
	c := map[string]int{}
	for _, f := range r.Findings {
		c[f.Severity]++
	}
	return c
}

// Summary is a one-line verdict, e.g. "🔴 34/100 · 2 critical, 3 high".
func (r *Report) Summary() string {
	c := r.Counts()
	var parts []string
	for _, s := range []string{rules.Critical, rules.High, rules.Medium, rules.Low} {
		if c[s] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", c[s], s))
		}
	}
	if len(parts) == 0 {
		parts = append(parts, "no findings")
	}
	return fmt.Sprintf("%s %d/100 · %s", score.Mark(r.Scores.Overall), r.Scores.Overall, strings.Join(parts, ", "))
}

// ---------------------------------------------------------------- markdown

// Markdown renders report.md.
func (r *Report) Markdown() string {
	var b strings.Builder
	name := r.PkgPath
	if name == "" {
		name = r.Target
	}
	fmt.Fprintf(&b, "# Assayer report: `%s`\n\n", name)
	if r.SourceHash == "" { // gas-only report (assayer gas)
		return b.String() + r.costMarkdown()
	}
	fmt.Fprintf(&b, "**%s**\n\n", r.Summary())
	fmt.Fprintf(&b, "| Overall | Security | State | Cost | Quality |\n|---|---|---|---|---|\n")
	s := r.Scores
	fmt.Fprintf(&b, "| %s **%d** | %s %d | %s %d | %s %d | %s %d |\n\n",
		score.Mark(s.Overall), s.Overall, score.Mark(s.Security), s.Security, score.Mark(s.State), s.State,
		score.Mark(s.Cost), s.Cost, score.Mark(s.Quality), s.Quality)
	fmt.Fprintf(&b, "Source sha256 `%s` · %s · %s\n\n", r.SourceHash, strings.Join(r.Files, ", "), r.Tool)

	b.WriteString(r.costMarkdown())

	if len(r.Findings) > 0 {
		b.WriteString("## Findings\n\n")
		cur := ""
		for _, f := range r.Findings {
			if f.Category != cur {
				cur = f.Category
				fmt.Fprintf(&b, "### %s\n\n", strings.Title(cur)) //nolint:staticcheck // ASCII category names
			}
			title := rules.Catalog[f.Rule].Title
			fmt.Fprintf(&b, "- **%s** `%s` %s · `%s`", f.Rule, f.Severity, title, f.Loc())
			if f.Verdict != "" {
				fmt.Fprintf(&b, " · _%s_", f.Verdict)
			}
			b.WriteString("\n")
			fmt.Fprintf(&b, "  %s", f.Message)
			if f.Note != "" {
				fmt.Fprintf(&b, " (%s)", f.Note)
			}
			b.WriteString("\n")
			if f.Code != "" {
				fmt.Fprintf(&b, "  ```go\n  %d: %s\n  ```\n", f.Line, f.Code)
			}
		}
		b.WriteString("\nRun `assayer explain <rule>` for the risk, the attacker's view and the fix.\n\n")
	}

	if len(r.Deductions) > 0 {
		b.WriteString("<details><summary>Score breakdown</summary>\n\n")
		b.WriteString("| Category | Points | Reason |\n|---|---|---|\n")
		for _, d := range r.Deductions {
			fmt.Fprintf(&b, "| %s | −%d | %s |\n", d.Category, d.Points, mdEscape(d.Reason))
		}
		fmt.Fprintf(&b, "\nOverall = %.2f·Security + %.2f·State + %.2f·Cost + %.2f·Quality; capped at %d when any finding is critical.\n\n</details>\n",
			score.WSecurity, score.WState, score.WCost, score.WQuality, score.CriticalCap)
	}
	for _, n := range r.Notes {
		fmt.Fprintf(&b, "\n> %s\n", n)
	}
	return b.String()
}

func mdEscape(s string) string { return strings.ReplaceAll(s, "|", "\\|") }

// ---------------------------------------------------------------- board

// Board limits (gno/r/assayer/board).
const (
	MaxFuncs    = 32
	MaxFindings = 64
	maxName     = 64
	maxFile     = 64
)

func clean(s string, n int) string {
	s = strings.NewReplacer("|", "/", ";", ",", "\n", " ").Replace(s)
	if len(s) > n {
		s = s[:n]
	}
	return s
}

// SubmitArgs returns the scores, funcs and findings strings of board.Submit,
// plus a warning when something had to be truncated.
func (r *Report) SubmitArgs() (scores, funcs, findings, warn string) {
	s := r.Scores
	scores = fmt.Sprintf("%d,%d,%d,%d,%d", s.Overall, s.Security, s.State, s.Cost, s.Quality)
	var fs []string
	for _, f := range r.Funcs {
		if f.Err != "" {
			continue
		}
		fs = append(fs, strings.Join([]string{clean(f.Name, maxName), f.Class, strconv.Itoa(f.MaxN),
			strconv.FormatInt(f.GasAtMaxN, 10), strconv.FormatInt(f.GasPerItem, 10), strconv.FormatInt(f.StorageBytes, 10)}, "|"))
	}
	if len(fs) > MaxFuncs {
		fs, warn = fs[:MaxFuncs], fmt.Sprintf("only the first %d functions are sent", MaxFuncs)
	}
	sorted := append([]rules.Finding(nil), r.Findings...)
	sort.SliceStable(sorted, func(i, j int) bool { return rules.Rank(sorted[i].Severity) > rules.Rank(sorted[j].Severity) })
	var ns []string
	for _, f := range sorted {
		ns = append(ns, strings.Join([]string{f.Rule, f.Severity, clean(f.File, maxFile), strconv.Itoa(f.Line)}, "|"))
	}
	if len(ns) > MaxFindings {
		ns = ns[:MaxFindings]
		warn = strings.TrimPrefix(warn+"; ", "; ") + fmt.Sprintf("only the %d most severe findings are sent", MaxFindings)
	}
	return scores, strings.Join(fs, ";"), strings.Join(ns, ";"), warn
}

func (r *Report) costMarkdown() string {
	var b strings.Builder
	if len(r.Funcs) > 0 {
		b.WriteString("## Measured cost\n\n")
		if r.Gas != nil {
			fmt.Fprintf(&b, "Mode **%s**, sizes %v, forecast to n = %s, gas limit %s.\n\n",
				r.Gas.Mode, r.Gas.Sizes, gas.Group(int64(r.Gas.ProjectTo)), gas.Human(r.Gas.MaxTxGas))
		}
		b.WriteString("| Function | Kind | Complexity | Gas @ n | Gas / extra item | Storage Δ | Fee @ n | Gas @ forecast | Breaks at n |\n")
		b.WriteString("|---|---|---|---|---|---|---|---|---|\n")
		for _, f := range r.Funcs {
			if f.Err != "" {
				fmt.Fprintf(&b, "| %s | %s | ? | — | — | — | — | — | %s |\n", f.Name, f.Kind(), mdEscape(f.Err))
				continue
			}
			breaks := "—"
			if f.BreaksAtN > 0 {
				breaks = "**~" + gas.Group(f.BreaksAtN) + "**"
				if f.Exceeds() {
					breaks += " ⚠"
				}
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s @ %d | %s | %+d B | %s ugnot | %s | %s |\n",
				f.Name, f.Kind(), f.Class, gas.Human(f.GasAtMaxN), f.MaxN, gas.Human(f.GasPerItem),
				f.StorageBytes, gas.Group(f.FeeUgnot), gas.Human(f.GasAtProjectTo), breaks)
		}
		b.WriteString("\n")
		for _, f := range r.Funcs {
			if f.Err == "" && f.BreaksAtN > 0 {
				fmt.Fprintf(&b, "- %s\n", f.Sentence())
			}
		}
		b.WriteString("\n")
	}

	return b.String()
}
