package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// testGate is gate/ for the tests that run it: the build that the gate which runs the tests made (gateProgramVariable), or one
// that the host's seed makes once for them when they run alone.
var testGate = sync.OnceValues(func() (string, error) {
	if _, exe, ok := strings.Cut(os.Getenv(gateProgramVariable), " "); ok && isFile(exe) {
		return exe, nil
	}
	h, err := currentHost()
	if err != nil {
		return "", err
	}
	if h.seed == "" {
		return "", errors.New("the host has no seed to build gate/ with")
	}
	root, err := testRepoRoot()
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp("", "minimaxon-testgate-")
	if err != nil {
		return "", err
	}
	exe := filepath.Join(dir, gateSource+h.exe)
	cmd := exec.Command(filepath.Join(root, h.seed), "build", gateSource, "--output="+exe)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("%s%w", out, err)
	}
	return exe, nil
})

// testRepoRoot is the repository's root, from the directory of the tests.
func testRepoRoot() (string, error) {
	return filepath.Abs(filepath.Join("..", ".."))
}

// The tests list the steps of the suites and of gate check with testGate, run from the repository's root as the gate runs it.
func init() {
	listSuiteSteps = func(args []string) ([]string, error) {
		return testGateLines(append([]string{suitesCommand}, args...))
	}
	listCheckSteps = func() ([]string, error) {
		return testGateLines([]string{checkCommand, checkListFlag})
	}
}

// testGateLines are the lines that testGate writes to standard output for the arguments.
func testGateLines(args []string) ([]string, error) {
	exe, err := testGate()
	if err != nil {
		return nil, err
	}
	root, err := testRepoRoot()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s%w", out, err)
	}
	return strings.Split(strings.TrimRight(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n"), "\n"), nil
}
