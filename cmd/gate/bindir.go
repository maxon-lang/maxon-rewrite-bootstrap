package main

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// binDirName is the directory every tool of the repository writes its outputs to, and the only one the gate ever cleans.
const binDirName = "bin"

// binLife says when an entry of bin/ goes.
type binLife int

const (
	// keptByOwner is an entry that a later run reads: its owner replaces it in place or evicts what it no longer reads, and
	// the gate never removes it.
	keptByOwner binLife = iota
	// perStep is an output of one step (a compiler of a chain, a seed in the making, a scratch directory): the step removes it
	// when it ends, and one that is there when a command starts is what a step that did not end left, which nothing reads.
	perStep
)

// binOwner is a set of entries of bin/ that a tool writes: the names are patterns of path.Match, matched against an entry's
// name directly below bin/.
type binOwner struct {
	names  []string
	writer string
	life   binLife
}

// specTestOutputs is what the spec tests leave beside the compiler that runs them, which the spec step removes when it ends.
const specTestOutputs = "maxon-spec-*"

// binOwners is every name that a tool of the repository writes in bin/, and who. An entry of bin/ that none names is scratch
// (a compiler built by hand to try something, a profile's map) that no tool reads, and the gate removes it at the start of
// each command (cleanBin). A tool that writes a new name in bin/ is added here, with the life of what it writes.
var binOwners = []binOwner{
	{[]string{"minimaxon", "minimaxon.exe", "minimaxon.stamp"}, "gate/compilers: the compiler of every command, and the stamp of what it was built from", keptByOwner},
	{[]string{"minimaxon-arm64-linux"}, "CI (.github/workflows): the compiler that the arm64 job downloads and runs the suites on", keptByOwner},
	{[]string{benchRunnerSource, benchRunnerSource + ".exe", benchRunnerSource + ".stamp"}, "gate/programs: benchrun/, the comparison with Go, built to hold it to the language and the library when what it is built from changed, and the stamp of what that was", keptByOwner},
	{[]string{fuzzShardsSource, fuzzShardsSource + ".exe", fuzzShardsSource + ".stamp"}, "gate/programs: fuzzshards/, built to hold it to the language and the library when what it is built from changed, and the stamp of what that was", keptByOwner},
	{[]string{envRunnerSource, envRunnerSource + ".exe", envRunnerSource + ".stamp"}, "gate/programs: envrun/, built for the runs of the spec tests and the behaviours when what it is built from changed, and the stamp of what that was", keptByOwner},
	{[]string{converterSource, converterSource + ".exe", converterSource + ".stamp"}, "gate/programs: convert/, built when what it is built from changed, and the stamp of what that was", keptByOwner},
	{[]string{generatorsSource, generatorsSource + ".exe", generatorsSource + ".stamp"}, "gate/programs: gen/, the generators written in Maxon, built when what they are built from changed, and the stamp of what that was", keptByOwner},
	{[]string{gateSource, gateSource + ".exe"}, "maxongate.go: gate/, the gate written in Maxon, built by the seed in each run of a command of it", keptByOwner},
	{[]string{sampleSource, sampleSource + ".exe"}, "sample/: the profiler, which a profile builds by hand (the write-self skill)", keptByOwner},
	{[]string{"spec-results.txt", "spec-results.stamp"}, "gate/specs (specRun): the results of the last full spec run and what they follow", keptByOwner},
	{[]string{"specs-conversion.stamp"}, "gate/specs: what the last conversion of specs/ read and wrote", keptByOwner},
	{[]string{"specs-fixed"}, "gate/specs: what fix made of each spec file, one generation of it, replaced in place", keptByOwner},
	{[]string{"specs-layout.cache"}, "convert/ (layoutcache.maxon): the layouts of the snippets of the last conversion, which writes it whole", keptByOwner},
	{[]string{"http-*", "idle-*", "slice-*", "timers*"}, "bench/*/run.sh: the benchmarks' programs, built on each run", keptByOwner},

	{[]string{"c[0-3]", "c[0-3].exe"}, "gate/seed (gate chain, gate seed): the compilers that build one another to prove a compiler reproduces itself", perStep},
	{[]string{"seed-x64-linux", "seed-arm64-macos", "seed-stage", "seed-stage.tar"}, "gate/seed: the seeds, the staged sources of a renewal and the archive they are staged from", perStep},
	{[]string{"selftest-*"}, "gate/suites (selftest on <target>): the compiler built for another target to run its tests", perStep},
	{[]string{"specs-layout", "specs-layout.cache.tmp"}, "convert/: the snippets written for fmt, and the cache while it is being written", perStep},
	{[]string{"specs-fix-stage"}, "gate/specs: the spec files that go through fix together", perStep},
	{[]string{specTestOutputs}, "the spec tests (specs/subprocess.md), which write in the directory of the compiler that runs them", perStep},
	{[]string{"selftime-*"}, "selftime.go: the compilers of a timing run", perStep},
	{[]string{"selfab-c1", "selfab-c1.exe", "selfab-out*"}, "gate/selfab: the compiler of each version that selfab compares, and what it builds", perStep},
	{[]string{"preempt-fast", "preempt-fast.exe"}, "gate/preempt: the compiler built with --fast-preemption", perStep},
}

