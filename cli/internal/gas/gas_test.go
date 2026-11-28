package gas

import (
	"math"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"assayer/internal/chain"
	"assayer/internal/source"
)

func TestFitClasses(t *testing.T) {
	ns := []int{10, 50, 100, 200, 400}
	gen := func(f func(n float64) float64) []float64 {
		ys := make([]float64, len(ns))
		for i, n := range ns {
			ys[i] = f(float64(n))
		}
		return ys
	}
	cases := []struct {
		name string
		f    func(n float64) float64
		want string
	}{
		{"constant", func(n float64) float64 { return 50000 }, O1},
		{"tiny slope is O(1)", func(n float64) float64 { return 50000 + n }, O1},
		{"log", func(n float64) float64 { return 20000 + 9000*math.Log2(n) }, OLogN},
		{"linear", func(n float64) float64 { return 30000 + 2000*n }, ON},
		// SPEC 4.3: a simpler model within 0.01 R² wins. A straight line fits
		// n·log n with R² > 0.99 over any practical size range, so clean
		// n·log n data is reported as the more conservative-looking O(n).
		{"nlogn reads as linear", func(n float64) float64 { return 30000 + 300*n*math.Log2(n) }, ON},
		{"quadratic", func(n float64) float64 { return 30000 + 800*n + 600*n*n }, ON2},
	}
	for _, c := range cases {
		got := FitPoints(ns, gen(c.f))
		if got.Class != c.want {
			t.Errorf("%s: got %s (r2 %.4f), want %s", c.name, got.Class, got.R2, c.want)
		}
	}
	if FitPoints([]int{1, 2}, []float64{1, 2}).Class != OUnk {
		t.Error("two points cannot be fitted")
	}
}

func TestBreakingN(t *testing.T) {
	f := Fit{Class: ON, A: 1000, B: 2000}
	n := breakingN(f, 3_000_000_000)
	if f.At(float64(n)) <= 3e9 || f.At(float64(n-1)) > 3e9 {
		t.Fatalf("breakingN %d is not the smallest n above the limit", n)
	}
	if breakingN(Fit{Class: ON, A: 1, B: -1}, 10) != 0 {
		t.Error("decreasing cost never breaks")
	}
}

func TestLiteral(t *testing.T) {
	v := Vars{I: 7, N: 10}
	cases := []struct{ tmpl, typ, loop, want string }{
		{"seed post number {i}", "string", "i", `"seed post number " + strconv.Itoa(i)`},
		{"bench {n}", "string", "", `"bench 10"`},
		{"{mid}", "int", "", "5"},
		{"{last}", "int64", "", "9"},
		{"{i}", "int64", "i", "int64(i)"},
		{"{i}", "int", "i", "i"},
		{"g1abc", "address", "", `address("g1abc")`},
		{"", "string", "", `""`},
	}
	for _, c := range cases {
		got, _ := Literal(c.tmpl, c.typ, v, c.loop)
		if got != c.want {
			t.Errorf("Literal(%q, %s): got %s, want %s", c.tmpl, c.typ, got, c.want)
		}
	}
	if Expand("x {i} {n} {mid} {last}", v) != "x 7 10 5 9" {
		t.Error("Expand")
	}
}

const sampleOutput = `=== RUN   ./z_assayer_s10_filetest.gno
--- PASS: ./z_assayer_s10_filetest.gno (elapsed: 0.01s, gas: 957549, storage: gno.land/r/demo/slowboard:+5679b)
=== RUN   ./z_assayer_c0_10_filetest.gno
--- PASS: ./z_assayer_c0_10_filetest.gno (elapsed: 0.01s, gas: 1005525, storage: gno.land/r/assayer/bench:+10b gno.land/r/demo/slowboard:+6204b)
=== RUN   ./z_assayer_c1_10_filetest.gno
--- FAIL: ./z_assayer_c1_10_filetest.gno (elapsed: 0.01s, gas: 960000)
panic: no such post
    stack...
=== RUN   ./z_assayer_c2_10_filetest.gno
--- PASS: ./z_assayer_c2_10_filetest.gno (elapsed: 0.01s, gas: 990000)
`

