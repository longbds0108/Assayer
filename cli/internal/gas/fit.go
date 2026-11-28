package gas

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Complexity classes, simplest first.
const (
	O1     = "O(1)"
	OLogN  = "O(log n)"
	ON     = "O(n)"
	ONLogN = "O(n log n)"
	ON2    = "O(n^2)"
	OUnk   = "?"
)

type model struct {
	class string
	f     func(n float64) float64
}

func lg(n float64) float64 { return math.Log2(math.Max(n, 1)) }

var models = []model{
	{OLogN, lg},
	{ON, func(n float64) float64 { return n }},
	{ONLogN, func(n float64) float64 { return n * lg(n) }},
	{ON2, func(n float64) float64 { return n * n }},
}

func modelOf(class string) (model, bool) {
	for _, m := range models {
		if m.class == class {
			return m, true
		}
	}
	return model{}, false
}

// Fit is a fitted cost model: y = A + B·f(n).
type Fit struct {
	Class string  `json:"class"`
	A     float64 `json:"a"`
	B     float64 `json:"b"`
	R2    float64 `json:"r2"`
}

// At predicts y at n.
func (f Fit) At(n float64) float64 {
	if m, ok := modelOf(f.Class); ok {
		return f.A + f.B*m.f(n)
	}
	return f.A
}

// leastSquares fits y = a + b·x.
func leastSquares(xs, ys []float64) (a, b, r2 float64) {
	n := float64(len(xs))
	var sx, sy, sxx, sxy float64
	for i := range xs {
		sx += xs[i]
		sy += ys[i]
		sxx += xs[i] * xs[i]
		sxy += xs[i] * ys[i]
	}
	den := n*sxx - sx*sx
	if den == 0 {
		return sy / n, 0, 0
	}
	b = (n*sxy - sx*sy) / den
	a = (sy - b*sx) / n
	mean := sy / n
	var ssTot, ssRes float64
	for i := range xs {
		d := ys[i] - mean
		ssTot += d * d
		e := ys[i] - (a + b*xs[i])
		ssRes += e * e
	}
	if ssTot == 0 {
		return a, b, 1
	}
	return a, b, 1 - ssRes/ssTot
}

// FitPoints picks the complexity class of ys over ns:
//  1. fit y = a + b·f(n) for f in {log n, n, n log n, n²} and keep the best R²;
//  2. a simpler model within 0.01 of the best R² wins;
//  3. if b ≤ 0 or b·f(nmax) < 5% of a, the cost is O(1).
func FitPoints(ns []int, ys []float64) Fit {
	if len(ns) < 3 || len(ns) != len(ys) {
		return Fit{Class: OUnk}
	}
	allEqual := true
	for _, y := range ys[1:] {
		if y != ys[0] {
			allEqual = false
		}
	}
	mean := 0.0
	for _, y := range ys {
		mean += y
	}
	mean /= float64(len(ys))
	if allEqual {
		return Fit{Class: O1, A: ys[0], R2: 1}
	}
	fits := make([]Fit, len(models))
	best := math.Inf(-1)
	for i, m := range models {
		xs := make([]float64, len(ns))
		for j, n := range ns {
			xs[j] = m.f(float64(n))
		}
		a, b, r2 := leastSquares(xs, ys)
		fits[i] = Fit{Class: m.class, A: a, B: b, R2: r2}
		if r2 > best {
			best = r2
		}
	}
	chosen := fits[len(fits)-1]
	for _, f := range fits {
		if f.R2 >= best-0.01 {
			chosen = f
			break
		}
	}
	m, _ := modelOf(chosen.Class)
	nmax := float64(ns[len(ns)-1])
	if chosen.B <= 0 || (chosen.A > 0 && chosen.B*m.f(nmax) < 0.05*chosen.A) {
		return Fit{Class: O1, A: mean, R2: chosen.R2}
	}
	return chosen
}

// Result is the analysis of one measured call.
type Result struct {
	Name     string  `json:"name"`
	Crossing bool    `json:"crossing"`
	Render   bool    `json:"render,omitempty"`
	Points   []Point `json:"points,omitempty"`
	Fit      Fit     `json:"fit"`
	Class    string  `json:"class"`

	MaxN         int    `json:"maxN"`
	GasAtMaxN    int64  `json:"gasAtMaxN"`
	GasPerItem   int64  `json:"gasPerItem"`   // marginal gas per extra item at MaxN
	StorageBytes int64  `json:"storageBytes"` // storage delta of one call at MaxN
	StorageClass string `json:"storageClass"`
	FeeUgnot     int64  `json:"feeUgnot"` // gas fee + storage fee of one call at MaxN

	ProjectTo      int   `json:"projectTo"`
	GasAtProjectTo int64 `json:"gasAtProjectTo"`
	MaxTxGas       int64 `json:"maxTxGas"`
	BreaksAtN      int64 `json:"breaksAtN,omitempty"` // smallest n whose call exceeds MaxTxGas; 0 = never

	Err string `json:"error,omitempty"`
}

// Kind is "tx" for crossing functions and "query" for getters and Render.
func (r Result) Kind() string {
	if r.Crossing {
		return "tx"
	}
	return "query"
}

// Exceeds reports whether the forecast crosses MaxTxGas by ProjectTo.
func (r Result) Exceeds() bool { return r.BreaksAtN > 0 && r.BreaksAtN <= int64(r.ProjectTo) }

