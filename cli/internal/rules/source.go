package rules

import "embed"

// sourceFS holds the rule implementations themselves, so a report can name
// the exact rule code that produced its findings (see report.EngineHash).
//
//go:embed analyze.go bounds.go catalog.go quality.go security.go state.go
var sourceFS embed.FS

// SourceFS returns the embedded rule sources.
func SourceFS() embed.FS { return sourceFS }
