package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The Windows gate holds the spec tests to the host's own target, so a row of specs/passed.txt that another host recorded under a
// scope that leaves x64-linux out would never gain it but from the Linux gate's own run. Windows runs x64 Linux's executables under
// WSL, as the corpus's x64-linux lane does, so the step that records the list also runs, for x64-linux, the spec tests of those
// rows and nothing else: it adds x64-linux to the scope of each that passes, and never adds a row or touches one that every
// target holds (README, "Tests", scoped rows).

const (
	// linuxTarget is the target that the step records, and specsOnLinuxStep its name in the table of the steps' times.
	linuxTarget      = "x64-linux"
	specsOnLinuxStep = "specs on " + linuxTarget
	// onlyScopedElsewhereFlag is the runner's flag that leaves out every test but those of the rows that a scope leaves the
	// run's target out of (onlyScopedElsewhereFlag in self/driver/spec.maxon).
	onlyScopedElsewhereFlag = "--only-scoped-elsewhere"
)

var specFailed = regexp.MustCompile(`(?m)^FAIL [^\r\n]*`)

// scopedWithout are the rows of the list that a scope leaves the target out of: the rows the target is not held to, which another
// host recorded.
func scopedWithout(rows []passedRow, target string) []passedRow {
	return slices.DeleteFunc(scopedRows(rows), func(r passedRow) bool { return slices.Contains(r.scope, target) })
}

// gainedTarget are the keys of the rows that a list has with the target in their scope, or for every target, and that the
// earlier list had scoped without it.
func gainedTarget(before, after []passedRow, target string) []string {
	var gained []string
	for _, b := range scopedWithout(before, target) {
		for _, a := range after {
			if a.key == b.key && (len(a.scope) == 0 || slices.Contains(a.scope, target)) {
				gained = append(gained, a.key)
			}
		}
	}
	return gained
}

// recordScopedRowsOnLinux is the step that runs the spec tests of the rows scoped without x64-linux for x64-linux under WSL and
// records each pass in specs/passed.txt, on a Windows host that has WSL. Linux and the Mac run every spec test for their own target,
// and a Windows host without WSL says so in one line and goes on: a recording that is only a later gate's to make is no failure.
func recordScopedRowsOnLinux(h host, compiler string) error {
	if !h.windows() {
		return nil
	}
	start := gateClock.mark()
	listPath := abs(filepath.Join(specsDir, specsPassedFile))
	before, err := readPassedList(listPath)
	if err != nil {
		return err
	}
	lacking := scopedWithout(before, linuxTarget)
	if len(lacking) == 0 {
		fmt.Printf("%s: no row of %s is scoped without %s\n", specsOnLinuxStep, specsPassedFile, linuxTarget)
		return nil
	}
	if err := assertWsl(); err != nil {
		skip(specsOnLinuxStep, fmt.Sprintf("%d rows of %s lack %s and are left to the Linux gate: %v", len(lacking), specsPassedFile, linuxTarget, err))
		return nil
	}
	pinHashSeed()
	if err := buildEnvRunner(compiler); err != nil {
		return err
	}
	// The spec tests act in the directory they are started in, and write beside the compiler that runs them.
	dir, err := scratchDir("minimaxon-specs-linux-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	defer removeStepOutputsMatching(binDirName, specTestOutputs)
	out, err := output(nil, dir, compiler, "spec-test", abs(specsDir), "--target="+linuxTarget, "--record-passed", onlyScopedElsewhereFlag, "--env-runner="+abs(envRunnerPath()))
	if err != nil {
		return fmt.Errorf("%s\n%s: %w", out, specsOnLinuxStep, err)
	}
	after, err := readPassedList(listPath)
	if err != nil {
		return err
	}
	gained := gainedTarget(before, after, linuxTarget)
	fmt.Printf("%s: %d rows of %s lacked %s; %s; %d gained it, %d did not pass and stay as they were (%s)\n", specsOnLinuxStep, len(lacking), specsPassedFile, linuxTarget,
		specCounts.FindString(out), len(gained), len(lacking)-len(gained), gateClock.working(start).Round(elapsedResolution))
	for _, key := range gained {
		fmt.Printf("  gained %s: %s\n", linuxTarget, key)
	}
	if failed := specFailed.FindAllString(out, -1); len(failed) > 0 {
		fmt.Println(strings.Join(failed, "\n"))
	}
	return nil
}
