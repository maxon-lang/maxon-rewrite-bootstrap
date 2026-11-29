package main

import (
	"fmt"
	"slices"
	"strings"
)

// landTier is how much of the gate a landing repeats under the lock on the tip it rebased onto a main that moved since the
// tip was gated. The files the two sides touch say how likely it is that they break each other: commits that share no file
// and share no part of the compiler meet in the Go and the library alone, and the rest meets in the compiler.
type landTier int

const (
	// tierNone is a main that has not moved: the tip is what was gated.
	tierNone landTier = iota
	// tierLibrary: the sides share no file and do not both touch the compiler. The library's regeneration and the Go tests.
	tierLibrary
	// tierCompiler: both sides touch self/ or runtime/ and share no file. Also the compiler built and the corpus.
	tierCompiler
	// tierFull: a common file, or either side touches the library, its converter or the gate. The full focused gate.
	tierFull
)

func (t landTier) String() string {
	switch t {
	case tierNone:
		return "none"
	case tierLibrary:
		return "i"
	case tierCompiler:
		return "ii"
	case tierFull:
		return "iii"
	}
	panic(fmt.Sprintf("gate: no name for landing tier %d", int(t)))
}

// compilerPaths are where the compiler and its runtime are, which two sides that both change them may break together.
var compilerPaths = under("self/", "runtime/")

// fullGatePaths are what the gate's own checks of the library and of the tools read: a side that changes one changes what
// the others are checked by.
var fullGatePaths = under("stdlib/", "cmd/convert/", "cmd/gate/")

// followsSkipTable is the skip table and the file generated from it, which move together.
func followsSkipTable(path string) bool {
	return path == skipTable || strings.HasPrefix(path, skipTableGenerated)
}

const (
	skipTable          = "self/driver/skips.tsv"
	skipTableGenerated = "self/driver/skips_gen."
	readme             = "README.md"
)

// sharedAlike is a file that every landing edits and that git merges line by line, so that two sides that both changed it
// and merged cleanly did not break each other: the README and the skip table with its generated file.
func sharedAlike(path string) bool { return path == readme || followsSkipTable(path) }

// classifyLanding chooses the tier from the files of the landing's own commits and of the commits it was rebased over, with
// the reason, which the landing prints. It is for a rebase that merged cleanly.
func classifyLanding(own, over []string) (landTier, string) {
	var common []string
	for _, p := range own {
		if slices.Contains(over, p) && !sharedAlike(p) {
			common = append(common, p)
		}
	}
	touches := func(paths []string, t trigger) []string {
		return slices.DeleteFunc(slices.Clone(paths), func(p string) bool { return !t.matches(p) })
	}
	switch {
	case len(common) > 0:
		return tierFull, "both sides changed " + summarize(common)
	case len(touches(own, fullGatePaths)) > 0:
		return tierFull, "the landing changes " + summarize(touches(own, fullGatePaths)) + ", which the library's and the tools' checks read"
	case len(touches(over, fullGatePaths)) > 0:
		return tierFull, "main moved in " + summarize(touches(over, fullGatePaths)) + ", which the library's and the tools' checks read"
	case len(touches(own, compilerPaths)) > 0 && len(touches(over, compilerPaths)) > 0:
		return tierCompiler, fmt.Sprintf("both sides change the compiler or its runtime (%s; %s) and share no file", summarize(touches(own, compilerPaths)), summarize(touches(over, compilerPaths)))
	}
	return tierLibrary, "the two sides share no file and do not both change the compiler or its runtime"
}

// tierStepNames are the steps of the gate's lists (focusedCandidates) that a tier below the full gate runs, in the order of
// the lists. The compiler is built first, since the Go tests format with it and the corpus runs on it.
var tierStepNames = map[landTier][]string{
	tierLibrary:  {"compiler from the seed", "library regenerates", "Go tests"},
	tierCompiler: {"compiler from the seed", "library regenerates", "envrun", "Go tests", "corpus"},
}

// tierSteps are the steps that the tier runs, chosen from the candidates of the focused gate, so that a step is defined once.
func tierSteps(all []candidate, tier landTier) ([]step, error) {
	names, ok := tierStepNames[tier]
	if !ok {
		return nil, fmt.Errorf("landing tier %s has no steps of its own", tier)
	}
	var steps []step
	for _, c := range all {
		if slices.Contains(names, c.name) {
			steps = append(steps, c.step)
		}
	}
	if len(steps) != len(names) {
		return nil, fmt.Errorf("landing tier %s names steps %s, and the gate's lists have %d of them", tier, strings.Join(names, ", "), len(steps))
	}
	return steps, nil
}
