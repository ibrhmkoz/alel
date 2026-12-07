package main

// uncleaned lists directories ADR-0017's cleanup has not reached. Each
// cleanup PR leaves it alone. The last PR empties it and deletes this file.
var uncleaned = map[string]bool{
	"cmd/alel":           true,
	"cmd/bench":          true,
	"cmd/faults":         true,
	"cmd/kovan":          true,
	"cmd/simulate":       true,
	"internal/alel":      true,
	"internal/release":   true,
	"pkg/adequacy":       true,
	"pkg/arid":           true,
	"pkg/assert":         true,
	"pkg/baseline":       true,
	"pkg/boxd":           true,
	"pkg/command":        true,
	"pkg/filecache":      true,
	"pkg/fingerprint":    true,
	"pkg/gotest":         true,
	"pkg/kill":           true,
	"pkg/kovan":          true,
	"pkg/load":           true,
	"pkg/matrix":         true,
	"pkg/mutant":         true,
	"pkg/mutate":         true,
	"pkg/orphan":         true,
	"pkg/overlay":        true,
	"pkg/petek":          true,
	"pkg/petek/history":  true,
	"pkg/replay":         true,
	"pkg/rex":            true,
	"pkg/schemata":       true,
	"pkg/schemata/build": true,
	"pkg/unidiff":        true,
}

func notYetChecked(dir string) bool { return uncleaned[dir] }
