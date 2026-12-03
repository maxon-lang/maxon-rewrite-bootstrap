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
		table: "self/backend/x64.tsv", inputs: []string{"self/backend/targets.tsv"}, goDir: "internal/x64gen", genName: "x64",
		outputs: []string{"self/backend/x64_gen.maxon"}, cases: x64PortCases,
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

// x64PortCases are changes of the x64 table that one problem each refuses, a case of most problems the generator can find,
// and changes that it generates.
var x64PortCases = []tableChange{
	{{"", "bogus\tx\n"}},
	{{"", "const\tx\n"}},
	{{"", "const\tx\t12Q\n"}},
	{{"", "const\tx\t0x\n"}},
	{{"", "const\tx\t1234567890123456\n"}},
	{{"form\tMovRegReg\tmov\t-\t89\t/r", "form\tMovRegReg\tmov\t-\t89\t/x"}},
	{{"form\tNotReg\tnot\t-\tF7\t/2", "form\tNotReg\tnot\t-\tF7\t/9"}},
	{{"form\tTzcntRegReg\ttzcnt\tF3", "form\tTzcntRegReg\ttzcnt\tF"}},
	{{"form\tMovRegReg\tmov\t-\t89", "form\tMovRegReg\tmov\t-\tZZ"}},
	{{"\tnp 0F\t", "\tnp 0F 128\t"}},
	{{"\tnp 0F\t", "\tnq 0F\t"}},
	{{"\tnp 0F\t", "\tnp 0E\t"}},
	{{"\trexW commutes\t", "\trexW commuting\t"}},
	{{"\tsetsFlags readsFlags\t", "\tsetsFlags readFlags\t"}},
	{{"operand\tMovRegReg\tdest\treg", "operand\tMovRegReg\tdest\tregister"}},
	{{"operand\tMovRegReg\tdest\treg\trm", "operand\tMovRegReg\tdest\treg\tr/m"}},
	{{"operand\tMovRegReg\tdest\treg\trm\twrite", "operand\tMovRegReg\tdest\treg\trm\twrote"}},
	{{"operand\tMovRegReg\tdest", "operand\tMovRegRe\tdest"}},
	{{"step\tSetccRax\tSetccReg", "step\tSetcc\tSetccReg"}},
	{{"", "twins\n"}},
	{{"\ntwins\n", "\n"}},
	{{"", "wide\tNope\n"}},
	{{"form\tAddsdRegReg", "form\tAddsdXmmXmm"}, {"operand\tAddsdRegReg", "operand\tAddsdXmmXmm"}, {"operand\tAddsdRegReg", "operand\tAddsdXmmXmm"}},
	{{"form\tMovapsRegReg\tmovaps\t-\t0F 28", "form\tMovapsRegReg\tmovaps\tF0\t0F 28"}},
	{{"form\tMovapsRegReg\tmovaps\t-\t0F 28", "form\tMovapsRegReg\tmovaps\t-\t0E 28"}},
	{{"form\tAesimcRegReg\taesimc\t66\t0F 38 DB", "form\tAesimcRegReg\taesimc\t66\t0F 39 DB"}},
	{{"form\tMovapsRegReg\tmovaps\t-\t0F 28", "form\tMovapsRegReg\tmovaps\t-\t0F 28 01 02"}},
	{{"form\tPsrlqRegImm8\tpsrlq\t66\t0F 73\t/2", "form\tPsrlqRegImm8\tpsrlq\t66\t0F 73\t/r"}},
	{{"", "form\tMovRegReg\tmov\t-\t89\t-\t-\t-\t-\t-\t-\t-\n"}},
	{{"form\tLeave\tleave\t-\tC9", "form\tLeave\tleave\t-\t-"}},
	{{"operand\tRorxRegRegImm8\timm\timm8\t-", "operand\tRorxRegRegImm8\timm\timm8\tvvvv"}},
	{{"operand\tMovRegReg\tdest\treg\trm", "operand\tMovRegReg\tdest\treg\t-"}},
	{{"operand\tRorxRegRegImm8\timm\timm8\t-", "operand\tRorxRegRegImm8\timm\timm8\treg"}},
	{{"operand\tLoadRegBaseDisp\tbase\tmem\trm\t-\t-", "operand\tLoadRegBaseDisp\tbase\tmem\trm\t-\t4"}},
	{{"\tmemIndex\trm\t-\t8", "\tmemIndex\trm\t-\t3"}},
	{{"operand\tBswapReg\tdest\treg\topcode", "operand\tBswapReg\tdest\txmm\topcode"}},
	{{"operand\tMovRegReg\tsrc\treg\treg", "operand\tMovRegReg\tsrc\treg\trm"}},
	{{"operand\tMovRegReg\tsrc\treg\treg", "operand\tMovRegReg\tsrc\treg\tvvvv"}},
	{{"form\tVzeroupper\tvzeroupper\t-", "form\tVzeroupper\tvzeroupper\t66"}},
	{{"form\tMovRegReg\tmov\t-\t89\t/r", "form\tMovRegReg\tmov\t-\t89\t-"}},
	{{"form\tNotReg\tnot\t-\tF7\t/2", "form\tNotReg\tnot\t-\tF7\t/r"}},
	{{"form\tMovRegReg\tmov\t-\t89\t/r", "form\tMovRegReg\tmov\t-\t89\t/0"}},
	{{"form\tSubRegReg\tsub\t-\t29\t/r\t-\trexW", "form\tSubRegReg\tsub\t-\t29\t/r\t-\trexW commutes"}},
	{{"operand\tMovRegReg\tsrc\treg\treg\tread", "operand\tMovRegReg\tsrc\treg\treg\t-"}},
	{{"operand\tRorxRegRegImm8\timm\timm8\t-\t-", "operand\tRorxRegRegImm8\timm\timm8\t-\tread"}},
	{{"operand\tMovRegReg\tsrc\treg\treg\tread", "operand\tMovRegReg\tsrc\treg\treg\twrite"}},
	{{"form\tRet\tret\t-\tC3\t-\t-\tret", "form\tRet\tret\t-\tC3\t-\t-\tcall ret"}},
	{{"form\tCqo\tcqo\t-\t99\t-\t-\trexW\t-\trax", "form\tCqo\tcqo\t-\t99\t-\t-\trexW\t-\trzx"}},
	{{"form\tCqo\tcqo\t-\t99\t-\t-\trexW\t-\trax", "form\tCqo\tcqo\t-\t99\t-\t-\trexW\t-\trsp"}},
	{{"form\tCqo\tcqo\t-\t99\t-\t-\trexW\t-\trax", "form\tCqo\tcqo\t-\t99\t-\t-\trexW\t-\trax rax"}},
	{{"form\tCqo\tcqo\t-\t99\t-\t-\trexW\t-\trax\trdx\t-", "form\tCqo\tcqo\t-\t99\t-\t-\trexW\t-\trax\trdx\trdx"}},
	{{"choice\tAddRegImm\tAddRegImm8 AddRegImm32", "choice\tAddRegImm\tAddRegImm8"}},
	{{"choice\tAddRegImm\tAddRegImm8 AddRegImm32", "choice\tAddRegImm\tAddRegImm8 AddRegImm33"}},
	{{"choice\tAddRegImm\tAddRegImm8 AddRegImm32", "choice\tAddRegImm\tAddRegImm8 ImulRegRegImm32"}},
	{{"choice\tAddRegImm\tAddRegImm8 AddRegImm32", "choice\tAddRegImm\tAddRegImm8 AddRegReg"}},
	{{"MovRegImm32 MovRegImm32Signed MovRegImm64", "MovRegImm32 MovRegImm64 MovRegImm32Signed"}},
	{{"step\tSetccRax\tSetccReg\tcond rax", "step\tSetccRax\tSetccReg\tcond"}},
	{{"step\tSetccRax\tSetccReg\tcond rax", "step\tSetccRax\tSetccReg\trax rax"}},
	{{"step\tSetccRax\tSetccReg\tcond rax", "step\tSetccRax\tSetccReg\timm rax"}},
	{{"cond\tgreater\t0xF\n", ""}},
	{{"cond\tless\t0xC", "cond\tless\t0xD"}},
	{{"cond\tless\t0xC", "cond\tless\t-12"}},
	{},
	{{"const\trexBase\t0x40", "const\trexBase\t0x41"}},
	{{"", "form\tZz\tzz\t-\t90\t-\t-\t-\t-\t-\t-\t-\n"}},
	{{"", "choice\tZc\tAddRegImm8 AddRegImm32 MovRegImm64\n"}},
	{{"wide\tPcmpeqbRegReg\n", ""}},
}
