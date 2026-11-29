package main

import (
	"path/filepath"
	"slices"
)

// providedDeclarations are, by the file's name, the only top-level declarations of a file of maxon's library that minimaxon's
// library has. Testing.maxon gives TestFailure, which a test declaration throws (README, "Conditional compilation, tests and
// annotations"); its Expect waits for the caller-location defaults it takes, and __TestReport, TestScratch and the cown
// torture speak to `maxon test`'s runner, where minimaxon's runner is its own.
var providedDeclarations = map[string][]string{
	"Testing.maxon": {"TestFailure"},
}

// keepProvidedDeclarations leaves out every line of a file that providedDeclarations names but those of the declarations it
// lists, each with the comments above it.
func keepProvidedDeclarations(file string, lines []sourceLine) {
	provided, ok := providedDeclarations[filepath.Base(file)]
	if !ok {
		return
	}
	keep := make([]bool, len(lines))
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if l.indent != "" || len(l.code) == 0 || !slices.Contains(provided, topLevelName(l.code)) {
			continue
		}
		last, ok := declarationEnd(lines, i)
		if !ok {
			continue
		}
		for k := commentsAbove(lines, i); k <= last; k++ {
			keep[k] = true
		}
		i = last
	}
	for i := range lines {
		if !keep[i] {
			lines[i].removed = true
		}
	}
}
