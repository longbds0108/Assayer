package report

import (
	"strings"
	"testing"
)

// The held-out counts must describe the engine that runs: a new engine has no
// held-out evidence until it is evaluated on a new sample (docs/EVALUATION.md).
func TestConfidenceIsForTheCurrentEngine(t *testing.T) {
	if EngineHash() != confidenceEngine {
		t.Fatalf("confidence_data.go grades engine %s, but the engine is %s: evaluate the new engine on a new held-out sample, then run docs/evaluation/confidence.py",
			confidenceEngine, EngineHash())
	}
}

func TestConfidenceLevels(t *testing.T) {
	saved := heldOut
	defer func() { heldOut = saved }()
	heldOut = map[string][2]int{
		"AS-T01": {11, 12}, // 92%, 12 judged
		"AS-G01": {4, 4},   // 100%, but only 4 judged
		"AS-G02": {4, 6},   // 67%
		"AS-S09": {0, 3},   // 0%
		"AS-S04": {1, 2},   // too few
	}
	for rule, want := range map[string]string{
		"AS-T01": ConfHigh, "AS-G01": ConfMedium, "AS-G02": ConfMedium, "AS-S09": ConfLow,
		"AS-S04": ConfUnmeasured, "AS-S06": ConfUnmeasured, "AS-Q01": ConfFact,
	} {
		if got := ConfidenceOf(rule).Level; got != want {
			t.Errorf("%s: level %s, want %s", rule, got, want)
		}
	}
	if l := ConfidenceOf("AS-T01").Label(); l != "advisory, high confidence (11 of 12 right on held-out sample E)" {
		t.Error(l)
	}
	if l := ConfidenceOf("AS-Q01").Label(); l != "check of fact" {
		t.Error(l)
	}
}

// Confidence is a label: it must not change what the board fingerprints.
func TestConfidenceLeavesTheResultAlone(t *testing.T) {
	r := sample()
	s1, f1, n1, _ := r.SubmitArgs()
	r.SetConfidence()
	if len(r.Confidence) == 0 {
		t.Fatal("no confidence recorded")
	}
	s2, f2, n2, _ := r.SubmitArgs()
	if s1 != s2 || f1 != f2 || n1 != n2 {
		t.Error("SetConfidence changed the board arguments")
	}
}

func TestMarkdownPutsGasFirstAndFindingsAsAdvisory(t *testing.T) {
	r := sample()
	r.SourceHash = "abc"
	r.SetConfidence()
	md := r.Markdown()
	gas, adv := strings.Index(md, "## Measured gas (authoritative)"), strings.Index(md, "## Advisory findings")
	if gas < 0 || adv < 0 || gas > adv {
		t.Fatalf("want the measured gas before the advisory findings:\n%s", md)
	}
	if !strings.Contains(md, "· advisory, ") {
		t.Errorf("findings carry no confidence label:\n%s", md)
	}
}
