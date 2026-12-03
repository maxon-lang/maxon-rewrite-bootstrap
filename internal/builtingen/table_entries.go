package main

import (
	"fmt"
	"os"
	"strings"
)

// entriesPath is the table of the runtime's entries, from the repository's root, and entriesFile the same from this
// directory, where go generate runs the generator.
const (
	entriesPath = "self/ir/runtime_entries.tsv"
	entriesFile = "../../" + entriesPath
)

// units, entries and runtimeFunctions are the rows of self/ir/runtime_entries.tsv, which gen/builtin checks too.
var units, entries, runtimeFunctions = loadEntries()

// entryColumns is how many columns a row of each kind has.
var entryColumns = map[string]int{"unit": 3, "entry": 7, "function": 3}

// loadEntries reads the table of the runtime's entries, and stops the generator with the reader's message where it cannot.
func loadEntries() ([]unit, []entry, []runtimeFunction) {
	text, err := os.ReadFile(entriesFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "builtingen: %s cannot be read\n", entriesPath)
		os.Exit(1)
	}
	var us []unit
	var es []entry
	var fs []runtimeFunction
	for n, line := range strings.Split(string(text), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.Split(line, "\t")
		need, ok := entryColumns[cols[0]]
		switch {
		case !ok:
			err = fmt.Errorf("%q is no kind of row", cols[0])
		case len(cols) != need:
			err = fmt.Errorf("a %s row has %d tab-separated columns, found %d", cols[0], need, len(cols))
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "builtingen: %s:%d: %v\n", entriesPath, n+1, err)
			os.Exit(1)
		}
		switch cols[0] {
		case "unit":
			us = append(us, unit{Key: cols[1], Doc: cols[2]})
		case "entry":
			es = append(es, entry{Name: cols[1], Symbol: cols[2], Unit: cols[3], Role: cols[4], Arrays: cols[5], Doc: cols[6]})
		case "function":
			fs = append(fs, runtimeFunction{Entry: cols[1], Sig: cols[2]})
		}
	}
	return us, es, fs
}

// unit is a code unit of the backend's runtime, or a place an entry lives that has no code of its own.
type unit struct {
	Key string // ir.RtUnit+Key
	Doc string
}

// The roles of a runtime symbol.
const (
	// roleCall is an entry the IR calls with a CallRuntimeInstr, which the interpreter runs in entry+Name.
	roleCall = "call"
	// roleInternal is code that only the backend's own code calls.
	roleInternal = "internal"
	// roleGlobal is a global the code reads, which no unit defines through the table.
	roleGlobal = "global"
)

// entry is a symbol the runtime defines (README, "The IR").
type entry struct {
	Name   string // ir.Rt+Name
	Symbol string
	Unit   string // a unit's Key
	Role   string
	Doc    string
	// Arrays is what a call of the entry does to an array or a byte array it is given, one of arrayEffects: only reads it,
	// writes its elements where they lie, or may grow, free, keep or replace it. The frame areas take an array that only
	// entries of the first two kinds are given (ir.onlyReads, ir.writesInPlace, opt.leavesAlone).
	Arrays string
}

// The values of an entry's Arrays column.
const (
	arraysRead   = "read"
	arraysWrite  = "write"
	arraysChange = "change"
)

var arrayEffects = []string{arraysRead, arraysWrite, arraysChange}

// runtimeFunction is the function of the runtime's source (runtime/) that defines an entry, so that self links a call of
// the entry to it: Sig is its signature as the runtime declares it, "name(param Type, ...) Result", with a parameter's
// convention before its name when it is not let. Code calls it as it calls any function of the program, so the entry is
// called the same way whichever compiler emits the call; `minimaxon check runtime` holds the runtime to these signatures.
type runtimeFunction struct {
	Entry string // an entry's Name
	Sig   string
}
