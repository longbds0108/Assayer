package score

import (
	"testing"

	"assayer/internal/gas"
	"assayer/internal/rules"
)

func TestCompute(t *testing.T) {
	fs := []rules.Finding{
		{Rule: "AS-S03", Severity: rules.High, Category: rules.Security},
		{Rule: "AS-G02", Severity: rules.Medium, Category: rules.Cost},
		{Rule: "AS-Q03", Severity: rules.Low, Category: rules.Quality},
	}
	res := []gas.Result{
		{Name: "AddPost", Crossing: true, Class: gas.ON},                         // -15
		{Name: "TopAuthor", Class: gas.ON2, BreaksAtN: 1000, ProjectTo: 10000},   // -20, -20
		{Name: "Render:", Class: gas.ON, StorageClass: gas.ON, StorageBytes: 10}, // -8, state -15
		{Name: "Broken", Crossing: true, Class: gas.ON2, Err: "failed"},          // ignored
	}
	s, ds := Compute(fs, res)
	want := Scores{Security: 85, State: 85, Cost: 100 - 8 - 15 - 20 - 20 - 8, Quality: 97}
	want.Overall = 73 // round(.35*85 + .25*85 + .25*29 + .15*97) = round(72.8)
	if s != want {
		t.Errorf("got %+v, want %+v", s, want)
	}
	if len(ds) != 8 {
		t.Errorf("want 8 deductions, got %d: %+v", len(ds), ds)
	}
}

func TestCriticalCapAndFloor(t *testing.T) {
	var fs []rules.Finding
	fs = append(fs, rules.Finding{Rule: "AS-S01", Severity: rules.Critical, Category: rules.Security})
	s, _ := Compute(fs, nil)
	if s.Overall != CriticalCap || s.Security != 75 {
		t.Errorf("critical: %+v", s)
	}
	for i := 0; i < 10; i++ {
		fs = append(fs, rules.Finding{Rule: "AS-S01", Severity: rules.Critical, Category: rules.Security})
	}
	s, _ = Compute(fs, nil)
	if s.Security != 0 {
		t.Errorf("scores floor at 0, got %d", s.Security)
	}
}