// Analyze fits every series and computes forecasts.
func Analyze(cfg *Config, series []Series) []Result {
	var out []Result
	for _, s := range series {
		r := Result{Name: s.Name, Crossing: s.Crossing, Render: s.Render, Points: s.Points, Err: s.Err,
			ProjectTo: cfg.ProjectTo, MaxTxGas: cfg.MaxTxGas, Class: OUnk}
		if len(s.Points) < 3 {
			if r.Err == "" {
				r.Err = "fewer than 3 measurements"
			}
			out = append(out, r)
			continue
		}
		pts := append([]Point(nil), s.Points...)
		sort.Slice(pts, func(i, j int) bool { return pts[i].N < pts[j].N })
		ns := make([]int, len(pts))
		gs := make([]float64, len(pts))
		ss := make([]float64, len(pts))
		for i, p := range pts {
			ns[i], gs[i], ss[i] = p.N, float64(p.Gas), float64(p.Storage)
		}
		r.Fit = FitPoints(ns, gs)
		r.Class = r.Fit.Class
		last := pts[len(pts)-1]
		r.MaxN, r.GasAtMaxN, r.StorageBytes = last.N, last.Gas, last.Storage
		if r.Class != O1 {
			r.GasPerItem = int64(math.Round(r.Fit.At(float64(last.N)) - r.Fit.At(float64(last.N-1))))
		}
		r.StorageClass = FitPoints(ns, ss).Class
		r.FeeUgnot = int64(math.Ceil(float64(last.Gas)*cfg.UgnotPerGas)) + max64(last.Storage, 0)*cfg.StoragePrice
		if r.Class == O1 {
			r.GasAtProjectTo = last.Gas
		} else {
			r.GasAtProjectTo = int64(math.Round(r.Fit.At(float64(cfg.ProjectTo))))
			r.BreaksAtN = breakingN(r.Fit, cfg.MaxTxGas)
		}
		out = append(out, r)
	}
	return out
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// breakingN is the smallest n with predicted gas above limit (0 if never).
func breakingN(f Fit, limit int64) int64 {
	if f.B <= 0 {
		return 0
	}
	const hi = int64(1e12)
	if f.At(float64(hi)) <= float64(limit) {
		return 0
	}
	lo, h := int64(0), hi
	for lo < h {
		mid := lo + (h-lo)/2
		if f.At(float64(mid)) > float64(limit) {
			h = mid
		} else {
			lo = mid + 1
		}
	}
	return lo
}

// Sentence is the one-line forecast for a result, e.g.
// "AddPost stops fitting in a block after about 1,234,567 items".
func (r Result) Sentence() string {
	if r.Err != "" {
		return fmt.Sprintf("%s: not measured (%s)", r.Name, r.Err)
	}
	if r.BreaksAtN == 0 {
		return fmt.Sprintf("%s is %s: %s gas at n=%d, no gas-limit risk.", r.Name, r.Class, Human(r.GasAtMaxN), r.MaxN)
	}
	verb := "be called"
	if !r.Crossing {
		verb = "be queried"
	}
	return fmt.Sprintf("%s is %s: %s gas at n=%d, ~%s gas per extra item; extrapolated from the measured sizes, it would no longer %s after about %s items (limit %s gas, same workload).",
		r.Name, r.Class, Human(r.GasAtMaxN), r.MaxN, Human(r.GasPerItem), verb, Group(r.BreaksAtN), Human(r.MaxTxGas))
}

// Human formats gas as 1.2k / 3.4M / 5.6B.
func Human(g int64) string {
	f := float64(g)
	switch {
	case math.Abs(f) >= 1e9:
		return trim(fmt.Sprintf("%.2f", f/1e9)) + "B"
	case math.Abs(f) >= 1e6:
		return trim(fmt.Sprintf("%.2f", f/1e6)) + "M"
	case math.Abs(f) >= 1e3:
		return trim(fmt.Sprintf("%.1f", f/1e3)) + "k"
	}
	return fmt.Sprintf("%d", g)
}

func trim(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// Group formats 1234567 as "1,234,567".
func Group(n int64) string {
	s := fmt.Sprintf("%d", n)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// Check compares a forecast with a measurement at a size beyond the fitted
// range: how far the model was off when the state really got that big.
type Check struct {
	Name      string  `json:"name"`
	N         int     `json:"n"`
	Predicted int64   `json:"predicted"`
	Measured  int64   `json:"measured"`
	ErrPct    float64 `json:"errPct"` // (predicted - measured) / measured · 100
	Err       string  `json:"error,omitempty"`
}

// CheckForecast measures every call again at sizes (larger than the fitted
// ones) and compares each measurement with what base predicted for it.
func CheckForecast(r Runner, cfg *Config, t *Target, base []Result, sizes []int) ([]Check, error) {
	c := *cfg
	c.Sizes = sizes
	series, err := r.Run(&c, t)
	if err != nil {
		return nil, err
	}
	fits := map[string]Fit{}
	for _, b := range base {
		fits[b.Name] = b.Fit
	}
	var out []Check
	for _, s := range series {
		f, ok := fits[s.Name]
		if !ok {
			continue
		}
		if s.Err != "" && len(s.Points) == 0 {
			out = append(out, Check{Name: s.Name, Err: s.Err})
			continue
		}
		for _, p := range s.Points {
			pred := int64(math.Round(f.At(float64(p.N))))
			ch := Check{Name: s.Name, N: p.N, Predicted: pred, Measured: p.Gas}
			if p.Gas != 0 {
				ch.ErrPct = float64(pred-p.Gas) / float64(p.Gas) * 100
			}
			out = append(out, ch)
		}
	}
	return out, nil
}