func TestParseGnoTest(t *testing.T) {
	res := ParseGnoTest(sampleOutput, "gno.land/r/demo/slowboard")
	if len(res) != 4 {
		t.Fatalf("want 4 results, got %d", len(res))
	}
	if r := res["z_assayer_c0_10_filetest.gno"]; r.Gas != 1005525 || r.Storage != 6204 {
		t.Errorf("c0: %+v (other realms' storage must be ignored)", r)
	}
	if r := res["z_assayer_c1_10_filetest.gno"]; !strings.Contains(r.Err, "no such post") {
		t.Errorf("c1 error not captured: %q", r.Err)
	}
	if r := res["z_assayer_c2_10_filetest.gno"]; r.Storage != 0 || r.Err != "" {
		t.Errorf("c2: %+v", r)
	}
}

func TestParseTx(t *testing.T) {
	out := `GAS WANTED: 50000000
GAS USED:   123456
HEIGHT:     0
EVENTS:     []
STORAGE DELTA:  512 bytes
STORAGE FEE:    51200ugnot
TOTAL TX COST:  1051200ugnot
INFO:       estimated gas usage: 123456, gas fee: 130ugnot, current gas price: 1ugnot/1000gas
`
	r, err := chain.ParseTx(out)
	if err != nil {
		t.Fatal(err)
	}
	if r.GasUsed != 123456 || r.StorageDelta != 512 || r.StorageFee != "51200ugnot" || r.GasWanted != 50000000 {
		t.Errorf("%+v", r)
	}
	if _, err := chain.ParseTx("Error: out of gas"); err == nil {
		t.Error("missing GAS USED must be an error")
	}
}

func slowboard(t *testing.T) (*Config, *Target) {
	t.Helper()
	cfg, err := Load(filepath.Join("..", "..", "..", "demo", "bench", "slowboard.json"))
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := source.LoadDir(cfg.SourceDir())
	if err != nil {
		t.Fatal(err)
	}
	tg, err := NewTarget(pkg.PkgPath, pkg)
	if err != nil {
		t.Fatal(err)
	}
	return cfg, tg
}

func TestFiletests(t *testing.T) {
	cfg, tg := slowboard(t)
	files, err := Filetests(cfg, tg)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(cfg.Sizes)*(1+len(cfg.Calls)) {
		t.Fatalf("got %d files", len(files))
	}
	addPost := files[callFile(0, 100)]
	for _, want := range []string{
		`target "gno.land/r/demo/slowboard"`,
		`for i := 0; i < 100; i++ {`,
		`target.AddPost(cross(cur), "seed post number " + strconv.Itoa(i))`,
		`target.AddPost(cross(cur), "bench 100")`,
	} {
		if !strings.Contains(addPost, want) {
			t.Errorf("AddPost filetest lacks %q:\n%s", want, addPost)
		}
	}
	if !strings.Contains(files[callFile(1, 100)], "target.Like(cross(cur), 50)") {
		t.Error("Like should be called with {mid}=50")
	}
	if !strings.Contains(files[callFile(2, 100)], "target.TopAuthor()") {
		t.Error("TopAuthor is not crossing")
	}
	if !strings.Contains(files[callFile(3, 100)], `target.Render("")`) {
		t.Error("render call")
	}
}

func TestAnalyzeWithFakeRunner(t *testing.T) {
	cfg, tg := slowboard(t)
	lin := func(a, b int64) []Point {
		var ps []Point
		for _, n := range cfg.Sizes {
			ps = append(ps, Point{N: n, Gas: a + b*int64(n), Storage: 530})
		}
		return ps
	}
	quad := func() []Point {
		var ps []Point
		for _, n := range cfg.Sizes {
			ps = append(ps, Point{N: n, Gas: 10000 + 500*int64(n*n)})
		}
		return ps
	}
	r := FakeRunner{Series: []Series{
		{Name: "AddPost", Crossing: true, Points: lin(30000, 2000)},
		{Name: "TopAuthor", Points: quad()},
	}}
	series, _ := r.Run(cfg, tg)
	res := Analyze(cfg, series)
	if res[0].Class != ON || res[0].GasPerItem != 2000 || res[0].StorageClass != O1 {
		t.Errorf("AddPost: %+v", res[0])
	}
	if res[0].BreaksAtN != (3_000_000_000-30000)/2000+1 {
		t.Errorf("AddPost breaks at %d", res[0].BreaksAtN)
	}
	if res[1].Class != ON2 || !res[1].Exceeds() {
		t.Errorf("TopAuthor: %+v", res[1])
	}
	if !strings.Contains(res[1].Sentence(), "would no longer be queried") || !strings.Contains(res[1].Sentence(), "extrapolated") {
		t.Error(res[1].Sentence())
	}
}

