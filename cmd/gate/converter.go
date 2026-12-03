package main

import (
	"os"
	"path/filepath"
	"sync"
)

// converterSource is the converter's program, which reads maxon's library files and spec tests and writes them in minimaxon's
// syntax and layout (README, "The standard library").
const converterSource = "convert"

// generatorsSource is the program of the generators written in Maxon (gen/, README "Generated code"), which write *_gen.maxon
// files from their tables.
const generatorsSource = "gen"

// generatorsTestStep is the step that runs the tests of gen/.
const generatorsTestStep = "generators' tests"

// maxonPrograms are the programs of the repository this run of the gate has built, by the compiler that built each and their
// source: one build serves every use of the run, as the library's and the specs' conversions share the converter.
var maxonPrograms struct {
	sync.Mutex
	built map[[2]string]string
}

// converterProgram is convert/ built by the compiler (maxonProgram).
func converterProgram(compiler string) (string, error) {
	return maxonProgram(compiler, converterSource)
}

// maxonProgram is the program of the source directory built by the compiler, in bin/ beside it under the directory's name,
// built the first time the run asks for it. It is built by the compiler of the run, as everything the gate runs of Maxon is,
// so that it is of the sources as they are on every host; the build cache makes a build of unchanged sources cheap.
func maxonProgram(compiler, source string) (string, error) {
	maxonPrograms.Lock()
	defer maxonPrograms.Unlock()
	key := [2]string{compiler, source}
	if exe, ok := maxonPrograms.built[key]; ok {
		return exe, nil
	}
	if err := os.MkdirAll(binDirName, 0o755); err != nil {
		return "", err
	}
	exe := abs(filepath.Join(binDirName, source+filepath.Ext(compiler)))
	args, err := buildArgs(compiler, exe, source)
	if err != nil {
		return "", err
	}
	if err := quiet(nil, compiler, args...); err != nil {
		return "", err
	}
	if maxonPrograms.built == nil {
		maxonPrograms.built = map[[2]string]string{}
	}
	maxonPrograms.built[key] = exe
	return exe, nil
}
