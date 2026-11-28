package gas

import "embed"

// sourceFS holds the code that generates and reads the bench filetests and
// fits the curves, part of the engine fingerprint: gas numbers depend on it.
//
//go:embed config.go fit.go offline.go runner.go
var sourceFS embed.FS

// SourceFS returns the embedded measurement sources.
func SourceFS() embed.FS { return sourceFS }
