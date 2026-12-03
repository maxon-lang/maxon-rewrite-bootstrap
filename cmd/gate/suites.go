package main

import "strings"

// The suites a compiler must pass are gate/'s (gate suites, gate/suites): this gate runs them as a command of gate/.

// suitesCommand is gate/'s command that runs the suites on a compiler.
const suitesCommand = "suites"

// The programs of the repository that the suites build into bin/ (bindir.go).
const (
	envRunnerSource   = "envrun"
	fuzzShardsSource  = "fuzzshards"
	benchRunnerSource = "benchrun"
	sampleSource      = "sample"
)

// suitesCompiler is the compiler that the arguments of gate suites name, its first argument that is no flag, or "".
func suitesCompiler(args []string) string {
	for _, a := range args {
		if !strings.HasPrefix(a, "--") {
			return a
		}
	}
	return ""
}
