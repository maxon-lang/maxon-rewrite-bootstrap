package main

import "strings"

// advanceSourceFlag is the converter's flag that lets a conversion of the specs move the pin of specs/SOURCE to another source
// (convert/specsource.maxon), which `gate specs` passes on.
const advanceSourceFlag = "--advance-source"

// convertSpecsIfStale converts maxon's spec tests and fixes them with the compiler, unless what the conversion and the fix read
// and wrote are as they were when they last ended (gate convertspecs, gate/specs).
func convertSpecsIfStale(compiler, maxonSpecs string, advance bool) error {
	args := []string{convertSpecsCompilerFlag + compiler}
	if advance {
		args = append(args, advanceSourceFlag)
	}
	return maxonGate(convertSpecsCommand, append(args, maxonSpecs)...)
}

const (
	specsDir = "specs"
	// specsPassedFile is the list of the tests that pass, which a run that records writes again.
	specsPassedFile = "passed.txt"
	specsReadmeFile = "README.md"
	specFileSuffix  = ".md"
)

// convertedSpec tells whether a file of specs/, by its name, is one that the conversion writes and deletes: every spec file
// but the README that describes the directory.
func convertedSpec(name string) bool {
	return strings.HasSuffix(name, specFileSuffix) && !strings.EqualFold(name, specsReadmeFile)
}
