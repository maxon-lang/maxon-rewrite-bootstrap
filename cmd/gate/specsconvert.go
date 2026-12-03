package main

import "strings"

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
