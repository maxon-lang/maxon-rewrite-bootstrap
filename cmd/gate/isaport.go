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

// isaPorts are the ports proved while their Go generators are kept: internal/rulegen, an entry for each file whose changes its
// cases make (its rules, the tables it reads and the backend's source it reads the types of).
var isaPorts = []isaPort{
	rulePort("internal/rulegen/generic.rules", ruleGenericCases),
	rulePort("internal/rulegen/pressure.rules", rulePressureCases),
	rulePort("internal/rulegen/x64.rules", ruleX64Cases),
	rulePort("internal/rulegen/arm64.rules", ruleArm64Cases),
	rulePort("self/ir/ops.tsv", ruleOpsCases),
	rulePort("self/ir/commutative.tsv", ruleCommutativeCases),
	rulePort("self/backend/x64.tsv", ruleX64TableCases),
	rulePort("self/backend/arm64.tsv", ruleArm64TableCases),
	rulePort("self/backend/rules.maxon", ruleSupportCases),
}

// ruleInputs are what internal/rulegen reads: its rules, the IR's, the targets' and the instruction sets' tables, the
// commutative cases, and the backend's hand-written source, a glob whose matches that are outputs are left out.
var ruleInputs = []string{
	"internal/rulegen/generic.rules", "internal/rulegen/pressure.rules", "internal/rulegen/x64.rules", "internal/rulegen/arm64.rules",
	"self/ir/ops.tsv", "self/ir/commutative.tsv", "self/backend/targets.tsv", "self/backend/x64.tsv", "self/backend/arm64.tsv",
	"self/backend/*.maxon",
}

var ruleOutputs = []string{"self/opt/rewrite_gen.maxon", "self/backend/lower_x64_gen.maxon", "self/backend/lower_arm64_gen.maxon"}