// ownerOf is the owner of an entry of bin/ by its name, or false when none owns it.
func ownerOf(name string) (binOwner, bool) {
	for _, o := range binOwners {
		for _, pattern := range o.names {
			// A malformed pattern never matches, and TestEveryOwnedPatternIsWellFormed fails for it.
			if ok, _ := path.Match(pattern, name); ok {
				return o, true
			}
		}
	}
	return binOwner{}, false
}

// cleanBin removes from dir what no running step needs: the entries that no tool owns and the outputs of steps that did not
// end, one line naming each. An entry that holds a path of keep, or is one, is a step's input that is not a name here (the
// compiler that `gate suites` is given), and is left. It never goes outside dir, never removes an owned entry that a later run
// reads, and never fails a command: an entry that cannot be removed (a program that is running) is named and left.
func cleanBin(dir string, keep ...string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !os.IsNotExist(err) {
			fmt.Printf("bin: cannot list %s: %v\n", dir, err)
		}
		return
	}
	kept := map[string]bool{}
	for _, p := range keep {
		if name, ok := entryOf(dir, p); ok {
			kept[name] = true
		}
	}
	for _, e := range entries {
		name := e.Name()
		if kept[name] {
			continue
		}
		owner, owned := ownerOf(name)
		if owned && owner.life == keptByOwner {
			continue
		}
		why := "no tool of the repository writes a file of that name, so it is scratch (cmd/gate/bindir.go lists the names that are owned)"
		if owned {
			why = "left over from an earlier run (" + owner.writer + ")"
		}
		if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
			fmt.Printf("bin: cannot remove %s, which nothing reads: %v\n", name, err)
			continue
		}
		fmt.Printf("bin: removed %s: %s\n", name, why)
	}
}

// laneFlag has `gate suites` run one lane of the suites, which is how the lanes of a run at once are started.
const laneFlag = "--lane="

// converterCompilerVariable names the compiler that the converter lays out what it converts with (convert/layout.maxon, compilerVariable).
const converterCompilerVariable = "MINIMAXON"

// isLane is whether the command is one lane of a run of the suites that another process started: it holds no lock of its
// own and cleans nothing, since the process that started it did and its other lanes are using bin/.
func isLane(command string, args []string) bool {
	return command == "suites" && slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, laneFlag) })
}

// binKeeps are the paths a command is told to use that may be in bin/ under a name no tool owns: the compiler that `gate suites`
// runs the suites on (CI's arm64 job downloads it as bin/minimaxon-arm64-linux), the compiler that the converter formats with
// and the build cache's directory, when the environment names them.
func binKeeps(command string, args []string) []string {
	var keeps []string
	if command == "suites" && len(args) > 0 {
		keeps = append(keeps, args[0])
	}
	for _, name := range []string{converterCompilerVariable, cacheVariable} {
		if p := os.Getenv(name); p != "" {
			keeps = append(keeps, p)
		}
	}
	return keeps
}

// entryOf is the name of the entry of dir that p is or is inside, and false when p is outside dir.
func entryOf(dir, p string) (string, bool) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", false
	}
	absPath, err := filepath.Abs(p)
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(absDir, absPath)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	first, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
	return first, true
}

// removeStepOutputs removes the outputs of a step that has ended, given by their paths in dir. A path outside dir is never
// removed: it is named and left. Like cleanBin it never fails a command.
func removeStepOutputs(dir string, outputs ...string) {
	for _, p := range outputs {
		if _, inside := entryOf(dir, p); !inside {
			fmt.Printf("bin: %s is outside %s, so the step that made it does not remove it\n", p, dir)
			continue
		}
		if err := os.RemoveAll(p); err != nil {
			fmt.Printf("bin: cannot remove %s, which its step has no more use for: %v\n", p, err)
		}
	}
}

// removeStepOutputsMatching removes the entries of dir that match one of the patterns, which a step that ended has no more
// use for and whose names it does not choose (what a test wrote beside the compiler that ran it).
func removeStepOutputsMatching(dir string, patterns ...string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		for _, pattern := range patterns {
			if ok, _ := path.Match(pattern, e.Name()); ok {
				removeStepOutputs(dir, filepath.Join(dir, e.Name()))
				break
			}
		}
	}
}
