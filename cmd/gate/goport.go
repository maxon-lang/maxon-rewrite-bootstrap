package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// goPort is a generator while both its Go and its gen port are kept, to prove the port byte for byte: the files both read,
// the Go command, gen's generator, the files both write, the directories either writes its other files into, and the changes
// of the tables both must refuse alike.
type goPort struct {
	inputs  []string
	goDir   string
	genName string
	outputs []string
	dirs    []string
	cases   []portCase
}

// portCase is a change of one of a port's tables.
type portCase struct {
	table  string
	change tableChange
}

// goPorts are the ports proved while their Go generators are kept.
var goPorts = []goPort{builtinPort}

// builtinPort is the second step of the port of internal/builtingen: the tables of the built-in functions and of the runtime's
// entries, which both generators read and check, and every output of builtingen. gen writes the runtime's copies besides.
var builtinPort = goPort{
	inputs: []string{"self/ast/builtins_types.tsv", "self/ir/runtime_entries.tsv", "self/ast/builtins_functions.tsv",
		"self/ast/builtins_library.tsv", "self/ast/builtins_raw.tsv", "runtime/textops.maxon", "runtime/ucd.maxon",
		"runtime/hashfold.maxon", "self/interp/*.maxon", "stdlib/system/file/managedFile.maxon", "stdlib/net/net/managedSocket.maxon",
		"stdlib/system/filepath/managedDirectory.maxon", "stdlib/system/debuggee/managedPages.maxon",
		"stdlib/system/debuggee/managedHandle.maxon", "stdlib/system/machinepin/managedPin.maxon", "stdlib/system/sampler/Sampler.maxon",
		"stdlib/system/sharedmemory/managedSegment.maxon"},
	goDir:   "internal/builtingen",
	genName: "builtin",
	outputs: []string{"self/ast/builtins_gen.maxon", "self/ast/builtins_record_gen.maxon", "self/ir/runtime_gen.maxon",
		"self/ir/intrinsics_gen.maxon", "self/check/builtins_gen.maxon", "self/interp/builtins_gen.maxon", "convert/builtins_gen.maxon"},
	dirs:  []string{"self/syntax"},
	cases: builtinCases,
}

// entriesTable and functionsTable are the tables builtinCases change.
const (
	entriesTable   = "self/ir/runtime_entries.tsv"
	functionsTable = "self/ast/builtins_functions.tsv"
	rawTable       = "self/ast/builtins_raw.tsv"
)

