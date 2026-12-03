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

// goPort is a generator while both its Go and its gen port are kept, to prove the port byte for byte: the table both read,
// the other tables the Go reads beside it, the Go command, gen's generator, the files both write, and the directories the Go
// writes its other files into.
type goPort struct {
	table   string
	inputs  []string
	goDir   string
	genName string
	outputs []string
	dirs    []string
	cases   []goTableChange
}

// goPorts are the ports proved while their Go generators are kept.
var goPorts = []goPort{builtinPort}

// builtinPort is part 1 of the second step of the port of internal/builtingen: the table of the runtime's entries, which both
// generators read and check. gen writes none of the files the Go does yet, so the proof is of their messages: on each changed
// table both refuse it with the same message, or both accept it. The Go writes its outputs into dirs, and gen its copies of
// the runtime's files.
var builtinPort = goPort{
	table: "self/ir/runtime_entries.tsv",
	inputs: []string{"self/ast/builtins_types.tsv", "runtime/textops.maxon", "runtime/ucd.maxon", "runtime/hashfold.maxon", "self/interp/*.maxon",
		"stdlib/system/file/managedFile.maxon", "stdlib/net/net/managedSocket.maxon", "stdlib/system/filepath/managedDirectory.maxon",
		"stdlib/system/debuggee/managedPages.maxon", "stdlib/system/debuggee/managedHandle.maxon",
		"stdlib/system/machinepin/managedPin.maxon", "stdlib/system/sampler/Sampler.maxon",
		"stdlib/system/sharedmemory/managedSegment.maxon"},
	goDir:   "internal/builtingen",
	genName: "builtin",
	dirs:    []string{"self/ast", "self/ir", "self/check", "self/interp", "self/syntax", "convert"},
	cases:   runtimeEntriesCases,
}

// runtimeEntriesCases are changes of the table of the runtime's entries that its reader or a check of its rows refuses, and
// one that generates.
var runtimeEntriesCases = []goTableChange{
	{{"", "bogus\tx\n"}},
	{{"", "unit\tExtra\n"}},
	{{"entry\tAlloc\trt.alloc\tRuntime\t", "entry\tAlloc\trt.alloc\tRuntimes\t"}},
	{{"entry\tAlloc\trt.alloc\tRuntime\tinternal", "entry\tAlloc\trt.alloc\tRuntime\tcalled"}},
	{{"entry\tAlloc\trt.alloc\tRuntime\tinternal\tchange", "entry\tAlloc\trt.alloc\tRuntime\tinternal\tchanges"}},
	{{"function\tFree\tfree(box Count)", "function\tAlloc\tfree(box Count)"}},
	{{"function\tFree\tfree(box Count)", "function\tFrees\tfree(box Count)"}},
	{{"function\tFree\tfree(box Count)", "function\tFree\tfree box Count"}},
	{{"function\tFree\tfree(box Count)", "function\tFree\t(box Count)"}},
	{{"function\tFree\tfree(box Count)", "function\tFree\tfree(mutates box Count)"}},
	{{"function\tFree\tfree(box Count)", "function\tFree\tfree(box Array with Byte)"}},
	{{"function\tFree\tfree(box Count)", "function\tFree\tfree(box Count) ByteArray"}},
	{{"function\tFree\tfree(box Count)", "function\tFree\tfree(box Coun)"}},
	{{"function\tFree\tfree(box Count)", "function\tFree\tfree(box Count, count)"}},
	{{"function\tFree\tfree(box Count)", "function\tFree\tfree(box: Count)"}},
	{{"function\tFree\tfree(box Count)", "function\tFree\tfree(box Count) "}},
	{{"", "entry\tLate\tg.late\tLinker\tglobal\tread\ta global\nfunction\tLate\tlate()\n"}},
	{{"entry\tPagesDrop\t", "entry\tPagesDropped\t"}},
	{{"entry\tPagesDrop\trt.pages.drop\tOs\tinternal", "entry\tPagesDrop\trt.pages.drop\tOs\tcall"}},
	{},
}