// TestOfflineSlowboard runs the real offline pipeline when gno is installed.
func TestOfflineSlowboard(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	if _, err := exec.LookPath("gno"); err != nil {
		t.Skip("gno not on PATH")
	}
	cfg, tg := slowboard(t)
	cfg.Sizes = []int{5, 20, 40, 80}
	series, err := GnoTestRunner{}.Run(cfg, tg)
	if err != nil {
		t.Fatal(err)
	}
	res := Analyze(cfg, series)
	byName := map[string]Result{}
	for _, r := range res {
		byName[r.Name] = r
		t.Logf("%-10s %-8s %v", r.Name, r.Class, r.Points)
		if r.Err != "" {
			t.Errorf("%s: %s", r.Name, r.Err)
		}
	}
	if c := byName["AddPost"].Class; c != ON && c != ONLogN {
		t.Errorf("AddPost on a slice should grow linearly, got %s", c)
	}
	if c := byName["TopAuthor"].Class; c != ON2 {
		t.Errorf("TopAuthor nested loop should be O(n^2), got %s", c)
	}
}

// A workload where every setup iteration is a new user who registers and
// posts, and the measured call comes from the first user or a fresh one.
func TestFiletestsDistinctCallers(t *testing.T) {
	cfg, tg := slowboard(t)
	cfg.Setup = Setup{Callers: "distinct", Steps: []Step{
		{Func: "AddPost", Args: []string{"post by {caller}"}},
		{Func: "Like", Args: []string{"{i}"}},
	}}
	cfg.Before = []Step{{Func: "SetTitle", Args: []string{"bench"}}}
	cfg.Calls = []Call{{Func: "AddPost", Caller: "first", Args: []string{"again {caller}"}}, {Func: "AddPost", Caller: "fresh", Args: []string{"new"}}}
	if err := cfg.validate(); err != nil {
		t.Fatal(err)
	}
	files, err := Filetests(cfg, tg)
	if err != nil {
		t.Fatal(err)
	}
	first, fresh := files[callFile(0, 50)], files[callFile(1, 50)]
	for _, want := range []string{
		`target.SetTitle(cross(cur), "bench")`,
		`caller = chain.PackageAddress("assayer/bench/caller/" + strconv.Itoa(i))`,
		`target.AddPost(cross(cur), "post by " + caller.String())`,
		`target.Like(cross(cur), i)`,
		`caller = chain.PackageAddress("assayer/bench/caller/" + "0")`,
		`target.AddPost(cross(cur), "again " + caller.String())`,
	} {
		if !strings.Contains(first, want) {
			t.Errorf("filetest lacks %q:\n%s", want, first)
		}
	}
	if !strings.Contains(fresh, `chain.PackageAddress("assayer/bench/caller/" + "fresh")`) {
		t.Errorf("fresh caller:\n%s", fresh)
	}
	// The legacy single-caller form is unchanged byte for byte.
	plain, ptg := slowboard(t)
	pf, _ := Filetests(plain, ptg)
	if strings.Contains(pf[callFile(0, 50)], "chain.PackageAddress") {
		t.Error("single-caller configs must keep the old filetest form")
	}
	// Chain mode refuses what it cannot sign.
	if _, err := (GnokeyRunner{}).Run(cfg, tg); err == nil || !strings.Contains(err.Error(), "offline") {
		t.Errorf("chain mode: %v", err)
	}
	bad := *cfg
	bad.Calls = []Call{{Func: "AddPost", Caller: "first", Args: []string{"x"}}}
	bad.Setup = Setup{Func: "AddPost", Args: []string{"x"}}
	if err := bad.validate(); err == nil {
		t.Error(`caller "first" without distinct callers must be rejected`)
	}
}

func TestWorkloadRoundTrip(t *testing.T) {
	cfg, _ := slowboard(t)
	w := cfg.Workload()
	back, err := FromWorkload(cfg.PkgPath, w)
	if err != nil {
		t.Fatal(err)
	}
	if string(back.Workload()) != string(w) {
		t.Fatalf("round trip changed the workload:\n%s\n%s", w, back.Workload())
	}
	if strings.Contains(string(w), `"dir"`) || strings.Contains(string(w), `"key"`) {
		t.Errorf("machine fields leaked into the workload: %s", w)
	}
}
