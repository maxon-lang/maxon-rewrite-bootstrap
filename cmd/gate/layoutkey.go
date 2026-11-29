package main

import (
	"fmt"
	"path/filepath"
)

// layoutCachePath is where a conversion of the specs keeps the layout of each snippet it formatted (cmd/convert,
// --layout-cache), and layoutScratchDir where the snippets are written for the compiler to format. The directory is not
// the one of temporary files, in which Windows took ten times as long to read the files just written there.
var (
	layoutCachePath  = filepath.Join(binDirName, "specs-layout.cache")
	layoutScratchDir = filepath.Join(binDirName, "specs-layout")
)

// formatterInputs is what the layout the compiler's fmt gives a text is a function of, so that a conversion that is told
// their digest (layoutKey) may reuse the layouts of a run before. fmt reads a file and calls syntax.formatSource, whose
// module names only ast, diag and table (README, "Packages"; TestFormatterInputsNameNoOtherModule holds the list to
// that), and the compiler is built from the runtime and the library as well. It is not the compiler's bytes, which a change
// to the checker, the backend or anything else that no layout reads would change as well; that the compiler's code generator
// makes the formatter's code as it should is the one thing the key leaves to the compiler's own tests.
var formatterInputs = []string{
	filepath.Join("self", "syntax"),
	filepath.Join("self", "ast"),
	filepath.Join("self", "diag"),
	filepath.Join("self", "table"),
	filepath.Join("self", "driver", "fmt.maxon"),
	"runtime",
	"stdlib",
}

// layoutKey names the formatter for the conversion's cache of layouts.
func layoutKey() (string, error) {
	digest, err := pathsDigest(formatterInputs, nil)
	if err != nil {
		return "", fmt.Errorf("layout key: %w", err)
	}
	return digest, nil
}