// rulePort is the port of internal/rulegen with the cases that change one of its inputs.
func rulePort(table string, cases []tableChange) isaPort {
	var inputs []string
	for _, in := range ruleInputs {
		if in != table {
			inputs = append(inputs, in)
		}
	}
	return isaPort{table: table, inputs: inputs, goDir: "internal/rulegen", genName: "rule", outputs: ruleOutputs, cases: cases}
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
	dirs := []string{filepath.Dir(p.table), p.goDir}
	for _, out := range p.outputs {
		dirs = append(dirs, filepath.Dir(out))
	}
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(tree, filepath.FromSlash(d)), 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(tree, "go.mod"), []byte("module isaport\n"), 0o644); err != nil {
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

// portInputs are the port's inputs with each glob expanded, its outputs and its table left out of what a glob matches.
func portInputs(p isaPort) ([]string, error) {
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

// appendRule is a change that adds the rule text at the end of a file of rules.
func appendRule(text string) tableChange { return tableChange{{"", "\n" + text + "\n"}} }

// ruleGenericCases are changes of the generic rules that one problem each refuses, a case of each problem a generic rule can
// have, and changes that generate.
var ruleGenericCases = []tableChange{
	appendRule("(bin.add x (const [0])) x"),
	appendRule("(binary.add x y) => x"),
	appendRule("(bin.plus x y) => x"),
	appendRule("(bin.add.sub x y) => x"),
	appendRule("(bin.add.!wide x y) => x"),
	appendRule("(bin.add.unsigned.!unsigned x y) => x"),
	appendRule("(bin.add x y [f] z) => x"),
	appendRule("(bin.add x [y]) => x"),
	appendRule("(bin.add x (const y)) => x"),
	appendRule("(bin.add x y [f]) => x"),
	appendRule("(bin.add x (storeSlot [_] y)) => x"),
	appendRule("(bin.add x y) => z"),
	appendRule("(bin.add x (const [c])) && c == d => x"),
	appendRule("(bin.add x (const [c])) => (const [c + k])"),
	appendRule("(bin.add x (const [c])) => c"),
	appendRule("(bin.add x y) => (bin.shl x)"),
	appendRule("(bin.add x y) => (bin x y)"),
	appendRule("(bin.add x y) => (bin.shl.!unsigned x y)"),
	appendRule("(bin.add x y) => (bin.shl.checked x y)"),
	appendRule("(bin.add x y) => (bin.shl x _)"),
	appendRule("(bin.add x y) => (storeSlot [0] x)"),
	appendRule("(bin.add x y) => (call [0] [_])"),
	appendRule("(bin.add x y) => (bin.sub h:(bin.mul x y) x)"),
	appendRule("(bin.add x y) => (bin.sub h (bin.add h:(bin.mul x y) y))"),
	appendRule("(jump [b]) => x"),
	appendRule("(bin.add X y) => y"),
	appendRule("(bin.add x y) => x\n(bin.add x (const [9])) => x"),
	appendRule("(bin x y) => x\n(bin.mul.checked x y [f]) => y"),
	appendRule("(bin.add x (const [7])) => x\n(bin.add (const [7]) y) => y"),
	appendRule("&& x"),
	appendRule("=> x"),
	appendRule("(bin.add x y) && => x"),
	appendRule("(bin.add x y) =>"),
	appendRule("(bin.add x y) (neg x) => x"),
	appendRule("(bin.add x [y) => x"),
	appendRule("(bin.add x y) # => x"),
	appendRule("(bin.add x y) => (neg é)"),
	appendRule("(bin.add x y) => )"),
	appendRule("(bin.add x y:x) => x"),
	appendRule("(bin.add x (neg y) => x"),
	appendRule("(bin.add x ((neg y))) => x"),
	appendRule("(bin.add x y) => (neg [x])"),
	appendRule("(bin.add x y) => (neg x [y.z])"),
	appendRule("(bin.add x (const [c])) && c == \"open => x"),
	appendRule("(bin.add x (const [c])) => (const [c])\n(bin.add x (const [c])) => (const [c])"),
	appendRule("d:(bin.add x y) => d:(neg x)"),
	appendRule("(bin.add x [_]) => x"),
	appendRule("(bin.add x (const [_])) => (const [5])"),
	appendRule("(bin.add x (const [c])) => (neg [c])"),
	appendRule("(bin.add x (const [c])) => c:(neg x)"),
	appendRule("(bin.add x (const [c])) => (bin.sub x h:(neg h))"),
	appendRule("(bin.add x y) => (bin.sub h:(neg x) h:(neg y))"),
	appendRule("(bin.add x y) => (bin.sub x:(neg x) y)"),
	appendRule("(bin.add x y) => x y"),
	appendRule("(bin.add x y) => [x]"),
	appendRule("(bin.add x y) => _"),
	appendRule("(storeSlot [n] v) => v"),
	appendRule("(bin.add x (const [c])) && c > 3 and c < 9 => x"),
	appendRule("(bin.add x x) => x"),
	appendRule("(bin.or x (const [5])) => (bin.or x (const [5]))"),
	appendRule("(bin.add.checked x (const [2]) [f]) => (neg x [f])"),
	appendRule("d:(bin.or x (const [3])) => d"),
	appendRule("(bin.xor x y)\n  && sameValue(fn, defs: defs, a: x, b: y)\n  => (const [0]) // a comment"),
	appendRule("(bin.sub x (const [c])) && c != 0 => (bin.add x (const [0 - c]))"),
	appendRule("(bin.mul x y) => (bin.add h:(bin.shl x (const [1])) (bin.add h y))"),
	{{"(bin.add x (const [0])) => x", "(bin.add x (const [0])) => x // after"}},
	{{"(bin.add x (const [0])) => x\n", ""}},
}

// rulePressureCases are changes of the rules that may raise register pressure.
var rulePressureCases = []tableChange{
	appendRule("(bin.add x y) => (bin.sub x"),
	appendRule("(cmp.eq x y) => (cmp.ne y x)"),
	appendRule("(bin.and x (const [c])) && c == 255 => (bin.and x (const [255]))"),
	{{"(bin.div.!unsigned x (const [c])) && signedPowerOfTwo(c) and c > 0", "(bin.div.!unsigned x (const [c])) && signedPowerOfTwo(d) and c > 0"}},
}

// ruleX64Cases are changes of x64's selection rules, a case of most problems an instruction selection rule can have and
// changes that generate.
var ruleX64Cases = []tableChange{
	{{"(const [c]) => (MovRegImm r [c])", "(const [c]) => (MovRegImmm r [c])"}},
	{{"(const [c]) => (MovRegImm r [c])", "(const [c]) => (MovRegImm r)"}},
	{{"(const [c]) => (MovRegImm r [c])", "(const [c]) => (MovRegImm r c)"}},
	{{"(const [c]) => (MovRegImm r [c])", "(const [c]) => (MovRegImm [r] [c])"}},
	{{"(const [c]) => (MovRegImm r [c])", "d:(const [c]) => (MovRegImm r [c])"}},
	{{"(const [c]) => (MovRegImm r [c])", "(const [c]) => (MovRegImm.wide r [c])"}},
	{{"(const [c]) => (MovRegImm r [c])", "(const [c]) => r:(MovRegImm r [c])"}},
	{{"(const [c]) => (MovRegImm r [c])", "(const [c]) => [c]"}},
	{{"(const [c]) => (MovRegImm r [c])", "(const [c]) => (MovRegImm sel [c])"}},
	{{"(const [c]) => (MovRegImm r [c])", "(const [c]) => (MovRegImm c [c])"}},
	{{"(const [c]) => (MovRegImm r [c])", "(const [c]) => (MovRegImm r [c]) (MovRegImm r [c])"}},
	{{"(const [c]) => (MovRegImm r [c])", "(const [c]) => (MovRegImm rax [c])"}},
	{{"(const [c]) => (MovRegImm r [c])", "(const [c]) => (MovRegImm r [c + 1])"}},
	{{"(const [c]) => (MovRegImm r [c])", "(const [c]) => (Copy r c)"}},
	{{"(const [c]) => (MovRegImm r [c])", ""}},
	{{"(str) => (emitStr)", "(str) => (emitStr x)"}},
	{{"(str) => (emitStr)", "(str) => (emitStr) (Ud2)"}},
	{{"(str) => (emitStr)", "(str) => (Ud2) (emitStr)"}},
	{{"(str) => (emitStr)", "(str) => (emitStr.now)"}},
	{{"(str) => (emitStr)", ""}},
	{{"(loadSlot [n]) => (LoadRegBaseDisp r rbp [slotDisp(n)])", "(loadSlot [n]) => (LoadRegBaseDisp n rbp [slotDisp(n)])"}},
	{{"(loadSlot [n]) => (LoadRegBaseDisp r rbp [slotDisp(n)])", "(loadSlot [n]) => (LoadRegBaseDisp r rbp [slotDisp(n) + 8])"}},
	{{"(loadSlot [n]) => (LoadRegBaseDisp r rbp [slotDisp(n)])", "(loadSlot [n]) => (LoadRegBaseDisp r rbp [n])"}},
	{{"(loadSlot [n]) => (LoadRegBaseDisp r rbp [slotDisp(n)])", "(loadSlot [n]) => (LoadRegBaseDisp r rbp [(slotDisp(n))])"}},
	{{"(loadSlot [n]) => (LoadRegBaseDisp r rbp [slotDisp(n)])", "(loadSlot [n]) => (LoadRegBaseDisp r q [slotDisp(n)])"}},
	{{"(storeSlot [n] v) => (StoreBaseDispReg rbp [slotDisp(n)] v)", "(storeSlot [n] rax) => (StoreBaseDispReg rbp [slotDisp(n)] rax)"}},
	{{"(storeSlot [n] v) => (StoreBaseDispReg rbp [slotDisp(n)] v)", "(storeSlot [n] v) => (StoreBaseDispReg rbp [slotDisp(n)] [v])"}},
	{{"(storeSlot [n] v) => (StoreBaseDispReg rbp [slotDisp(n)] v)", "(storeSlot [n] v) => (StoreBaseDispReg rbp [slotDisp(n)] n)"}},
	{{"(storeSlot [n] v) => (StoreBaseDispReg rbp [slotDisp(n)] v)", "(storeSlot [n] v) => (StoreBaseDispReg rbp [slotDisp(n)] v) (MovRegReg d v)"}},
	{{"(storeSlot [n] v) => (StoreBaseDispReg rbp [slotDisp(n)] v)", "(storeSlot [n] v) => (MovRegReg v v)"}},
	{{"(slotAddr [n]) => (LeaRegBaseDisp r rbp [slotDisp(n)])", "(slotAddr [n]) => (LeaRegBaseDisp r rbp [slotDisp(m)])"}},
	{{"(slotAddr [n]) => (LeaRegBaseDisp r rbp [slotDisp(n)])", "(slotAddr [n]) => (LeaRegBaseDisp r rbp [slotDisp(n)]) (LeaRegBaseDisp r rbp [0])"}},
	{{"(slotAddr [n]) => (LeaRegBaseDisp r rbp [slotDisp(n)])", "(slotAddr [n]) => (LeaRegBaseDisp r rbp [slotDisp(n)])\n(slotAddr [n]) => (LeaRegBaseDisp r rbp [0])"}},
	{{"(slotAddr [n]) => (LeaRegBaseDisp r rbp [slotDisp(n)])", "(slotAddr [n]) && n > 3 => (LeaRegBaseDisp r rbp [slotDisp(n)])"}},
	{{"(const [c]) => (MovRegImm r [c])", "(const [c]) && c == q => (MovRegImm r [c])"}},
	{},
}

// ruleArm64Cases are changes of arm64's selection rules.
var ruleArm64Cases = []tableChange{
	{{"(str) => (emitStr)", "(str) => (emitStrs)"}},
	{{"(str) => (emitStr)", ""}},
	{{"(const) => (emitArm64Constant)", "(const [c]) && c > 0 => (emitArm64Constant)"}},
	{{"(const [c]) && arm64IsLogicalImmediate(c as FullRangeInt) => (MovRegMask r [c])", "(const [c]) && arm64IsLogicalImmediate(c as FullRangeInt) => (MovRegMask r [c] [c])"}},
	{{"(const [c]) && arm64IsLogicalImmediate(c as FullRangeInt) => (MovRegMask r [c])", "(const [c]) && arm64IsLogicalImmediate(c as FullRangeInt) => (MovRegMask r [c]) (MovRegMask s [c])"}},
	{{"[arm64OneMoveHalfword(c)] [arm64OneMoveShift(c)])\n(const [c]) && arm64IsLogical", "[arm64OneMoveHalfword(c)] [c])\n(const [c]) && arm64IsLogical"}},
	{{"(datum) => (Adrp t [sel.datumRef(fn, ins: ins)])", "(datum) => (Adrp r [sel.datumRef(fn, ins: ins)])"}},
	{{"(datum) => (Adrp t [sel.datumRef(fn, ins: ins)]) (AddPageOff r t", "(datum) => (Adrp t [sel.datumRef(fn, ins: ins)]) (AddPageOff r u"}},
	{},
}

// ruleOpsCases are changes of the IR's table that its reader refuses or that change what the rules name.
var ruleOpsCases = []tableChange{
	{{"", "bogus\tx\n"}},
	{{"", "enum\tX\n"}},
	{{"case\tBinOp\tAdd\tadd\t", "case\tBinOp\tAdd\tplus\t"}},
	{{"case\tBinOp\tMulHi\tmulhi\thigh mulHigh\n", ""}},
	{{"case\tCmpOp\tEq\teq\t", "case\tCmpOp\tEq\teq\t"}, {"", "case\tBinOp\tX\tx\t-\n"}},
	{{"", "operand\tNope\tx\treg\ta\t-\t-\t-\t-\n"}},
	{{"", "instr\tNope\tsome\t-\t-\t-\t-\n"}},
	{{"", "instr\tNope\tvalue\t-\t-\t-\t-\noperand\tNope\tx\tregister\ta\t-\t-\t-\t-\n"}},
	{{"", "instr\tNope\tvalue\t-\t-\t-\t-\noperand\tNope\tx\treg\ta\t-\t-\t-\tbare\n"}},
	{{"", "instr\tNope\tvalue\t-\t-\t-\t-\noperand\tNope\tx\treg\ta\t-\t-\t-\t-\n"}},
}

// ruleCommutativeCases are changes of the commutative cases.
var ruleCommutativeCases = []tableChange{
	{{"", "bogus\tx\n"}},
	{{"", "commutes\tBin\n"}},
	{{"commutes\tCmp\tEq Ne\n", ""}},
	{{"Add Mul And Or Xor", "Add And Or Xor"}},
	{{"Add Mul And Or Xor", "Add Mul And Or Xor Sub"}},
	{{"", "commutes\tFBin\tAdd Mul\n"}},
	{{"Add Mul And Or Xor", "-"}},
}

// ruleX64TableCases and ruleArm64TableCases are changes of the instruction tables that their readers refuse, or that change
// what the rules name.
var ruleX64TableCases = []tableChange{
	{{"", "bogus\tx\n"}},
	{{"choice\tMovRegImm\t", "choice\tMovRegImmediate\t"}},
}

var ruleArm64TableCases = []tableChange{
	{{"", "bogus\tx\n"}},
}

// ruleSupportCases are changes of the backend's source that change which conversions the selection code tries.
var ruleSupportCases = []tableChange{
	{{"function slotDisp(slot Count) returns Imm32", "function slotDisp(slot Count) returns Count"}},
	{{"function slotDisp(slot Count) returns Imm32", "function slotDisp(slot Count) returns ir.Imm8"}},
	{{"function arm64OneMoveShift(c ir.Word) returns Arm64Imm2", "function arm64OneMoveShift(c ir.Word) returns Arm64Imm16"}},
	{{"", "\nexport let ruleProbe = 0x7FFF_FFFF\nlet ruleProbe2 = -12 as Imm8\ntypealias RuleNarrow = int(-3 to 3)\n"}},
	{},
}
