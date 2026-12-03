package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// isaPort is a generator of the instruction-set group while both its Go and its gen port are kept, to prove the port byte for
// byte: the table both read, the other tables the Go reads beside it, the Go command, gen's generator, and the files both write.
type isaPort struct {
	table   string
	inputs  []string
	goDir   string
	genName string
	outputs []string
	cases   []tableChange
}

// isaPorts are the ports proved while their Go generators are kept.
var isaPorts = []isaPort{
	{
		table: "self/backend/arm64.tsv", inputs: []string{"self/backend/targets.tsv"}, goDir: "internal/arm64gen", genName: "arm64",
		outputs: []string{"self/backend/arm64_gen.maxon"}, cases: arm64PortCases,
	},
}

// isaSameAsGo proves each port of isaPorts, run after the Go generators have written the files: gen writes the same bytes over
// them; with the files deleted, gen's generator alone writes them again with the same bytes; and for each table of the port's
// cases both generators refuse it with the same message, or both write the same files.
func isaSameAsGo(gen string) error {
	sums := make([]map[string][32]byte, len(isaPorts))
	for i, p := range isaPorts {
		s, err := portHashes(p.outputs)
		if err != nil {
			return err
		}
		sums[i] = s
	}
	if err := quiet(nil, gen); err != nil {
		return err
	}
	for i, p := range isaPorts {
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
func portSameHashes(p isaPort, goSums map[string][32]byte, what string) error {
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
func portCasesSameAsGo(p isaPort, gen string) error {
	table, err := os.ReadFile(p.table)
	if err != nil {
		return err
	}
	gen, err = filepath.Abs(gen)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "isaport")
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
		wg.Go(func() { problems[i] = portCaseSameAsGo(p, gen, goGen, filepath.Join(dir, fmt.Sprint(i)), src) })
	}
	wg.Wait()
	for i, problem := range problems {
		if problem != nil {
			return fmt.Errorf("%s changed by %q: %w", p.table, p.cases[i], problem)
		}
	}
	return nil
}

// portCaseSameAsGo runs both generators on the table src in the tree, which a go.mod marks as the repository's root for the
// Go's readers: the Go one from its own directory, from which it names its outputs ../../self/.
func portCaseSameAsGo(p isaPort, gen, goGen, tree, src string) error {
	for _, d := range []string{filepath.Dir(p.table), p.goDir} {
		if err := os.MkdirAll(filepath.Join(tree, filepath.FromSlash(d)), 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(tree, "go.mod"), []byte("module isaport\n"), 0o644); err != nil {
		return err
	}
	for _, in := range p.inputs {
		data, err := os.ReadFile(in)
		if err != nil {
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

// arm64PortCases are changes of the arm64 table that one problem each refuses, a case of most problems the generator can find,
// and changes that it generates.
var arm64PortCases = []tableChange{
	{{"", "bogus\tx\n"}},
	{{"", "const\tx\n"}},
	{{"", "form\tX\tx\t0x0\t-\t-\t-\t-\n"}},
	{{"", "const\tx\t12Q\n"}},
	{{"", "const\tx\t0x\n"}},
	{{"", "const\tx\t1234567890123456\n"}},
	{{"", "pattern\tx\t12\n"}},
	{{"", "pattern\tx\t0xG\n"}},
	{{"", "pattern\tx\t0xff\n"}},
	{{"", "pattern\tx\t0x10000000000000000\n"}},
	{{"", "cond\tx\tq\n"}},
	{{"form\tAddRegImm\tadd\t0x91000000", "form\tAddRegImm\tadd\t0x191000000"}},
	{{"form\tAddRegImm\tadd\t0x91000000", "form\tAddRegImm\tadd\t91000000"}},
	{{"form\tMaddRegRegRegReg\tmadd\t0x9B000000\tdirect", "form\tMaddRegRegRegReg\tmadd\t0x9B000000\tdirekt"}},
	{{"\tsetsFlags readsFlags\t", "\tsetsFlags readFlags\t"}},
	{{"operand\tAddRegReg\tdest\treg", "operand\tAddRegReg\tdest\tregister"}},
	{{"operand\tAddRegReg\tdest\treg\t0", "operand\tAddRegReg\tdest\treg\tx0"}},
	{{"operand\tAddRegReg\tdest\treg\t0\t5", "operand\tAddRegReg\tdest\treg\t0\t5Q"}},
	{{"operand\tAddRegReg\tdest\treg\t0\t5\twrite", "operand\tAddRegReg\tdest\treg\t0\t5\twrote"}},
	{{"operand\tStlxr\tbase\treg\t5\t5\tread\tstack", "operand\tStlxr\tbase\treg\t5\t5\tread\tstacked"}},
	{{"operand\tStlxr\tbase\treg\t5\t5\tread\tstack\t-", "operand\tStlxr\tbase\treg\t5\t5\tread\tstack\tx"}},
	{{"operand\tAddRegReg\tdest", "operand\tAddRegRe\tdest"}},
	{{"const\tarm64WordBytes", "operand\tA\tb\treg\t0\t5\twrite\t-\t-\nconst\tarm64WordBytes"}},
	{{"form\tAddWRegReg", "form\tAddRegReg"}, {"operand\tAddWRegReg", "operand\tAddRegReg"}, {"operand\tAddWRegReg", "operand\tAddRegReg"}, {"operand\tAddWRegReg", "operand\tAddRegReg"}},
	{{"form\tBrk\tbrk\t", "form\tBrk\t\t"}},
	{{"form\tBrk\tbrk\t", "form\t\tbrk\t"}, {"operand\tBrk\t", "operand\t\t"}},
	{{"operand\tAddRegReg\tdest\treg\t0\t5", "operand\tAddRegReg\tdest\treg\t0\t4"}},
	{{"operand\tAddRegReg\tdest\treg\t0\t5\twrite", "operand\tAddRegReg\tdest\treg\t0\t5\t-"}},
	{{"operand\tBrk\timm\timm", "operand\tBrk\timm\tword"}},
	{{"operand\tBrk\timm\timm\t5\t16\t-", "operand\tBrk\timm\timm\t5\t16\tread"}},
	{{"operand\tBrk\timm\timm\t5\t16\t-\t-", "operand\tBrk\timm\timm\t5\t16\t-\tvector"}},
	{{"operand\tBrk\timm\timm\t5\t16\t-\t-\t-", "operand\tBrk\timm\timm\t5\t16\t-\t-\t4"}},
	{{"operand\tAdr\trel\taddress\t0\t21\t-\tsigned\t1", "operand\tAdr\trel\taddress\t0\t21\t-\tsigned\t-"}},
	{{"operand\tAddRegReg\tright\treg\t16", "operand\tAddRegReg\tright\treg\t5"}},
	{{"form\tAddRegImm\tadd\t0x91000000", "form\tAddRegImm\tadd\t0x91000400"}},
	{{"operand\tBrk\timm\timm\t5\t16", "operand\tBrk\timm\timm\t20\t16"}},
	{{"operand\tBrk\timm\timm\t5\t16", "operand\tBrk\timm\timm\t5\t0"}},
	{{"operand\tAddRegReg\tdest\treg\t0", "operand\tAddRegReg\tdest\treg\t-1"}},
	{{"operand\tAdr\trel\taddress\t0\t21", "operand\tAdr\trel\taddress\t0\t2"}},
	{{"operand\tCbz\tsrc\treg\t0\t5\tread\t-\t-\noperand\tCbz\trel\trel\t5\t19\t-\tsigned\t4", "operand\tCbz\trel\trel\t5\t19\t-\tsigned\t4\noperand\tCbz\tsrc\treg\t0\t5\tread\t-\t-"}},
	{{"operand\tUbfmRegReg\tdest", "operand\tUbfmRegReg\tx\timm\t23\t1\t-\t-\t-\noperand\tUbfmRegReg\tdest"}},
	{{"operand\tStlxr\tsrc\treg\t0\t5\tread", "operand\tStlxr\tsrc\treg\t0\t5\twrite"}},
	{{"form\tMaddRegRegRegReg\tmadd\t0x9B000000\tdirect", "form\tMaddRegRegRegReg\tmadd\t0x9B000000\t-"}},
	{{"form\tRet\tret\t0xD65F03C0\tret", "form\tRet\tret\t0xD65F03C0\tcall ret"}},
	{{"form\tSha256hVec\tsha256h\t0x5E004000\t-\t-\td0", "form\tSha256hVec\tsha256h\t0x5E004000\t-\t-\td99"}},
	{{"\treadsMemory writesMemory\tx0\tx0\t-", "\treadsMemory writesMemory\tx18\tx0\t-"}},
	{{"\treadsMemory writesMemory\tx0\tx0\t-", "\treadsMemory writesMemory\tx0 x0\tx0\t-"}},
	{{"\treadsMemory writesMemory\tx0\tx0\t-", "\treadsMemory writesMemory\tx0\tx0\tx0"}},
	{{"\tsetsFlags readsFlags\t", "\tsetsFlags\t"}, {"\tsetsFlags readsFlags\t", "\tsetsFlags\t"}, {"\treadsFlags\t", "\t-\t"},
		{"\treadsFlags\t", "\t-\t"}, {"\treadsFlags\t", "\t-\t"}, {"\treadsFlags\t", "\t-\t"}, {"\treadsFlags\t", "\t-\t"},
		{"\treadsFlags\t", "\t-\t"}},
	{{"cond\tgreater\t0xC\n", ""}},
	{{"cond\tless\t0xB", "cond\tlesser\t0xB"}},
	{{"cond\tless\t0xB", "cond\tless\t0xE"}},
	{{"cond\tless\t0xB", "cond\tless\t-1"}},
	{},
	{{"const\tarm64WordBytes\t4", "const\tarm64WordBytes\t-4"}},
	{{"pattern\tarm64ByteMask\t0xFF", "pattern\tarm64ByteMask\t0xFFFFFFFFFFFFFFF0"}},
	{{"cond\tless\t0xB", "cond\tless\t0xD"}},
	{{"form\tMaddRegRegRegReg\tmadd\t0x9B000000\tdirect", "form\tMaddRegRegRegReg\tmadd\t0x9B000000\tdirect call"}},
	{{"operand\tUbfmRegReg\timms\timm\t10\t6", "operand\tUbfmRegReg\timms\timm\t10\t3"}},
	{{"", "form\tZz\tzz\t0xD5000000\t-\t-\t-\t-\t-\noperand\tZz\tdisp\tdisp\t10\t7\t-\tsigned\t8\noperand\tZz\tk\timm\t0\t3\t-\t-\t-\n"}},
	{{"form\tTableEntry\t", "form\tTableEntry2\t"}, {"operand\tTableEntry\t", "operand\tTableEntry2\t"}},
}
