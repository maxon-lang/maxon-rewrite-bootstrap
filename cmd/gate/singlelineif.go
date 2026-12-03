package main

import (
	"fmt"
	"slices"
	"strings"
)

// singleLineIfStep is the step that holds the compiler's own source and library to the single-line form of an if.
const singleLineIfStep = "single-line ifs"

// singleLineIfRoots are the trees that keep a block if only where `rewrite --single-line-if` would (README, "The subset").
// tests/ is left out: its programs are written to say what they test, in either form.
var singleLineIfRoots = []string{"self", "runtime", "stdlib"}

// singleLineIfsAreWritten fails when the rewrite would write a block if of singleLineIfRoots as a single-line if, naming each one
// and the command that writes them. The files of stdlib/ that the converter (convert/) writes are held to it too, with no exception: the
// conversion writes its ifs by the same rule (the library's writeLineIfs), so a hit there is the converter diverging from the compiler's
// rule, to fix in the converter, since the next regeneration undoes a rewrite of the file.
func singleLineIfsAreWritten(h host, compiler string) error {
	rewrite := slices.Concat([]string{"rewrite", "--single-line-if"}, singleLineIfRoots)
	check := slices.Insert(slices.Clone(rewrite), 2, "--check")
	out, err := output(nil, "", compiler, check...)
	if err == nil {
		return nil
	}
	fix := strings.Join(slices.Concat([]string{h.compiler("minimaxon")}, rewrite), " ")
	return fmt.Errorf("%s%w\nthe block ifs listed above say the same as a single-line if: write them with\n  %s", out, err, fix)
}
