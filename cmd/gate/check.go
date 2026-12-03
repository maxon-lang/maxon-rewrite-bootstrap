package main

import (
	"errors"
	"io/fs"
	pathpkg "path"
	"path/filepath"
	"strings"
)

// The gate is gate/'s (gate check, gate/check): this gate runs it as a command of gate/.

// generatedMarker is what a generator's output has in its name.
const generatedMarker = "_gen."

// isGeneratedFile tells whether a path, with slashes, is a file that a generator writes: the one rule that the focused gate's
// choice of the generators and a landing's choice of what to write again go by, as gate/check's check of the generators does.
func isGeneratedFile(path string) bool {
	return strings.Contains(pathpkg.Base(path), generatedMarker)
}

// regenerateGenerated runs the generators, which write the generated files again from their inputs: those of gen/, built by
// the seed (gate generate), since the compiler of the sources is built from what they write.
func regenerateGenerated(h host) error {
	return maxonGate(generateCommand)
}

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