// builtinCases are changes of the tables that a reader or a check of their rows refuses, and ones that generate. The checks of
// the entries alone are gen's since its first part, which proved them.
var builtinCases = []portCase{
	{entriesTable, tableChange{{"", "entry\tLate\trt.late\tRuntime\tcall\tread\ta call the interpreter has no function for\n"}}},
	{entriesTable, tableChange{{"", "entry\tLate\trt.late\tRuntime\tinternal\twrite\tan internal entry\nfunction\tLate\tlate(at Count) String\n"}}},
	{functionsTable, tableChange{{"", "bogus\tx\n"}}},
	{functionsTable, tableChange{{"", "raw\tx\ty\t-\n"}}},
	{functionsTable, tableChange{{"", "function\tArray\tx\n"}}},
	{functionsTable, tableChange{{"\tArrayCreate\tchecked\t", "\tArrayCreate\tchecked shiny\t"}}},
	{functionsTable, tableChange{{"\tArrayCreate\tchecked\t", "\tArrayCreate\tchecked width=eight\t"}}},
	{functionsTable, tableChange{{"function\tArray\tcreate\tstatic", "function\tArray\tcreate\tstatics"}}},
	{functionsTable, tableChange{{"function\tArray\tcreate\tstatic", "function\t-\tcreate\tstatic"}}},
	{functionsTable, tableChange{{"function\tArray\tcreate\tstatic", "function\tArrays\tcreate\tstatic"}}},
	{functionsTable, tableChange{{"\tSelf\t-\tArrayCreate\t", "\tSelf\tCastErr\tArrayCreate\t"}}},
	{functionsTable, tableChange{{"\tSelf\t-\tArrayCreate\t", "\tSelves\t-\tArrayCreate\t"}}},
	{functionsTable, tableChange{{"\tSelf\t-\tArrayCreate\t", "\tArray\t-\tArrayCreate\t"}}},
	{functionsTable, tableChange{{"count ElementIndex\tSelf\t-\tArrayCreate\t", "count Element Index\tSelf\t-\tArrayCreate\t"}}},
	{functionsTable, tableChange{{"\tArrayCreate\tchecked\t", "\tArrayCreate\tchecked generic=T\t"}}},
	{functionsTable, tableChange{{"\tArrayCreate\tchecked\t", "\tArrayCreate\tchecked bound=Element:Shiny\t"}}},
	{functionsTable, tableChange{{"\tArrayCreate\tchecked\t", "\tArrayCreate\tchecked bound=Elements:Copyable\t"}}},
	{functionsTable, tableChange{{"\tArrayCreate\tchecked\t", "\tArrayCreate\tchecked requires=nonEmpty\t"}}},
	{functionsTable, tableChange{{"\tArrayCreate\tchecked\t", "\tArrayCreate\tchecked requires=some\t"}}},
	{functionsTable, tableChange{{"\tArrayCreate\tchecked\t", "\tArrayCreate\tchecked spans=Concat\t"}}},
	{functionsTable, tableChange{{"\tArrayCreate\tchecked\t", "\tArrayCreate\tunchecked\t"}}},
	{functionsTable, tableChange{{"\tArrayCreate\tchecked\t", "\tArrayCreate\tchecked whole=0\t"}}},
	{functionsTable, tableChange{{"\tArrayCreate\tchecked\t", "\tArrayCreate\tchecked\tsomething else\t"}}},
	{functionsTable, tableChange{{"\tArrayCreate\tchecked\t", "\tArrayCreate\t-\t"}}},
	{functionsTable, tableChange{{"\tArrayCreateZeroed\tchecked field=ArrayCreateZeroed\t", "\tArrayCreateZeroed\tchecked\t"}}},
	{functionsTable, tableChange{{"\tArrayCreateZeroed\t", "\tEnumHash\t"}}},
	{functionsTable, tableChange{{"\tArrayCount\tmeasure=count\t-\nfunction\tArray\tisEmpty", "\tArrayCount\tmeasure=count checked\t-\nfunction\tArray\tisEmpty"}}},
	{functionsTable, tableChange{{"\tArrayCount\t-\t-", "\tArrayCount\tmeasure=isEmpty\t-"}}},
	{functionsTable, tableChange{{"\tArrayCount\t-\t-", "\tArrayCount\tmeasure=length\t-"}}},
	{functionsTable, tableChange{{"\tArrayClear\tbound=T:Droppable\t-", "\tArrayClear\tbound=T:Droppable count=grow\t-"}}},
	{functionsTable, tableChange{{"\tArrayCount\tmeasure=count\t-\nfunction\tArray\tisEmpty", "\tArrayCount\tmeasure=count count=grow\t-\nfunction\tArray\tisEmpty"}}},
	{functionsTable, tableChange{{"\tArrayReadWord64Proven\tfield=ArrayReadWord64Proven requires=room width=8", "\tArrayReadWord64Proven\tfield=ArrayReadWord64Proven requires=room width=4"}}},
	{functionsTable, tableChange{{"\tArrayReadWord64Proven\tfield=ArrayReadWord64Proven requires=room width=8", "\tArrayReadWord64Proven\tfield=ArrayReadWord64Proven requires=room"}}},
	{functionsTable, tableChange{{"\tArrayReadWord64Proven\tfield=ArrayReadWord64Proven", "\tArrayReadWord64Proven\tfield=ArrayReadWord64Unproven"}}},
	{functionsTable, tableChange{{"function\tArray\treadWord64\t-\tat Count\tWord64\t-", "function\tArray\treadWord64\t-\tat Count\tWord32\t-"}}},
	{functionsTable, tableChange{{"function\tArray\treadWord64\t-\tat Count\tWord64\t-", "function\tArray\treadWord64\t-\tat Count\tWord64\tArrayError"}}},
	{functionsTable, tableChange{{"\tArrayGet\tlends place requires=indexBelow", "\tArrayGet\tlends place requires=range"}}},
	{functionsTable, tableChange{{"\tArrayGet\tlends place requires=indexBelow", "\tArrayGet\tlends place requires=room width=2"}}},
	{functionsTable, tableChange{{"\tArrayGet\tlends place requires=indexBelow", "\tArrayGet\tlends place width=2"}}},
	{functionsTable, tableChange{{"\tArrayGet\tlends place requires=indexBelow proven=ArrayGetProven", "\tArrayGet\tlends place requires=indexBelow"}}},
	{functionsTable, tableChange{{"\tStringFrom\tspans=BytesToStringSpan", "\tStringFrom\tspans=Concat"}}},
	{functionsTable, tableChange{{"\tStringFrom\tspans=BytesToStringSpan", "\tStringFrom\tspans=Alloc"}}},
	{functionsTable, tableChange{{"\tStringFrom\tspans=BytesToStringSpan", "\tStringFrom\tspans=BytesToStringSpan whole=1"}}},
	{functionsTable, tableChange{{"\tStringFrom\tspans=BytesToStringSpan", "\tStringFrom\tspans=inline"}}},
	{functionsTable, tableChange{{"mode FilePermission = normal", "mode FilePermission = abnormal"}}},
	{functionsTable, tableChange{{"mode FilePermission = normal", "mutates mode FilePermission = normal"}}},
	{functionsTable, tableChange{{"function\t-\tfreeze\t-", "function\t-\tfreeze\tmutates"}}},
	{functionsTable, tableChange{{"\tFreeze\tchecked generic=T:Droppable", "\tFreeze\tchecked generic=T:Shiny"}}},
	{functionsTable, tableChange{{"\tFreeze\tchecked generic=T:Droppable", "\tFreeze\tchecked generic=U:Droppable"}}},
	{functionsTable, tableChange{{"function\t-\tfreeze\t-\tconsumes x T\tFrozen with T", "function\t-\tfreeze\t-\tconsumes x T\tSelf"}}},
	{rawTable, tableChange{{"\tRawLoad8\truntimeOnly\t", "\tRawLoad8\truntimeOnly mayOverlap\t"}}},
	{rawTable, tableChange{{"\tRawLoad16\truntimeOnly\t", "\tRawLoad8\truntimeOnly\t"}}},
	{rawTable, tableChange{{"function\tRaw\tloadByte\tstatic\taddress Count, offset Count\tByte", "function\tRaw\tloadByte\tstatic\taddress Count, offset Count\tByteArray"}}},
	{rawTable, tableChange{{"function\tRaw\tloadByte\tstatic\taddress Count, offset Count\tByte", "function\tRaw\tloadByte\tstatic\taddress Count, offset (Count\tByte"}}},
	{},
}

