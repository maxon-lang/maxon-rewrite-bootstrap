package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestProgramKeyFollowsItsInputs holds the memo of built programs to what each was built from: a change to the program's
// source, the runtime, the library or the compiler, as a rebase makes, gives another key, so the program is built again.
func TestProgramKeyFollowsItsInputs(t *testing.T) {
	t.Chdir(t.TempDir())
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("convert/main.maxon", "a")
	write("runtime/rt.maxon", "r")
	write("stdlib/lib.maxon", "l")
	write("bin/minimaxon.exe", "c")
	compiler := filepath.Join("bin", "minimaxon.exe")
	key := func() string {
		t.Helper()
		k, err := programKey(compiler, converterSource)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	first := key()
	if key() != first {
		t.Fatal("the key of unchanged inputs changed")
	}
	seen := map[string]string{first: "the first inputs"}
	for _, change := range [][2]string{{"convert/main.maxon", "b"}, {"convert/new.maxon", "n"}, {"runtime/rt.maxon", "s"}, {"stdlib/lib.maxon", "m"}, {compiler, "d"}} {
		write(change[0], change[1])
		k := key()
		if was, ok := seen[k]; ok {
			t.Fatalf("a change of %s left the key of %s", change[0], was)
		}
		seen[k] = change[0]
	}
}
