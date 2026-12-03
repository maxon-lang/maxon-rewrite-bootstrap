package main

import (
	"fmt"
	"slices"
	"strings"
)

// landTier is how much of the gate a landing repeats on the tip it rebased onto a main that moved since the tip was gated. The
// files the two sides touch say how likely it is that they break each other: commits that share no file and share no part of
// the compiler meet in the Go and the library alone, and the rest meets in the compiler.
type landTier int

const (
	// tierNone is a main that has not moved: the tip is what was gated.
	tierNone landTier = iota
	// tierLibrary: the sides share no file and do not both touch the compiler. The library's regeneration and the Go tests.
	tierLibrary
	// tierCompiler: both sides touch self/ or runtime/ and share no file (or the landing's library meets main's compiler, once a
	// recheck passed). Also the compiler built and the corpus.
	tierCompiler
	// tierRegenerated: the sides share only files that a generator or the regeneration of specs/ writes (regeneratedFile). Tier
	// ii with those files written again from the merged inputs, and the spec step on them.
	tierRegenerated
	// tierFull: a common hand-written file, or either side touches the library, its converter or the gate. The full focused
	// gate.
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
	case tierRegenerated:
		return "ii+regenerated"
	case tierFull:
		return "iii"
	}
	panic(fmt.Sprintf("gate: no name for landing tier %d", int(t)))
}

// landCheck is what a rebase calls for: the tier, and the paths of the two sides, which the steps that read them choose by.
type landCheck struct {
	tier landTier
	// changed are the files of the landing's own commits and of the commits it was rebased over.
	changed []string
}

// compilerPaths are where the compiler and its runtime are, which two sides that both change them may break together.
var compilerPaths = under("self/", "runtime/")

// compiledTogetherPaths are what a program is compiled from: the compiler, its runtime and the library, so that a change of the
// compiler may break a change of the library.
var compiledTogetherPaths = under("self/", "runtime/", "stdlib/")

// fullGatePaths are what the gate's own checks of the library and of the tools read: a side that changes one changes what
// the others are checked by.
var fullGatePaths = under("stdlib/", "convert/", "cmd/gate/", gateSource+"/", envRunnerSource+"/")

const (
	skipTable = "self/driver/skips.tsv"
	readme    = "README.md"
)

// sharedAlike is a file that every landing edits and that git merges line by line, so that two sides that both changed it
// and merged cleanly did not break each other: the README.
func sharedAlike(path string) bool { return path == readme }

// classifyLanding chooses the tier from the files of the landing's own commits and of the commits it was rebased over, with
// the reason, which the landing prints. It is for a rebase that merged cleanly, or whose conflicts were all in files that are
// written again (resolutionOf).
//
// checked says that a round's checks already passed on the landing's commits together with the main they were rebased onto, so
// that over is only what main gained since: those commits are what is classified, and the landing's files count against them
// for the files in common and for the changes that are compiled together, and no more. A landing that changes the library, the
// converter or the gate is the full gate against a main that the landing was not checked on yet, and never again against the
// commits that only came after its full gate passed.
func classifyLanding(own, over []string, checked bool) (landTier, string) {
	// The rows of the self compile times that a landing adds after its push are no change to what a gate checks.
	gained := slices.DeleteFunc(slices.Clone(over), isSelfTimes)
	if len(over) > 0 && len(gained) == 0 {
		return tierNone, "main gained only rows of " + selfTimesPath
	}
	own, over = slices.DeleteFunc(slices.Clone(own), isSelfTimes), gained
	var common, regenerated []string
	for _, p := range own {
		switch {
		case !slices.Contains(over, p) || sharedAlike(p):
		case regeneratedFile(p):
			regenerated = append(regenerated, p)
		default:
			common = append(common, p)
		}
	}
	touches := func(paths []string, t trigger) []string {
		return slices.DeleteFunc(slices.Clone(paths), func(p string) bool { return !t.matches(p) })
	}
	switch {
	case len(common) > 0:
		return tierFull, "both sides changed " + summarize(common)
	case !checked && len(touches(own, fullGatePaths)) > 0:
		return tierFull, "the landing changes " + summarize(touches(own, fullGatePaths)) + ", which the library's and the tools' checks read"
	case len(touches(over, fullGatePaths)) > 0:
		return tierFull, "main moved in " + summarize(touches(over, fullGatePaths)) + ", which the library's and the tools' checks read"
	case len(regenerated) > 0:
		return tierRegenerated, "both sides changed " + summarize(regenerated) + ", which are written again, and no hand-written file in common"
	case len(touches(own, compiledTogetherPaths)) > 0 && len(touches(over, compilerPaths)) > 0:
		return tierCompiler, fmt.Sprintf("the landing changes what is compiled (%s) and main changed the compiler or its runtime (%s), and they share no file", summarize(touches(own, compiledTogetherPaths)), summarize(touches(over, compilerPaths)))
	}
	return tierLibrary, "the two sides share no file and do not both change the compiler or its runtime"
}

// tierStepNames are the steps of the gate's lists (focusedCandidates) that a tier below the full gate runs, in the order of
// the lists. The compiler is built first, since the Go tests format with it and the corpus runs on it. The regeneration of
// specs/ is among a tier's steps only when what changed calls for it (conversionChange), and comes before the spec step that
// holds the listed tests to pass.
var tierStepNames = map[landTier][]string{
	tierLibrary:     {"compiler from the seed", "library regenerates", "Go tests"},
	tierCompiler:    {"compiler from the seed", "library regenerates", "envrun", "Go tests", "corpus"},
	tierRegenerated: {"compiler from the seed", "library regenerates", "envrun", "Go tests", "corpus", specsRegenerates, "specs", specsUnsharedStep},
}

// tierSteps are the steps that the tier runs, chosen from the candidates of the focused gate, so that a step is defined once.
func tierSteps(all []candidate, check landCheck) ([]step, error) {
	names, ok := tierStepNames[check.tier]
	if !ok {
		return nil, fmt.Errorf("landing tier %s has no steps of its own", check.tier)
	}
	if len(matching(check.changed, conversionChange)) == 0 {
		names = slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n == specsRegenerates })
	}
	var steps []step
	for _, c := range all {
		if slices.Contains(names, c.name) {
			steps = append(steps, c.step)
		}
	}
	if len(steps) != len(names) {
		return nil, fmt.Errorf("landing tier %s names steps %s, and the gate's lists have %d of them", check.tier, strings.Join(names, ", "), len(steps))
	}
	return steps, nil
}