// portsSameAsGo proves each port of goPorts, run after the Go generators have written the files: gen writes the same bytes over
// them; with the files deleted, gen's generator alone writes them again with the same bytes; and for each table of the port's
// cases both generators refuse it with the same message, or both write the same files.
func portsSameAsGo(gen string) error {
	sums := make([]map[string][32]byte, len(goPorts))
	for i, p := range goPorts {
		s, err := portHashes(p.outputs)
		if err != nil {
			return err
		}
		sums[i] = s
	}
	if err := quiet(nil, gen); err != nil {
		return err
	}
	for i, p := range goPorts {
		if err := portSameHashes(p, sums[i], "gen"); err != nil {
			return err
		}
		for _, path := range p.outputs {
			if err := os.Remove(path); err != nil {
				return err
			}
		}
		if err := quiet(nil, gen, p.genName); err != nil {
			return err
		}
		if err := portSameHashes(p, sums[i], "gen "+p.genName+" from scratch"); err != nil {
			return err
		}
		if err := portCasesSameAsGo(p, gen); err != nil {
			return err
		}
	}
	return nil
}

// portHashes is the content hash of each output.
func portHashes(outputs []string) (map[string][32]byte, error) {
	sums := map[string][32]byte{}
	for _, path := range outputs {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		sums[path] = sha256.Sum256(data)
	}
	return sums, nil
}

// portSameHashes fails naming the first output whose bytes are no longer the Go's.
func portSameHashes(p goPort, goSums map[string][32]byte, what string) error {
	sums, err := portHashes(p.outputs)
	if err != nil {
		return err
	}
	for _, path := range p.outputs {
		if sums[path] != goSums[path] {
			return fmt.Errorf("%s wrote %s other than %s writes it", what, path, p.goDir)
		}
	}
	return nil
}

// portCasesSameAsGo runs both generators on each table of the port's cases, each in a tree of its own, and fails naming the
// first table they disagree on.
func portCasesSameAsGo(p goPort, gen string) error {
	gen, err := filepath.Abs(gen)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "goport")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	goGen := filepath.Join(dir, filepath.Base(p.goDir)+filepath.Ext(gen))
	if err := quiet(nil, "go", "build", "-o", goGen, "./"+p.goDir); err != nil {
		return err
	}
	problems := make([]error, len(p.cases))
	var wg sync.WaitGroup
	for i, c := range p.cases {
		src := ""
		if c.table != "" {
			table, err := os.ReadFile(c.table)
			if err != nil {
				return err
			}
			if src, err = c.change.apply(string(table), c.table); err != nil {
				return err
			}
		}
		wg.Go(func() { problems[i] = portCaseSameAsGo(p, gen, goGen, filepath.Join(dir, fmt.Sprint(i)), c.table, src) })
	}
	wg.Wait()
	for i, problem := range problems {
		if problem != nil {
			return fmt.Errorf("%s changed by %q: %w", p.cases[i].table, p.cases[i].change, problem)
		}
	}
	return nil
}