// portsSameAsGo proves each port of goPorts, run after the Go generators have written the files: gen writes the same bytes over
// them; with the files deleted, gen's generator alone writes them again with the same bytes; and for each table of the port's
// cases both generators refuse it with the same message, or both write the same files.
func portsSameAsGo(gen string) error {
	sums := make([]map[string][32]byte, len(goPorts))
	for i, p := range goPorts {
		s, err := goPortHashes(p.outputs)
		if err != nil {
			return err
		}
		sums[i] = s
	}
	if err := quiet(nil, gen); err != nil {
		return err
	}
	for i, p := range goPorts {
		if err := goPortSameHashes(p, sums[i], "gen"); err != nil {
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
		if err := goPortSameHashes(p, sums[i], "gen "+p.genName+" from scratch"); err != nil {
			return err
		}
		if err := goPortCasesSameAsGo(p, gen); err != nil {
			return err
		}
	}
	return nil
}

// goPortHashes is the content hash of each output.
func goPortHashes(outputs []string) (map[string][32]byte, error) {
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

// goPortSameHashes fails naming the first output whose bytes are no longer the Go's.
func goPortSameHashes(p goPort, goSums map[string][32]byte, what string) error {
	sums, err := goPortHashes(p.outputs)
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

// goPortCasesSameAsGo runs both generators on each table of the port's cases, each in a tree of its own, and fails naming the
// first table they disagree on.
func goPortCasesSameAsGo(p goPort, gen string) error {
	table, err := os.ReadFile(p.table)
	if err != nil {
		return err
	}
	gen, err = filepath.Abs(gen)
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
		src, err := c.apply(string(table), p.table)
		if err != nil {
			return err
		}
		wg.Go(func() { problems[i] = goPortCaseSameAsGo(p, gen, goGen, filepath.Join(dir, fmt.Sprint(i)), src) })
	}
	wg.Wait()
	for i, problem := range problems {
		if problem != nil {
			return fmt.Errorf("%s changed by %q: %w", p.table, p.cases[i], problem)
		}
	}
	return nil
}

// goPortCaseSameAsGo runs both generators on the table src in the tree, which a go.mod marks as the repository's root for the
// Go's readers: the Go one from its own directory, from which it names its outputs ../../self/.
func goPortCaseSameAsGo(p goPort, gen, goGen, tree, src string) error {
	dirs := append([]string{filepath.Dir(p.table), p.goDir}, p.dirs...)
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
	inputs, err := goPortInputs(p)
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
	if err := os.WriteFile(filepath.Join(tree, filepath.FromSlash(p.table)), []byte(src), 0o644); err != nil {
		return err
	}
	goMessage, goErr := output(nil, filepath.Join(tree, filepath.FromSlash(p.goDir)), goGen)
	goFiles, err := takeGoPortOutputs(tree, p.outputs)
	if err != nil {
		return err
	}
	genMessage, genErr := output(nil, tree, gen, p.genName)
	genFiles, err := takeGoPortOutputs(tree, p.outputs)
	if err != nil {
		return err
	}
	goMessage = goPortMessage(goMessage, filepath.Base(p.goDir)+": ", "panic: ")
	genMessage = goPortMessage(genMessage, "gen "+p.genName+": ")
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

// goPortInputs are the port's inputs with each glob expanded, its outputs and its table left out of what a glob matches.
func goPortInputs(p goPort) ([]string, error) {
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
			if m != p.table && !slices.Contains(p.outputs, m) {
				out = append(out, m)
			}
		}
	}
	return out, nil
}

// goPortMessage is the first line a generator wrote, without the prefix that names the program: the Go's reader panics on a row
// it cannot read, and its generator says what the check refused.
func goPortMessage(text string, prefixes ...string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	for _, p := range prefixes {
		line = strings.TrimPrefix(line, p)
	}
	return line
}

// takeGoPortOutputs reads and removes the outputs written in the tree, by their path from its root.
func takeGoPortOutputs(tree string, outputs []string) (map[string]string, error) {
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

// goTableChange is a change of a table: each of its pairs replaces the first place of its old text with its new, and an empty
// old text appends the new one.
type goTableChange [][2]string

func (c goTableChange) apply(table, path string) (string, error) {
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
