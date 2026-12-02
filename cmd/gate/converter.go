package main

import (
	"os"
	"path/filepath"
	"sync"
)

// converterSource is the converter's program, which reads maxon's library files and spec tests and writes them in minimaxon's
// syntax and layout (README, "The standard library").
const converterSource = "convert"

// converters are the converters this run of the gate has built, by the compiler that built each: one build serves every
// conversion of the run, the library's and the specs'.
var converters struct {
	sync.Mutex
	built map[string]string
}

// converterProgram is convert/ built by the compiler, in bin/ beside it, built the first time the run asks for it. It is built
// by the compiler of the run, as everything the gate runs of Maxon is, so that it is of the sources as they are on every host.
func converterProgram(compiler string) (string, error) {
	converters.Lock()
	defer converters.Unlock()
	if exe, ok := converters.built[compiler]; ok {
		return exe, nil
	}
	if err := os.MkdirAll(binDirName, 0o755); err != nil {
		return "", err
	}
	exe := abs(filepath.Join(binDirName, converterSource+filepath.Ext(compiler)))
	args, err := buildArgs(compiler, exe, converterSource)
	if err != nil {
		return "", err
	}
	if err := quiet(nil, compiler, args...); err != nil {
		return "", err
	}
	if converters.built == nil {
		converters.built = map[string]string{}
	}
	converters.built[compiler] = exe
	return exe, nil
}
