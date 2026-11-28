package gas

import (
	"strings"
)

var setupVerbs = []string{"Add", "Create", "Post", "New", "Register", "Submit", "Deposit", "Mint", "Join", "Put", "Set", "Push", "Insert"}

// simple reports whether every parameter type can be written as a template.
func simple(sig Sig) bool {
	for _, p := range sig.Params {
		switch p {
		case "string", "int", "int64", "int32", "uint", "uint64", "uint32", "bool", "address":
		default:
			return false
		}
	}
	return true
}

func argTemplate(typ string, setup bool) string {
	switch typ {
	case "string":
		if setup {
			return "item {i}"
		}
		return "bench {n}"
	case "bool":
		return "true"
	case "address":
		return BenchUser
	}
	if setup {
		return "{i}"
	}
	return "{mid}"
}

// Suggest builds a starting bench config from the package's signatures:
// the setup is the first crossing function that looks like it adds an item,
// and every exported function with simple parameters is measured, plus
// Render(""). Review it before trusting the numbers: a call that panics for
// these arguments is reported as an error, not measured.
func Suggest(t *Target) *Config {
	c := &Config{PkgPath: t.PkgPath, Sizes: []int{10, 50, 100, 200, 400}, ProjectTo: DefaultProjectTo, MaxTxGas: DefaultMaxTxGas}
	pick := func(pred func(name string, s Sig) bool) string {
		for _, name := range t.Order {
			s := t.Sigs[name]
			if s.Crossing && simple(s) && pred(name, s) {
				return name
			}
		}
		return ""
	}
	setup := pick(func(name string, s Sig) bool {
		for _, v := range setupVerbs {
			if strings.HasPrefix(name, v) && len(s.Params) > 0 {
				return true
			}
		}
		return false
	})
	if setup == "" {
		setup = pick(func(string, Sig) bool { return true })
	}
	if setup != "" {
		c.Setup.Func = setup
		for _, p := range t.Sigs[setup].Params {
			c.Setup.Args = append(c.Setup.Args, argTemplate(p, true))
		}
		c.Setup.BatchSize = DefaultBatchSize
	}
	hasRender := false
	for _, name := range t.Order {
		s := t.Sigs[name]
		if name == "Render" {
			hasRender = true
			continue
		}
		if !simple(s) {
			continue
		}
		call := Call{Func: name, Query: !s.Crossing, Args: []string{}}
		for _, p := range s.Params {
			call.Args = append(call.Args, argTemplate(p, false))
		}
		c.Calls = append(c.Calls, call)
	}
	if hasRender {
		empty := ""
		c.Calls = append(c.Calls, Call{Render: &empty})
	}
	return c
}

// Parse reads a bench config from JSON text (the web UI's editor) and fills
// defaults like Load does.
func Parse(text string) (*Config, error) {
	f, err := tempConfig(text)
	if err != nil {
		return nil, err
	}
	return Load(f)
}
