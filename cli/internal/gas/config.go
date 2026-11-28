// Package gas measures how the gas and storage cost of each realm function
// grows with the size of its state, fits a complexity class and forecasts
// when a call will no longer fit in the gas limit.
package gas

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Config is a bench file (see demo/bench/slowboard.json).
type Config struct {
	PkgPath   string `json:"pkgpath"`
	Dir       string `json:"dir,omitempty"` // local source dir, relative to the config file
	Remote    string `json:"remote,omitempty"`
	ChainID   string `json:"chainid,omitempty"`
	Key       string `json:"key,omitempty"`
	Sizes     []int  `json:"sizes"`
	ProjectTo int    `json:"projectTo,omitempty"`
	MaxTxGas  int64  `json:"maxTxGas,omitempty"`
	GasWanted int64  `json:"gasWanted,omitempty"`

	// Prices for the fee estimate. Defaults are Onyx's: 1ugnot per 1000 gas
	// (auth/gasprice) and 100ugnot per byte (params vm:p:storage_price).
	UgnotPerGas  float64 `json:"ugnotPerGas,omitempty"`
	StoragePrice int64   `json:"storagePrice,omitempty"`

	Setup Setup  `json:"setup"`
	Calls []Call `json:"calls"`

	path string
}

// Setup is the call that grows the state to each size.
type Setup struct {
	Func      string   `json:"func"`
	Args      []string `json:"args"`
	BatchSize int      `json:"batchSize,omitempty"`
}

// Call is one function (or Render path) to measure.
type Call struct {
	Func   string   `json:"func,omitempty"`
	Args   []string `json:"args,omitempty"`
	Query  bool     `json:"query,omitempty"`
	Render *string  `json:"render,omitempty"`
}

// Name is how the call appears in results: the function name, or
// "Render:<path>".
func (c Call) Name() string {
	if c.Render != nil {
		return "Render:" + *c.Render
	}
	return c.Func
}

// Defaults.
const (
	DefaultProjectTo    = 10000
	DefaultMaxTxGas     = 3_000_000_000 // Onyx block MaxGas and vm query max gas
	DefaultGasWanted    = 100_000_000
	DefaultUgnotPerGas  = 0.001
	DefaultStoragePrice = 100
	DefaultBatchSize    = 50
)

// Load reads a bench config and fills defaults.
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	c.path = path
	c.fill()
	return &c, c.validate()
}

func (c *Config) fill() {
	if c.ProjectTo == 0 {
		c.ProjectTo = DefaultProjectTo
	}
	if c.MaxTxGas == 0 {
		c.MaxTxGas = DefaultMaxTxGas
	}
	if c.GasWanted == 0 {
		c.GasWanted = DefaultGasWanted
	}
	if c.UgnotPerGas == 0 {
		c.UgnotPerGas = DefaultUgnotPerGas
	}
	if c.StoragePrice == 0 {
		c.StoragePrice = DefaultStoragePrice
	}
	if c.Setup.BatchSize <= 0 {
		c.Setup.BatchSize = DefaultBatchSize
	}
	if c.Remote == "" {
		c.Remote = "127.0.0.1:26657"
	}
	if c.ChainID == "" {
		c.ChainID = "dev"
	}
	if c.Key == "" {
		c.Key = "test1"
	}
}

func (c *Config) validate() error {
	if len(c.Sizes) < 3 {
		return errors.New("bench config: need at least 3 sizes to fit a complexity")
	}
	for i := 1; i < len(c.Sizes); i++ {
		if c.Sizes[i] <= c.Sizes[i-1] {
			return errors.New("bench config: sizes must be strictly increasing")
		}
	}
	if c.Sizes[0] < 0 {
		return errors.New("bench config: sizes must be >= 0")
	}
	if c.Setup.Func == "" {
		return errors.New("bench config: setup.func is required")
	}
	if len(c.Calls) == 0 {
		return errors.New("bench config: no calls to measure")
	}
	for _, call := range c.Calls {
		if call.Func == "" && call.Render == nil {
			return errors.New("bench config: each call needs func or render")
		}
	}
	return nil
}

// SourceDir resolves the config's dir relative to the config file.
func (c *Config) SourceDir() string {
	if c.Dir == "" {
		return ""
	}
	if filepath.IsAbs(c.Dir) {
		return c.Dir
	}
	return filepath.Join(filepath.Dir(c.path), c.Dir)
}

var placeholder = regexp.MustCompile(`\{(i|n|mid|last)\}`)

// Vars are the values placeholders take for one call.
type Vars struct{ I, N int }

func (v Vars) value(name string) int {
	switch name {
	case "i":
		return v.I
	case "n":
		return v.N
	case "mid":
		return v.N / 2
	case "last":
		if v.N == 0 {
			return 0
		}
		return v.N - 1
	}
	return 0
}

// Expand substitutes placeholders with numbers (gnokey -args, call context).
func Expand(tmpl string, v Vars) string {
	return placeholder.ReplaceAllStringFunc(tmpl, func(m string) string {
		return strconv.Itoa(v.value(m[1 : len(m)-1]))
	})
}

// Literal turns an argument template into a Gno expression of type typ.
// With loopVar set, {i} refers to that variable instead of a constant.
// usesStrconv reports whether the expression calls strconv.Itoa.
func Literal(tmpl, typ string, v Vars, loopVar string) (expr string, usesStrconv bool) {
	isPH := func(name string) bool { return name == "i" && loopVar != "" }
	switch typ {
	case "string":
		var parts []string
		last := 0
		for _, m := range placeholder.FindAllStringSubmatchIndex(tmpl, -1) {
			name := tmpl[m[2]:m[3]]
			if !isPH(name) {
				continue
			}
			if m[0] > last {
				parts = append(parts, strconv.Quote(Expand(tmpl[last:m[0]], v)))
			}
			parts = append(parts, "strconv.Itoa("+loopVar+")")
			usesStrconv = true
			last = m[1]
		}
		if last < len(tmpl) || len(parts) == 0 {
			parts = append(parts, strconv.Quote(Expand(tmpl[last:], v)))
		}
		return strings.Join(parts, " + "), usesStrconv
	case "address":
		return "address(" + strconv.Quote(Expand(tmpl, v)) + ")", false
	}
	// Numeric and other literal types: substitute and convert if needed.
	out := placeholder.ReplaceAllStringFunc(tmpl, func(m string) string {
		name := m[1 : len(m)-1]
		if isPH(name) {
			if typ == "int" || typ == "" {
				return loopVar
			}
			return typ + "(" + loopVar + ")"
		}
		return strconv.Itoa(v.value(name))
	})
	return out, false
}

func tempConfig(text string) (string, error) {
	f, err := os.CreateTemp("", "assayer-bench-*.json")
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		return "", err
	}
	return f.Name(), nil
}
