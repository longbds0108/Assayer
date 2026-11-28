package report

import (
	"strings"
	"testing"

	"assayer/internal/gas"
	"assayer/internal/rules"
	"assayer/internal/score"
)

func sample() *Report {
	return &Report{
		Tool: ToolID(), PkgPath: "gno.land/r/demo/slowboard", SourceHash: strings.Repeat("a", 64),
		Scores: score.Scores{Overall: 64, Security: 92, State: 61, Cost: 11, Quality: 89},
		Findings: []rules.Finding{
			{Rule: "AS-G03", Severity: rules.Low, Category: rules.Cost, File: "board.gno", Line: 74, Func: "Render", Code: "out += x"},
			{Rule: "AS-G04", Severity: rules.High, Category: rules.Cost, File: "board.gno", Line: 56, Func: "TopAuthor", Code: "for"},
		},
		Funcs: []gas.Result{
			{Name: "AddPost", Crossing: true, Class: gas.ON, MaxN: 400, GasAtMaxN: 759381, GasPerItem: 1825, StorageBytes: 538},
			{Name: "Render:", Class: gas.ON, MaxN: 400, GasAtMaxN: 117476163, GasPerItem: 294670},
			{Name: "Broken", Err: "call failed"},
		},
	}
}

func TestSubmitArgs(t *testing.T) {
	scores, funcs, findings, warn := sample().SubmitArgs()
	if scores != "64,92,61,11,89" {
		t.Error(scores)
	}
	if funcs != "AddPost|O(n)|400|759381|1825|538;Render:|O(n)|400|117476163|294670|0" {
		t.Error(funcs)
	}
	// most severe first
	if findings != "AS-G04|high|board.gno|56;AS-G03|low|board.gno|74" {
		t.Error(findings)
	}
	if warn != "" {
		t.Error(warn)
	}
}

func TestSubmitArgsTruncates(t *testing.T) {
	r := sample()
	for i := 0; i < 70; i++ {
		r.Findings = append(r.Findings, rules.Finding{Rule: "AS-Q02", Severity: rules.Low, File: "a|b;c.gno", Line: i})
	}
	_, _, findings, warn := r.SubmitArgs()
	if n := len(strings.Split(findings, ";")); n != MaxFindings {
		t.Errorf("want %d findings, got %d", MaxFindings, n)
	}
	if !strings.Contains(warn, "most severe") || strings.Contains(findings, "a|b") {
		t.Errorf("warn %q, separators must be cleaned", warn)
	}
}

func TestCompare(t *testing.T) {
	old := sample()
	cur := sample()
	cur.Funcs[0].GasAtMaxN = 702107 // -7.5%
	cur.Funcs[1].GasAtMaxN = 2170000
	cur.Funcs[1].Class = gas.OLogN
	cur.Findings = cur.Findings[:1] // G04 fixed
	cur.Scores.Overall = 90
	d := Compare(old, cur, 10)
	if len(d.Regressions) != 0 || len(d.GoneFindings) != 1 {
		t.Errorf("improvement flagged: %+v", d.Regressions)
	}
	if !strings.Contains(d.Markdown(), "▼ -98.2%") {
		t.Error(d.Markdown())
	}
	// Now the reverse is a regression on every axis.
	d = Compare(cur, old, 10)
	joined := strings.Join(d.Regressions, "\n")
	for _, want := range []string{"Render: gas +", "complexity O(log n) → O(n)", "new high finding AS-G04", "overall score 90 → 64"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing regression %q in:\n%s", want, joined)
		}
	}
}

func TestMarkdown(t *testing.T) {
	md := sample().Markdown()
	for _, want := range []string{"🟡 64/100", "AS-G04", "board.gno:56", "| AddPost | tx | O(n) |", "call failed"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q", want)
		}
	}
}
