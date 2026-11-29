package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The directive is the runner's own (self/driver/test.maxon), so a program the runner leaves out of a target's compile is one
// that this step stages.
func TestUnsupportedTargetsDirectiveIsTheRunners(t *testing.T) {
	text, err := os.ReadFile(filepath.Join("..", "..", "self", "driver", "test.maxon"))
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("let unsupportedTargetsPrefix = %q", unsupportedTargetsDirective)
	if !strings.Contains(string(text), want+"\n") {
		t.Errorf("self/driver/test.maxon has no `%s`: unsupportedTargetsDirective no longer follows the runner", want)
	}
}

func TestUnsupportedOn(t *testing.T) {
	for _, c := range []struct {
		text string
		want bool
	}{
		{"// unsupported-targets: x64-windows\nfunction main()\n", true},
		{"function main()\n  // unsupported-targets: x64-linux,  x64-windows , arm64-macos\n", true},
		{"// unsupported-targets: x64-linux, arm64-macos\n", false},
		{"// unsupported-targets: x64-windows-gnu\n", false},
		{"// directive: (Get-Content f).Replace(\"// unsupported-targets: x64-windows`n\", '')\n", false},
		{"function main()\n", false},
	} {
		if got := unsupportedOn(c.text, "x64-windows"); got != c.want {
			t.Errorf("%q: %v, want %v", c.text, got, c.want)
		}
	}
}

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for path, text := range files {
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// The programs that a target does not run are found by their directive, a project as its directory and not by its files, and
// the benchmarks are no part of the corpus; staged, each is at its path below the corpus, which is how the runner knows its tier.
func TestProgramsTheHostSkipsAreStagedAtTheirPaths(t *testing.T) {
	const marked = "// unsupported-targets: x64-windows\nfunction main()\nend 'main'\n"
	const plain = "function main()\nend 'main'\n"
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"run/os-io-on-linux.maxon":         marked,
		"run/adds.maxon":                   plain,
		"runtime/a-listener.maxon":         marked,
		"modules/a-project/main.maxon":     plain,
		"modules/a-project/other.maxon":    marked,
		"modules/a-project/sub/more.maxon": marked,
		"modules/a-plain-project/m.maxon":  plain,
		"bench/timers.maxon":               marked,
		"run/notes.txt":                    marked,
	})
	units, err := programsSkippedOn(root, "x64-windows")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"modules/a-project", "run/os-io-on-linux.maxon", "runtime/a-listener.maxon"}; !slices.Equal(units, want) {
		t.Fatalf("units %v, want %v", units, want)
	}
	if other, err := programsSkippedOn(root, "x64-linux"); err != nil || len(other) != 0 {
		t.Fatalf("for x64-linux: %v, %v, want none", other, err)
	}
	staged := filepath.Join(t.TempDir(), corpusDir)
	if err := stagePrograms(root, staged, units); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"run/os-io-on-linux.maxon", "runtime/a-listener.maxon", "modules/a-project/main.maxon", "modules/a-project/other.maxon", "modules/a-project/sub/more.maxon"} {
		if _, err := os.Stat(filepath.Join(staged, filepath.FromSlash(path))); err != nil {
			t.Errorf("%s is not staged: %v", path, err)
		}
	}
	for _, path := range []string{"run/adds.maxon", "modules/a-plain-project", "bench", "run/notes.txt"} {
		if _, err := os.Stat(filepath.Join(staged, filepath.FromSlash(path))); err == nil {
			t.Errorf("%s is staged", path)
		}
	}
}
