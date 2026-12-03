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
