package report

import (
	"fmt"
	"strings"

	"assayer/internal/rules"
)

// Rule findings are advisory: they read the code and can be wrong. Measured
// gas is the authoritative output; it is a measurement and needs no grade.
//
// Confidence grades a rule by how often its findings were right on the
// current engine's held-out sample (docs/EVALUATION.md, counts generated
// into confidence_data.go):
//
//	high        at least 80% right, with at least 5 findings judged
//	medium      at least 50% right, with at least 3 judged
//	low         under 50% right, with at least 3 judged
//	unmeasured  fewer than 3 judged, or a different engine than the one evaluated
//	fact        quality checks (tests, README, doc comments): checks of fact
//
// Confidence is not part of the engine hash and never changes a finding,
// a score or the result hash sent to the board.
type Confidence struct {
	Level  string `json:"level"`
	Right  int    `json:"right,omitempty"`
	Judged int    `json:"judged,omitempty"`
	Sample string `json:"sample,omitempty"`
	Engine string `json:"engine,omitempty"`
}

// Confidence levels.
const (
	ConfHigh       = "high"
	ConfMedium     = "medium"
	ConfLow        = "low"
	ConfUnmeasured = "unmeasured"
	ConfFact       = "fact"
)

// ConfidenceOf grades one rule for the running engine.
func ConfidenceOf(rule string) Confidence {
	if strings.HasPrefix(rule, "AS-Q") || rules.Catalog[rule].Category == rules.Quality {
		return Confidence{Level: ConfFact}
	}
	if EngineHash() != confidenceEngine {
		return Confidence{Level: ConfUnmeasured}
	}
	c := heldOut[rule]
	out := Confidence{Right: c[0], Judged: c[1], Sample: confidenceSample, Engine: confidenceEngine}
	switch right, n := c[0], c[1]; {
	case n < 3:
		out.Level = ConfUnmeasured
	case 100*right >= 80*n && n >= 5:
		out.Level = ConfHigh
	case 100*right >= 50*n:
		out.Level = ConfMedium
	default:
		out.Level = ConfLow
	}
	return out
}

// Short is the level as one word for tables: high, medium, low, n/a, fact.
func (c Confidence) Short() string {
	if c.Level == ConfUnmeasured {
		return "n/a"
	}
	return c.Level
}

// Label is the full text shown next to a finding.
func (c Confidence) Label() string {
	switch c.Level {
	case ConfFact:
		return "check of fact"
	case ConfUnmeasured:
		if c.Judged > 0 {
			return fmt.Sprintf("advisory, confidence not measured (%d of %d right on held-out sample %s, too few to say)", c.Right, c.Judged, c.Sample)
		}
		return "advisory, confidence not measured (no findings on the held-out sample)"
	}
	return fmt.Sprintf("advisory, %s confidence (%d of %d right on held-out sample %s)", c.Level, c.Right, c.Judged, c.Sample)
}

// SetConfidence records the confidence of every rule that has a finding.
func (r *Report) SetConfidence() {
	if len(r.Findings) == 0 {
		r.Confidence = nil
		return
	}
	r.Confidence = map[string]Confidence{}
	for _, f := range r.Findings {
		r.Confidence[f.Rule] = ConfidenceOf(f.Rule)
	}
}
