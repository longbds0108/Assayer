package rules

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"assayer/internal/source"
)

// Only trailing comments on code lines count; doc comments may mention rules.
var tagRe = regexp.MustCompile(`^\s*[^/\s].*//.*?\b(AS-[STGQ][0-9]{2})\b`)

// expected reads the `// AS-xxx` comments of a demo package: the answer key.
func expected(p *source.Package) []string {
	var out []string
	for _, f := range p.Sources() {
		for i, line := range strings.Split(f.Body, "\n") {
			if m := tagRe.FindStringSubmatch(line); m != nil {
				out = append(out, fmt.Sprintf("%s %s:%d", m[1], f.Name, i+1))
			}
		}
	}
	sort.Strings(out)
	return out
}

func got(fs []Finding) []string {
	var out []string
	for _, f := range fs {
		if f.Category == Quality {
			continue // package-level, not tagged in source
		}
		out = append(out, fmt.Sprintf("%s %s:%d", f.Rule, f.File, f.Line))
	}
	sort.Strings(out)
	return out
}

func load(t *testing.T, rel string) *source.Package {
	t.Helper()
	p, err := source.LoadDir(filepath.Join("..", "..", "..", rel))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// TestGolden: every demo must yield exactly the rules tagged in its comments.
func TestGolden(t *testing.T) {
	for _, dir := range []string{"demo/r/slowboard", "demo/r/leakyvault", "demo/r/fastboard",
		"gno/r/assayer/board", "gno/p/assayer/pager/v0", "gno/p/assayer/guard/v0"} {
		t.Run(dir, func(t *testing.T) {
			p := load(t, dir)
			fs, err := Analyze(p)
			if err != nil {
				t.Fatal(err)
			}
			want, have := expected(p), got(fs)
			if strings.Join(want, "\n") != strings.Join(have, "\n") {
				t.Errorf("findings mismatch\nwant:\n  %s\ngot:\n  %s", strings.Join(want, "\n  "), strings.Join(have, "\n  "))
				for _, f := range fs {
					t.Logf("%s %s %s: %s", f.Rule, f.Severity, f.Loc(), f.Message)
				}
			}
		})
	}
}

func TestSeverities(t *testing.T) {
	p := load(t, "demo/r/slowboard")
	fs, _ := Analyze(p)
	sev := map[string]string{}
	for _, f := range fs {
		sev[fmt.Sprintf("%s:%d", f.Rule, f.Line)] = f.Severity
	}
	cases := map[string]string{
		"AS-T01:19": High,   // slice
		"AS-T01:20": Medium, // map
		"AS-G04:56": High,
		"AS-G02:73": Medium,
		"AS-G03:74": Low,
	}
	for k, want := range cases {
		if sev[k] != want {
			t.Errorf("%s: severity %q, want %q", k, sev[k], want)
		}
	}
}

func TestQuality(t *testing.T) {
	has := func(fs []Finding, rule string) bool {
		for _, f := range fs {
			if f.Rule == rule {
				return true
			}
		}
		return false
	}
	slow, _ := Analyze(load(t, "demo/r/slowboard"))
	if !has(slow, "AS-Q01") || !has(slow, "AS-Q03") {
		t.Error("slowboard has no tests and no README: want AS-Q01 and AS-Q03")
	}
	board, _ := Analyze(load(t, "gno/r/assayer/board"))
	if has(board, "AS-Q01") || has(board, "AS-Q02") {
		t.Error("board has tests and doc comments")
	}
}

func TestEarlyExitLowersSeverity(t *testing.T) {
	src := `package x

var items []string

func Find(s string) bool {
	for _, it := range items {
		if it == s {
			return true
		}
	}
	return false
}

func Count() int {
	n := 0
	for i := 0; i < len(items); i++ {
		n++
	}
	return n
}
`
	p := &source.Package{Files: []source.File{{Name: "x.gno", Body: src}}, HasReadme: true}
	fs, err := Analyze(p)
	if err != nil {
		t.Fatal(err)
	}
	var g01 []Finding
	for _, f := range fs {
		if f.Rule == "AS-G01" {
			g01 = append(g01, f)
		}
	}
	if len(g01) != 2 {
		t.Fatalf("want 2 AS-G01, got %d", len(g01))
	}
	if g01[0].Line != 6 && g01[1].Line != 6 {
		t.Fatal("missing range loop finding")
	}
	for _, f := range g01 {
		if f.Line == 6 && (f.Severity != Low || f.Note == "") {
			t.Errorf("range with early return: got %s %q, want low with note", f.Severity, f.Note)
		}
		if f.Line == 16 && f.Severity != Medium {
			t.Errorf("len() loop in getter: got %s, want medium", f.Severity)
		}
	}
}

func TestCatalogCards(t *testing.T) {
	for _, id := range IDs() {
		r := Catalog[id]
		if r.Title == "" || r.Risk == "" || r.Fix == "" || r.Check == "" {
			t.Errorf("%s: incomplete card", id)
		}
	}
	if _, ok := Lookup("s03"); !ok {
		t.Error("Lookup should accept short, lower-case ids")
	}
	if len(IDs()) != 21 {
		t.Errorf("want 21 rules, got %d", len(IDs()))
	}
}

func TestS07OnlyForAddresses(t *testing.T) {
	src := `package x

import "errors"

var (
	errNotAdmin = errors.New("not admin")
	adminCount  = 3
	owner       = address("g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5")
)
`
	p := &source.Package{Files: []source.File{{Name: "x.gno", Body: src}}, HasReadme: true}
	fs, _ := Analyze(p)
	var hits []string
	for _, f := range fs {
		if f.Rule == "AS-S07" {
			hits = append(hits, f.Loc())
		}
	}
	if len(hits) != 1 || hits[0] != "x.gno:8" {
		t.Errorf("AS-S07 should only flag the address var, got %v", hits)
	}
}

func TestEntryPointsAndTaint(t *testing.T) {
	src := `package x

import "chain/banker"

var (
	total    int64
	balances = map[string]int64{}
)

// Drain reaches SendCoins through a helper.
func Drain(cur realm, to address) {
	pay(cur, to)
}

func pay(cur realm, to address) {
	b := banker.NewBanker(banker.BankerTypeRealmSend, cur)
	b.SendCoins(cur.Address(), to, b.GetCoins(cur.Address()))
}

// Leave adjusts an aggregate from stored values only.
func Leave(cur realm, key string) {
	total -= balances[key]
}

// Take subtracts a caller-supplied amount.
func Take(cur realm, key string, amount int64) {
	balances[key] = balances[key] - amount
}
`
	p := &source.Package{Files: []source.File{{Name: "x.gno", Body: src}}, HasReadme: true}
	fs, _ := Analyze(p)
	got := map[string]bool{}
	for _, f := range fs {
		got[fmt.Sprintf("%s:%d", f.Rule, f.Line)] = true
		if f.Rule == "AS-S01" && f.Severity != High {
			t.Errorf("SendCoins reached through a helper should be high, got %s", f.Severity)
		}
	}
	if !got["AS-S01:11"] {
		t.Error("Drain reaches SendCoins via pay: want AS-S01 at the exported entry point")
	}
	if got["AS-S01:15"] {
		t.Error("unexported helper pay is not an entry point")
	}
	if got["AS-S03:22"] {
		t.Error("subtracting a stored value is bookkeeping, not a caller-controlled amount")
	}
	if !got["AS-S03:27"] {
		t.Errorf("caller-supplied amount subtracted without check: want AS-S03, got %v", got)
	}
}
