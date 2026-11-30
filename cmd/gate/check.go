package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"slices"
	"strings"
)

// check runs every check AGENTS.md requires, fixing what can be fixed mechanically first (formatting, go fix's modernizers
// and the generated files) and failing when that changed a tracked file, which is left fixed for committing, and stops at
// the first that fails. The seed builds
// self/ into bin/, and the suites test that compiler. Whether a compiler reproduces itself is checked only where a seed is
// renewed (gate seed), and by a host-only gate on Windows. Go builds and tests only the generators and the tools.
func check(h host, testArgs []string) error {
	compiler := h.compiler("minimaxon")
	if err := runSteps(partChecks(h, checkSteps(h, nil))); err != nil {
		return err
	}
	if err := suites(h, compiler, testArgs); err != nil {
		return err
	}
	// A seed renewal is the one place that proves a compiler reproduces itself, and a host-only gate on Windows has no renewal
	// to run it: the seed builds C1, C1 builds C2 and C2 builds C3, the same bytes as C2.
	if provesReproduction(h) {
		return runSteps([]step{chainStep(h)})
	}
	return nil
}

// provesReproduction is whether a gate run ends with the proof that the compiler reproduces itself: a host-only run on Windows
// does, when its parts include main, so that the job of another part of the gate does not make it again.
func provesReproduction(h host) bool {
	return h.hostOnly && h.windows() && partHas(h.part, partMain)
}

// checkSteps are the steps that come before the suites: the Go of the generators and tools, the generated files, the compiler
// from the seed and the library that regenerates as committed. vetFor are the GOOS values that go vet runs for, none for the
// host's own.
func checkSteps(h host, vetFor []string) []step {
	return []step{
		// Only this checkout's Go: gofmt walks dot directories too, and .claude/worktrees holds other checkouts that
		// agents are editing.
		{"format", func() error {
			return rewritesNothing("gofmt", func() error {
				return quiet(nil, "gofmt", "-w", "cmd", "internal", filepath.Join("tests", "bench", "go"))
			})
		}},
		{"go fix", func() error {
			return rewritesNothing("go fix", func() error { return quiet(nil, "go", "fix", "./...") })
		}},
		{"vet", func() error { return vet(vetFor) }},
		{"generators", checkGenerated},
		{compilerFromSeedStep, func() error { return buildCompiler(h, bySeed) }},
		// Needs maxon's checkout, which the gate cannot assume (maxonStdlibVariable).
		{"library regenerates", func() error { return checkStdlibIfMaxon(h) }},
	}
}

// partChecks are the steps before the suites that a run of a part of the gate runs: the part `main` and a run of the whole
// gate run every one, any other part only builds the compiler from the seed, and names the steps it leaves out.
func partChecks(h host, steps []step) []step {
	if partHas(h.part, partMain) {
		return steps
	}
	var kept []step
	for _, s := range steps {
		if s.name == compilerFromSeedStep {
			kept = append(kept, s)
		} else {
			kept = append(kept, step{s.name, func() error {
				skip(s.name, "the part "+partMain+" of the gate runs it")
				return nil
			}})
		}
	}
	return kept
}

// compilerFromSeedStep is the step that builds bin/minimaxon, which every part of the gate needs.
const compilerFromSeedStep = "compiler from the seed"

// vet runs go vet for each of the systems, or for the host's own when there are none.
func vet(systems []string) error {
	if len(systems) == 0 {
		return quiet(nil, "go", "vet", "./...")
	}
	for _, goos := range systems {
		if err := quiet([]string{"GOOS=" + goos}, "go", "vet", "./..."); err != nil {
			return fmt.Errorf("GOOS=%s: %w", goos, err)
		}
	}
	return nil
}

// chainStep proves that the compiler reproduces itself: the seed builds C1, C1 builds C2 and C2 builds C3, the same bytes as C2. Its
// compilers are removed when it passes.
func chainStep(h host) step {
	return step{"compiler reproduces itself", func() error {
		c1, c2, c3 := h.compiler("c1"), h.compiler("c2"), h.compiler("c3")
		if err := chain(abs(h.seed), c1, c2, c3, nil); err != nil {
			// The compilers stay to be looked at, and the next command removes them.
			return err
		}
		removeStepOutputs(binDirName, c1, c2, c3)
		return nil
	}}
}

// generatedRoots are where the generated files are, each named *_gen.*.
var generatedRoots = []string{"self", "runtime", "cmd"}

// generatedMarker is what a generator's output has in its name.
const generatedMarker = "_gen."

// isGeneratedFile tells whether a path, with slashes, is a file that a generator writes: the one rule that the check of the
// generators, the focused gate's choice of them and a landing's choice of what to write again go by.
func isGeneratedFile(path string) bool {
	return strings.Contains(pathpkg.Base(path), generatedMarker)
}

// regenerateGenerated runs the generators, which write the generated files again from their inputs.
func regenerateGenerated() error {
	return quiet(nil, "go", "generate", "./internal/...")
}

// checkGenerated runs the generators and fails when a generated file changed, hashing them before and after so that a stale
// one fails the check even where there is no git to show it.
func checkGenerated() error {
	before, err := generatedHashes()
	if err != nil {
		return err
	}
	if err := regenerateGenerated(); err != nil {
		return err
	}
	after, err := generatedHashes()
	if err != nil {
		return err
	}
	var changed []string
	for path, sum := range after {
		if before[path] != sum {
			changed = append(changed, path)
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok {
			changed = append(changed, path)
		}
	}
	if len(changed) == 0 {
		return nil
	}
	slices.Sort(changed)
	return fmt.Errorf("generated files were stale and are regenerated now; review and commit them:\n  %s", strings.Join(changed, "\n  "))
}

// rewritesNothing runs fix, a step that rewrites Go files in place, and fails naming the tracked files it changed, which it
// leaves rewritten: committing them is the fix. So code that lands unformatted or unfixed fails CI and not the next landing.
func rewritesNothing(name string, fix func() error) error {
	before, err := trackedGoHashes()
	if err != nil {
		return err
	}
	if err := fix(); err != nil {
		return err
	}
	after, err := trackedGoHashes()
	if err != nil {
		return err
	}
	var changed []string
	for path, sum := range before {
		if after[path] != sum {
			changed = append(changed, path)
		}
	}
	if len(changed) == 0 {
		return nil
	}
	slices.Sort(changed)
	return fmt.Errorf("%s rewrote tracked files; review and commit them:\n  %s", name, strings.Join(changed, "\n  "))
}

// trackedGoHashes is the content hash of each Go file git tracks in this checkout.
func trackedGoHashes() (map[string][32]byte, error) {
	list, err := output(nil, "", "git", "ls-files", "-z", "--", "*.go")
	if err != nil {
		return nil, err
	}
	sums := map[string][32]byte{}
	for path := range strings.SplitSeq(strings.TrimRight(list, "\x00"), "\x00") {
		data, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		sums[path] = sha256.Sum256(data)
	}
	return sums, nil
}

func generatedHashes() (map[string][32]byte, error) {
	sums := map[string][32]byte{}
	for _, root := range generatedRoots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !isGeneratedFile(d.Name()) {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			sums[path] = sha256.Sum256(data)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return sums, nil
}

// abs is a path from the repository's root made absolute, so that a command run in another directory finds it.
func abs(path string) string {
	full, err := filepath.Abs(path)
	if err != nil {
		panic(errors.New("gate: the working directory has no absolute path"))
	}
	return full
}
