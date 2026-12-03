package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// layoutKey stands for the compiler's fmt by the modules whose code it runs, so a module of the key that came to name another
// would leave a change of that one out of it. The modules are the ones of the key (README, "Packages"), and none of them may
// name a module below it in the list.
func TestFormatterInputsNameNoOtherModule(t *testing.T) {
	modules, err := os.ReadDir(filepath.Join("..", "..", "self"))
	if err != nil {
		t.Fatal(err)
	}
	inKey := map[string]bool{}
	for _, input := range formatterInputs {
		parts := strings.Split(filepath.ToSlash(input), "/")
		if parts[0] == "self" && len(parts) == 2 {
			inKey[parts[1]] = true
		}
	}
	if len(inKey) == 0 {
		t.Fatal("no module of self/ among the formatter's inputs")
	}
	var others []string
	for _, m := range modules {
		if m.IsDir() && !inKey[m.Name()] {
			others = append(others, regexp.QuoteMeta(m.Name()))
		}
	}
	// A member of a type, as Phase.resolve is, is no module's name: the word before the dot is not one of a path.
	names := regexp.MustCompile(`(?:^|[^.\w])(` + strings.Join(others, "|") + `)\.[A-Za-z_]`)
	for module := range inKey {
		dir := filepath.Join("..", "..", "self", module)
		files, err := filepath.Glob(filepath.Join(dir, "*.maxon"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no source in %s: %v", dir, err)
		}
		for _, file := range files {
			if strings.HasPrefix(filepath.Base(file), ".") {
				continue // .maxon/, where `minimaxon test` stages its copy, which a pattern's * matches
			}
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			for n, line := range strings.Split(string(data), "\n") {
				code, _, _ := strings.Cut(line, "//")
				if found := names.FindString(code); found != "" {
					t.Errorf("%s:%d names %s, a module the formatter's key (formatterInputs) leaves out", file, n+1, found)
				}
			}
		}
	}
}
