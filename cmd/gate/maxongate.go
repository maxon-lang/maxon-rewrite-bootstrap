package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"minimaxon/internal/hosts"
)

// converterSource is the converter's program, which reads maxon's library files and spec tests and writes them in minimaxon's
// syntax and layout (README, "The standard library").
const converterSource = "convert"

// generatorsSource is the program of the generators written in Maxon (gen/, README "Generated code"), which write *_gen.maxon
// files from their tables.
const generatorsSource = "gen"

// generatorsTestStep is the step that runs the tests of gen/.
const generatorsTestStep = "generators' tests"

// gateSource is the gate written in Maxon (gate/, gate/README.md): the commands of this one that are ported, which it runs
// under the machine's lock until the last of them is ported.
const gateSource = "gate"

// gateTestStep is the step that runs the tests of gate/.
const gateTestStep = "gate's tests"

// The commands of gate/ that this gate runs (gate/main.maxon).
const (
	selfabCommand        = "selfab"
	cachedRebuildCommand = "cachedrebuild"
	buildCommand         = "build"
	compilerCommand      = "compiler"
	generateCommand      = "generate"
	preemptCommand       = "preempt"
	programCommand       = "program"
	selfArgsCommand      = "selfargs"
	digestCommand        = "digest"
	cacheCommand         = "cache"
	convertSpecsCommand  = "convertspecs"
	// specsCommand regenerates specs/ and records the list of the tests that pass (`gate specs [--advance-source] <dir>`), records
	// it from specs/ as they are (`--record`), or is the focused gate's regeneration (`--summary`).
	specsCommand = "specs"
	// specStepCommand is the gate's spec step, which holds the tests of the list to passing.
	specStepCommand = "specstep"
	// passedRowsCommand merges two sides of specs/passed.txt in conflict (`gate passedrows union <base> <ours> <theirs> <out>`).
	passedRowsCommand = "passedrows"
	// seedCommand renews the three seeds (`gate seed [--staged | --from=<rev>]`, gate/seed).
	seedCommand = "seed"
	// chainCommand is the step that proves the host's seed reproduces itself (`gate chain`, gate/seed).
	chainCommand = "chain"
	// summaryFlag has gate specs say in a line what its run counted, as the focused gate's step does.
	summaryFlag = "--summary"
	// convertSpecsCompilerFlag names the compiler that gate convertspecs formats and fixes with.
	convertSpecsCompilerFlag = "--compiler="
	// fromSeedFlag has gate compiler build bin/minimaxon from the seed whether or not it is current.
	fromSeedFlag = "--from-seed"
)

// gateBuilder is the compiler that builds gate/: the host's seed, which compiles gate/ by the rule that gate/ uses only what the
// seed compiles (gate/README.md), since gate/ owns the compiler of every other command (gate/compilers); on a host with no seed
// (arm64 Linux, which runs the suites of a compiler another host built) the compiler of the suites. The gate sets it once, when
// it knows the host and the compiler.
var gateBuilder string

// gateProgramVariable carries the build of gate/ that the gate made to the lanes it starts, as the digest of the fingerprint of
// its inputs and the executable, so that a lane runs it and never builds it again over the one the other lanes are running.
const gateProgramVariable = "MINIMAXON_GATE_PROGRAM"

// gateBuilds holds the build of gate/ this run made, by the fingerprint of what it was built from, so that a run builds it once
// while its inputs stay as they are and again after a rebase changed them.
var gateBuilds sync.Mutex

// gateProgram is gate/ built by gateBuilder.
func gateProgram() (string, error) {
	gateBuilds.Lock()
	defer gateBuilds.Unlock()
	if gateBuilder == "" {
		return "", errors.New("gate: no compiler to build gate/ with: the host has no seed")
	}
	fingerprint, err := gateFingerprint()
	if err != nil {
		return "", err
	}
	if kept, exe, ok := strings.Cut(os.Getenv(gateProgramVariable), " "); ok && kept == fingerprint && isFile(exe) {
		return exe, nil
	}
	if err := os.MkdirAll(binDirName, 0o755); err != nil {
		return "", err
	}
	exe := abs(filepath.Join(binDirName, gateSource+filepath.Ext(gateBuilder)))
	out, err := hosts.OutputArgs(gateBuilder, exe)
	if err != nil {
		return "", err
	}
	if err := quiet(nil, gateBuilder, append([]string{"build", gateSource}, out...)...); err != nil {
		return "", err
	}
	if err := os.Setenv(gateProgramVariable, fingerprint+" "+exe); err != nil {
		return "", err
	}
	return exe, nil
}

