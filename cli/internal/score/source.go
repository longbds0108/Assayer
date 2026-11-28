package score

import "embed"

// sourceFS holds the scoring code, part of the engine fingerprint.
//
//go:embed score.go
var sourceFS embed.FS

// SourceFS returns the embedded scoring source.
func SourceFS() embed.FS { return sourceFS }
