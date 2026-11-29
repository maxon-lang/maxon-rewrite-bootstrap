package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The programs of the corpus that say they do not run on the host (`// unsupported-targets:`) are run by no step of a focused
// gate, which leaves out the lanes of the other targets as CI's, so a change of the front end that stops one of them compiling
// for the targets that do run it showed only on CI (63c15921 broke three so). hostSkippedProgramsCompile stages those programs
// in a directory of their own and compiles it for each other target, running nothing, as the `compiles for` steps compile the
// whole corpus: the runner itself leaves out of each target's compile the programs that list it.

const (
	// corpusDir holds the corpus, the programs and projects that the runner compiles and runs.
	corpusDir = "tests"
	// corpusBenchDir is the benchmarks' directory of the corpus, whose programs the runner leaves out.
	corpusBenchDir = "bench"
	// corpusModulesDir holds the corpus's projects, one directory each.
	corpusModulesDir = "modules"
	// programExtension ends the name of a source file.
	programExtension = ".maxon"
	// unsupportedTargetsDirective is unsupportedTargetsPrefix of self/driver/test.maxon, which a test holds this to: a
	// comment line that lists, apart by commas, the targets a program does not run on.
	unsupportedTargetsDirective = "// unsupported-targets:"
)

// unsupportedOn is whether the text of a source file has a line that lists the target among those it does not run on.
func unsupportedOn(text, target string) bool {
	for line := range strings.Lines(text) {
		list, ok := strings.CutPrefix(strings.TrimSpace(line), unsupportedTargetsDirective)
		if !ok {
			continue
		}
		for name := range strings.SplitSeq(list, ",") {
			if strings.TrimSpace(name) == target {
				return true
			}
		}
	}
	return false
}

// corpusUnit is what the runner runs for the file at rel, a path below the corpus's directory with slashes: the file, or the
// directory of its project.
func corpusUnit(rel string) string {
	parts := strings.Split(rel, "/")
	if parts[0] == corpusModulesDir && len(parts) > 2 {
		return strings.Join(parts[:2], "/")
	}
	return rel
}

// programsSkippedOn are the programs and projects of the corpus at root, as paths below it with slashes in the order of the
// files, of which a file says it does not run on the target.
func programsSkippedOn(root, target string) ([]string, error) {
	var units []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == corpusBenchDir {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, programExtension) {
			return nil
		}
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if unit := corpusUnit(rel); unsupportedOn(string(text), target) && !slices.Contains(units, unit) {
			units = append(units, unit)
		}
		return nil
	})
	return units, err
}

// stagePrograms copies the units of the corpus at root into a corpus at into, each at its own path: the runner finds a
// program's tier (tests/runtime, tests/errors) by where it is.
func stagePrograms(root, into string, units []string) error {
	for _, unit := range units {
		err := filepath.WalkDir(filepath.Join(root, filepath.FromSlash(unit)), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			dst := filepath.Join(into, rel)
			if d.IsDir() {
				return os.MkdirAll(dst, 0o755)
			}
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			return copyFile(path, dst)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// hostSkippedProgramsCompile compiles the programs of the corpus that do not run on the host for every other target, with the
// IR and the allocation of an arm64 program verified (corpusFlags), and runs none: the targets that list a program are left out
// of that program's compile by the runner.
func hostSkippedProgramsCompile(h host, compiler string, testArgs []string) error {
	units, err := programsSkippedOn(corpusDir, h.target)
	if err != nil || len(units) == 0 {
		return err
	}
	dir, err := scratchDir("minimaxon-skipped-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	staged := filepath.Join(dir, corpusDir)
	if err := stagePrograms(corpusDir, staged, units); err != nil {
		return fmt.Errorf("staging the programs that %s does not run: %w", h.target, err)
	}
	for _, t := range targets {
		if t == h.target {
			continue
		}
		args := slices.Concat([]string{"test", staged, "--compile-only"}, corpusFlags(t), testArgs)
		if err := quiet(nil, compiler, args...); err != nil {
			return err
		}
	}
	return nil
}