// gateFingerprint is the digest of the names, sizes and times of the files a build of gate/ reads: a change of any, as a rebase
// makes, changes it. It is no stamp of their content, which is gate/'s to take (gate/stamp), and it is enough to tell this run's
// builds apart.
func gateFingerprint() (string, error) {
	var b strings.Builder
	for _, root := range []string{gateBuilder, gateSource, "runtime", "stdlib"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if skipsProducts(d, path, root) {
				return filepath.SkipDir
			}
			if d.IsDir() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			fmt.Fprintf(&b, "%s %d %d\n", path, info.Size(), info.ModTime().UnixNano())
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:]), nil
}

// maxonGate runs a command of the gate written in Maxon with the gate's standard streams; it inherits the machine's lock,
// which this process holds.
func maxonGate(command string, args ...string) error {
	gate, err := gateProgram()
	if err != nil {
		return err
	}
	return run(nil, gate, append([]string{command}, args...)...)
}

// maxonGateOutput runs a command of the gate written in Maxon and gives the lines it wrote to standard output, failing with
// what it wrote when it fails.
func maxonGateOutput(command string, args ...string) ([]string, error) {
	gate, err := gateProgram()
	if err != nil {
		return nil, err
	}
	out, err := output(nil, "", gate, append([]string{command}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("%s%w", out, err)
	}
	return strings.Split(strings.TrimRight(strings.ReplaceAll(out, "\r\n", "\n"), "\n"), "\n"), nil
}

// lastLine is the last line a command of gate/ wrote, which is what it answers.
func lastLine(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return lines[len(lines)-1]
}

// currentCompiler is bin/minimaxon made of the sources as they are, which gate compiler builds from the seed first when it is
// missing or of other sources (gate/compilers).
func currentCompiler(h host) (string, error) {
	if err := maxonGate(compilerCommand); err != nil {
		return "", err
	}
	return abs(h.compiler("minimaxon")), nil
}

// converterProgram is convert/ built by the compiler of the sources as they are (gate program, gate/programs).
func converterProgram() (string, error) {
	lines, err := maxonGateOutput(programCommand, converterSource)
	if err != nil {
		return "", err
	}
	return lastLine(lines), nil
}

// selfBuildArgs are the arguments that have the compiler build self/ to the executable at path, with the flags every build of
// the compiler takes and then extra (gate selfargs, gate/compilers).
func selfBuildArgs(compiler, path string, extra ...string) ([]string, error) {
	return maxonGateOutput(selfArgsCommand, append([]string{compiler, path}, extra...)...)
}

// buildArgs are the arguments that have the compiler build with args to the executable at path.
func buildArgs(compiler, path string, args ...string) ([]string, error) {
	out, err := hosts.OutputArgs(compiler, path)
	if err != nil {
		return nil, err
	}
	return append(append([]string{"build"}, args...), out...), nil
}

// pathsDigest is the stamp digest of the files at paths, a directory standing for every file below it, without the files named
// in exclude, by their full names (gate digest, gate/stamp).
func pathsDigest(paths []string, exclude []string) (string, error) {
	return pathsDigestExcept(paths, exclude, nil)
}

// pathsDigestExcept is pathsDigest without the files whose names end in one of the suffixes too.
func pathsDigestExcept(paths, exclude, suffixes []string) (string, error) {
	var args []string
	for _, file := range exclude {
		args = append(args, "--exclude="+file)
	}
	for _, suffix := range suffixes {
		args = append(args, "--exclude-suffix="+suffix)
	}
	lines, err := maxonGateOutput(digestCommand, append(args, slices.Clone(paths)...)...)
	if err != nil {
		return "", err
	}
	return lastLine(lines), nil
}

// fileDigest is the stamp digest of one file.
func fileDigest(path string) (string, error) {
	return pathsDigest([]string{path}, nil)
}
