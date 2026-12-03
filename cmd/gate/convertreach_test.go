package main

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The focused gate does not regenerate specs/ for a change of convert/builtins_gen.maxon (libraryOnlyTables), because the
// conversion of the spec tests never consults the table in it. This holds the converter to that, so that the gate's rule cannot
// go on skipping a regeneration that the converter has begun to need: a function that calls the table is reached from the spec
// entry point only through an `if kind == InputKind.sourceFile` that the spec conversion does not take. The reach is by name
// over the source's lines, so it takes every function or method of a name for the one called, and can only over-report.

const (
	convertDir    = "../../" + converterSource
	specEntry     = "convertSpec"
	libraryEntry  = "convertProgram"
	generatedFile = "builtins_gen.maxon"
	libraryKind   = "kind == InputKind.sourceFile"
)

var builtinTables = []string{"isBuiltinName"}

var (
	functionStart = regexp.MustCompile(`^\s*(?:static\s+)?function\s+(\w+)\s*\(`)
	labelledEnd   = regexp.MustCompile(`^\s*end '(\w+)'`)
	blockLabel    = regexp.MustCompile(`'(\w+)'\s*$`)
	identifier    = regexp.MustCompile(`[A-Za-z_]\w*`)
)

// converterFunction is one function of the converter: its name and the lines of its body.
type converterFunction struct {
	name string
	body []string
}

type converterCode struct {
	// funcs are the declarations of each function name, and tableUsers the names of those that name a table.
	funcs      map[string][]converterFunction
	tableUsers map[string]bool
	// outside is where a table is named outside a function, which runs whatever is converted.
	outside []string
}

func parseConverter(t *testing.T) converterCode {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(convertDir, "*.maxon"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no source of the converter in %s: %v", convertDir, err)
	}
	src := converterCode{funcs: map[string][]converterFunction{}, tableUsers: map[string]bool{}}
	for _, file := range files {
		base := filepath.Base(file)
		if base == generatedFile || strings.HasPrefix(base, ".") {
			continue
		}
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var open *converterFunction
		for line := range strings.SplitSeq(string(text), "\n") {
			code := codeOf(line)
			if open == nil {
				if m := functionStart.FindStringSubmatch(code); m != nil {
					open = &converterFunction{name: m[1]}
				} else if namesTable(code) {
					src.outside = append(src.outside, base)
				}
				continue
			}
			if m := labelledEnd.FindStringSubmatch(code); m != nil && m[1] == open.name {
				src.funcs[open.name] = append(src.funcs[open.name], *open)
				if slices.ContainsFunc(open.body, namesTable) {
					src.tableUsers[open.name] = true
				}
				open = nil
				continue
			}
			open.body = append(open.body, code)
		}
		if open != nil {
			t.Fatalf("%s: function %s has no end '%s'", base, open.name, open.name)
		}
	}
	return src
}

// codeOf is a line without a comment that is the whole line.
func codeOf(line string) string {
	if strings.HasPrefix(strings.TrimSpace(line), "//") {
		return ""
	}
	return line
}

func namesTable(code string) bool {
	return slices.ContainsFunc(identifier.FindAllString(code, -1), func(id string) bool { return slices.Contains(builtinTables, id) })
}

// writtenNames calls fn with each identifier that a run of the body can name; a run of a spec conversion (spec) does not take
// the block of an if that requires a library file, nor the statement after `then` of a single-line one, though it takes the
// condition.
func writtenNames(body []string, spec bool, fn func(string)) {
	skipping := ""
	for _, code := range body {
		if skipping != "" {
			if m := labelledEnd.FindStringSubmatch(code); m != nil && m[1] == skipping {
				skipping = ""
			}
			continue
		}
		if spec && strings.Contains(code, libraryKind) {
			if head, _, single := strings.Cut(code, " then "); single {
				code = head
			} else if m := blockLabel.FindStringSubmatch(code); m != nil {
				skipping = m[1]
			}
		}
		for _, id := range identifier.FindAllString(code, -1) {
			fn(id)
		}
	}
}

// reach is the names of the functions that a run from the entry can call, each with the function it was reached from.
func (s converterCode) reach(entry string, spec bool) map[string]string {
	seen := map[string]string{entry: ""}
	for work := []string{entry}; len(work) > 0; {
		from := work[0]
		work = work[1:]
		for _, fn := range s.funcs[from] {
			writtenNames(fn.body, spec, func(name string) {
				if _, declared := s.funcs[name]; !declared {
					return
				}
				if _, done := seen[name]; !done {
					seen[name] = from
					work = append(work, name)
				}
			})
		}
	}
	return seen
}

// callChain is the calls that lead from the entry to the function.
func callChain(seen map[string]string, name string) string {
	var path []string
	for ; name != ""; name = seen[name] {
		path = append(path, name)
	}
	slices.Reverse(path)
	return strings.Join(path, " -> ")
}

func TestSpecConversionNeverReadsTheBuiltinTables(t *testing.T) {
	src := parseConverter(t)
	if len(src.outside) > 0 {
		t.Errorf("%v name a built-in table outside a function: it is read whatever is converted, so a change of %s calls for the regeneration of specs/ (libraryOnlyTables in gate/check/focused.maxon)", src.outside, generatedFile)
	}
	// The library conversion reads the tables, so a run that finds none is a test that looks at nothing.
	library := src.reach(libraryEntry, false)
	if !slices.ContainsFunc(slices.Collect(maps.Keys(library)), func(n string) bool { return src.tableUsers[n] }) {
		t.Fatalf("%s reaches no function that names %v: this test no longer finds the tables' readers", libraryEntry, builtinTables)
	}
	spec := src.reach(specEntry, true)
	if _, ok := spec[libraryEntry]; !ok {
		t.Fatalf("%s does not reach %s: this test no longer follows the spec conversion", specEntry, libraryEntry)
	}
	for _, name := range slices.Sorted(maps.Keys(spec)) {
		if src.tableUsers[name] {
			t.Errorf("the conversion of a spec reaches %s, which names a built-in table (%s): a change of %s now calls for the regeneration of specs/, so take libraryOnlyTables out of conversionChange and interpretChange in gate/check/focused.maxon", name, callChain(spec, name), generatedFile)
		}
	}
}
