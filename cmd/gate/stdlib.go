package main

import (
	"os"
)

// stdlibCommand is gate stdlib, the regeneration of stdlib/ from maxon's standard library, which gate/ runs (gate/library):
// the converter (convert/) converts each file that stdlib/files.txt names and has not graduated, the compiler's fix applies
// the fixes of minimaxon's language differences, and the curves' tables are computed; with --check it fails when that
// differs from what is committed, and puts stdlib/ back as it was.
const stdlibCommand = "stdlib"

// maxonStdlibVariable names maxon's stdlib directory for the gate's own check that the library regenerates as committed
// (checkStdlib); without it the check is skipped, as the gate cannot assume where maxon is checked out.
const maxonStdlibVariable = "MAXON_STDLIB"

// stdlib runs gate stdlib of gate/, which takes the compiler of the sources as they are and the converter that compiler builds.
func stdlib(h host, checkOnly bool, maxonStdlib string) error {
	var args []string
	if checkOnly {
		args = append(args, "--check")
	}
	return maxonGate(stdlibCommand, append(args, maxonStdlib)...)
}

// checkStdlibIfMaxon is the check of stdlib for the directory MAXON_STDLIB names, and says it is skipped where none is named.
func checkStdlibIfMaxon(h host) error {
	dir := os.Getenv(maxonStdlibVariable)
	if dir == "" {
		skip("library regenerates", "maxon is not checked out here: set "+maxonStdlibVariable+" to maxon's stdlib directory to run it, or run gate stdlib --check <maxon stdlib dir>")
		return nil
	}
	return stdlib(h, true, dir)
}
