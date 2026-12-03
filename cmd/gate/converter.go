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

// gateSource is the gate written in Maxon (gate/, gate/README.md): the commands of this one that are ported, which it runs
// under the machine's lock until the last of them is ported.
const gateSource = "gate"

// gateTestStep is the step that runs the tests of gate/.
const gateTestStep = "gate's tests"

// selfabCommand is gate selfab, which gate/ runs.
const selfabCommand = "selfab"

// cachedRebuildCommand is the command of gate/ that times a rebuild of self/ after a touch of one module (timeCachedRebuild).
const cachedRebuildCommand = "cachedrebuild"

// gateProgram is gate/ built by the compiler of the sources as they are.
func gateProgram(h host) (string, error) {
	compiler, err := currentCompiler(h)
	if err != nil {
		return "", err
	}
	return maxonProgram(compiler, gateSource)
}

// maxonGate runs a command of the gate written in Maxon with the gate's standard streams; it inherits the machine's lock,
// which this process holds.
func maxonGate(h host, command string, args []string) error {
	gate, err := gateProgram(h)
	if err != nil {
		return err
	}
	return run(nil, gate, append([]string{command}, args...)...)
}

// maxonPrograms are the programs of the repository this run of the gate has built, each by what it was built from
// (programKey): one build serves every use of the run while those stay as they are, as the library's and the specs'
// conversions share the converter, and a landing that rebases between its checks builds the program again from what the
// rebase left, never running one made before it.
var maxonPrograms struct {
	sync.Mutex
	built map[string]string
}

// converterProgram is convert/ built by the compiler (maxonProgram).
func converterProgram(compiler string) (string, error) {
	return maxonProgram(compiler, converterSource)
}

// programInputs are what a build of the program of the source directory by the compiler reads: the compiler, the program's
// own source, and the runtime and the library that every program is compiled with.
func programInputs(compiler, source string) []string {
	return []string{compiler, source, "runtime", "stdlib"}
}

// programKey is what a built program of the source directory stands for: the compiler and the source by name, and the
// content of every input of the build.
func programKey(compiler, source string) (string, error) {
	digest, err := pathsDigest(programInputs(compiler, source), nil)
	if err != nil {
		return "", err
	}
	return compiler + "\n" + source + "\n" + digest, nil
}

// maxonProgram is the program of the source directory built by the compiler, in bin/ beside it under the directory's name,
// built the first time the run asks for it of its inputs as they are. It is built by the compiler of the run, as everything
// the gate runs of Maxon is, so that it is of the sources as they are on every host; the build cache makes a build of
// unchanged sources cheap.
func maxonProgram(compiler, source string) (string, error) {
	maxonPrograms.Lock()
	defer maxonPrograms.Unlock()
	key, err := programKey(compiler, source)
	if err != nil {
		return "", err
	}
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
		maxonPrograms.built = map[string]string{}
	}
	maxonPrograms.built[key] = exe
	return exe, nil
}
