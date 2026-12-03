package main

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
)

// The gate is gate/'s (gate check, gate/check): this gate runs it as a command of gate/.

// skipsProducts is whether a walk from root leaves out the directory d at path: one whose name starts with a dot, which holds
// no module (the compiler's listDirectory), as `.maxon/`, where `minimaxon test` stages a copy of the sources it tests.
func skipsProducts(d fs.DirEntry, path, root string) bool {
	return d.IsDir() && path != root && strings.HasPrefix(d.Name(), ".")
}

// abs is a path from the repository's root made absolute, so that a command run in another directory finds it.
func abs(path string) string {
	full, err := filepath.Abs(path)
	if err != nil {
		panic(errors.New("gate: the working directory has no absolute path"))
	}
	return full
}