// portCaseSameAsGo runs both generators in the tree, which a go.mod marks as the repository's root for the Go's readers, with
// the table changed to src (none for a case that changes none): the Go one from its own directory, from which it names its
// outputs ../../self/.
func portCaseSameAsGo(p goPort, gen, goGen, tree, table, src string) error {
	dirs := append([]string{p.goDir}, p.dirs...)
	for _, out := range p.outputs {
		dirs = append(dirs, filepath.Dir(out))
	}
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(tree, filepath.FromSlash(d)), 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(tree, "go.mod"), []byte("module goport\n"), 0o644); err != nil {
		return err
	}
	inputs, err := portInputs(p)
	if err != nil {
		return err
	}
	for _, in := range inputs {
		data, err := os.ReadFile(in)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(tree, filepath.Dir(filepath.FromSlash(in))), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(tree, filepath.FromSlash(in)), data, 0o644); err != nil {
			return err
		}
	}
	if table != "" {
		if err := os.WriteFile(filepath.Join(tree, filepath.FromSlash(table)), []byte(src), 0o644); err != nil {
			return err
		}
	}
	goMessage, goErr := output(nil, filepath.Join(tree, filepath.FromSlash(p.goDir)), goGen)
	goFiles, err := takePortOutputs(tree, p.outputs)
	if err != nil {
		return err
	}
	genMessage, genErr := output(nil, tree, gen, p.genName)
	genFiles, err := takePortOutputs(tree, p.outputs)
	if err != nil {
		return err
	}
	goMessage = portMessage(goMessage, filepath.Base(p.goDir)+": ", "panic: ")
	genMessage = portMessage(genMessage, "gen "+p.genName+": ")
	switch {
	case (goErr == nil) != (genErr == nil):
		return fmt.Errorf("%s says %q (%v) and gen %s %q (%v)", p.goDir, goMessage, goErr, p.genName, genMessage, genErr)
	case goMessage != genMessage:
		return fmt.Errorf("%s says %q and gen %s %q", p.goDir, goMessage, p.genName, genMessage)
	}
	for _, path := range p.outputs {
		if goFiles[path] != genFiles[path] {
			return fmt.Errorf("gen %s writes %s other than %s", p.genName, path, p.goDir)
		}
	}
	return nil
}

// portInputs are the port's inputs with each glob expanded, its outputs left out of what a glob matches.
func portInputs(p goPort) ([]string, error) {
	var out []string
	for _, in := range p.inputs {
		if !strings.Contains(in, "*") {
			out = append(out, in)
			continue
		}
		matches, err := filepath.Glob(filepath.FromSlash(in))
		if err != nil {
			return nil, err
		}
		for _, m := range matches {
			m = filepath.ToSlash(m)
			if !slices.Contains(p.outputs, m) {
				out = append(out, m)
			}
		}
	}
	return out, nil
}

// portMessage is the first line a generator wrote, without the prefix that names the program: the Go's reader panics on a row
// it cannot read, and its generator says what the check refused.
func portMessage(text string, prefixes ...string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	for _, p := range prefixes {
		line = strings.TrimPrefix(line, p)
	}
	return line
}

// takePortOutputs reads and removes the outputs written in the tree, by their path from its root.
func takePortOutputs(tree string, outputs []string) (map[string]string, error) {
	files := map[string]string{}
	for _, path := range outputs {
		full := filepath.Join(tree, filepath.FromSlash(path))
		data, err := os.ReadFile(full)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		files[path] = string(data)
		if err := os.Remove(full); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// tableChange is a change of a table: each of its pairs replaces the first place of its old text with its new, and an empty
// old text appends the new one.
type tableChange [][2]string

func (c tableChange) apply(table, path string) (string, error) {
	for _, pair := range c {
		if pair[0] == "" {
			table += pair[1]
			continue
		}
		if !strings.Contains(table, pair[0]) {
			return "", fmt.Errorf("the port's case %q no longer finds its place in %s", pair[0], path)
		}
		table = strings.Replace(table, pair[0], pair[1], 1)
	}
	return table, nil
}
