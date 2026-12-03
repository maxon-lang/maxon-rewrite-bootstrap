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

// isaPorts are the ports proved while their Go generators are kept: internal/cachegen, an entry for each file whose changes its
// cases make (the table of what the cache stores and the source of the types it stores).
var isaPorts = []isaPort{
	cachePort("self/driver/cache.tsv", cacheTableCases),
	cachePort("self/ast/tree.maxon", cacheTreeCases),
	cachePort("self/ast/tables.maxon", cacheTablesCases),
	cachePort("self/diag/diag.maxon", cacheDiagCases),
	cachePort("self/table/map.maxon", cacheMapCases),
	cachePort("self/ir/function.maxon", cacheIrCases),
	cachePort("self/opt/inline.maxon", cacheOptCases),
	cachePort("self/check/stages.maxon", cacheCheckCases),
}

// cacheInputs are what internal/cachegen reads: its table and the source of the modules it reads, a glob whose matches that
// are outputs are left out.
var cacheInputs = []string{
	"self/driver/cache.tsv", "self/diag/*.maxon", "self/table/*.maxon", "self/ast/*.maxon", "self/ir/*.maxon", "self/opt/*.maxon",
	"self/check/*.maxon",
}

var cacheOutputs = []string{"self/ast/cache_gen.maxon", "self/ir/cache_gen.maxon", "self/opt/cache_gen.maxon", "self/check/cache_gen.maxon"}

// cachePort is the port of internal/cachegen with the cases that change one of its inputs.
func cachePort(table string, cases []tableChange) isaPort {
	var inputs []string
	for _, in := range cacheInputs {
		if in != table {
			inputs = append(inputs, in)
		}
	}
	return isaPort{table: table, inputs: inputs, goDir: "internal/cachegen", genName: "cache", outputs: cacheOutputs, cases: cases}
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
	// A panic of both is the same message: the Go's after "panic: ", gen's after the place it names.
	if rest, ok := strings.CutPrefix(genMessage, "panic at "); ok {
		_, genMessage, _ = strings.Cut(rest, ": ")
	}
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

// appendText is a change that adds text at the end of a file.
func appendText(text string) tableChange { return tableChange{{"", "\n" + text + "\n"}} }

// u16 is a change of the range of ast.U16, which the records of a tree store.
func u16(to string) tableChange {
	return tableChange{{"export typealias U16 = int(0 to 65535)", "export typealias U16 = " + to}}
}

// cacheTableCases are changes of the table that its reader refuses, or that change what is stored.
var cacheTableCases = []tableChange{
	{{"root\tast\tTypeSlot", "root\tast\tTypeSlotX"}},
	{{"root\tir\tIrFunction", "root\tbackend\tIrFunction"}},
	{{"derived\tast.Tree.text\t\"\"", "derived\tast.Tree\t\"\""}},
	{{"derived\tast.Tree.text\t\"\"", "derived\tast.Tree.text.more\t\"\""}},
	{{"derived\tast.Tree.text\t\"\"\n", ""}},
	{{"derived\tast.Tree.abandoned\tNodeIDList.create(0)\n", ""}},
	{{"root\topt\tLeaves", "root\topt\tLeaves Leaves"}},
	{{"root\tcheck\tModuleChecked", "root\tcheck\t-"}},
	{{"root\tast\tTypeSlot FuncSlot", "root\tast\tFuncSlot TypeSlot"}},
	appendText("derived\tast.Tree.text\t\"\""),
	appendText("rooot\tast\tTree"),
	appendText("root\tast"),
	appendText("derived\tast.Tree.text\tx\ty"),
	appendText("root\tast\tRecord"),
	appendText("root\tast\tCountSource"),
	appendText("root\tast\tArmKind"),
	appendText("root\tdiag\tModuleID"),
	appendText("# a comment\r"),
	appendText("root\tir\tIrFunction\r"),
	{{"root\tast\tTypeSlot FuncSlot ModuleTables Tree Typing\n", ""}},
}

// cacheTreeCases are changes of a tree's declarations: each problem a declaration or a type can have, and changes that
// generate.
var cacheTreeCases = []tableChange{
	{{"\texport var text as String", "\texport var text as cown with Count"}},
	{{"\texport var strings as StringList", "\texport var strings as cown with Count"}},
	{{"\texport var flags as Byte", "\texport var flags as Bool"}},
	{{"\texport var flags as Byte", "\texport var flags as bool"}},
	{{"\texport var flags as Byte", "\texport var flags as ByteArray"}},
	{{"\texport var flags as Byte", "\texport var flags as FullRangeInt"}},
	{{"\texport var flags as Byte", "\texport var flags as  Count "}},
	{{"\texport var flags as Byte", "\tvar flags as Byte"}},
	{{"\texport var flags as Byte", "\tlet flags as Byte"}},
	{{"\texport var flags as Byte", "\texport var flags as Array with Byte"}},
	{{"\texport var flags as Byte", "\texport var flags as Array with (Byte)"}},
	{{"\texport var flags as Byte", "\texport var flags as frozen with Byte"}},
	{{"\texport var flags as Byte", "\texport var flags as (U16)"}},
	{{"\texport var flags as Byte", "\texport var flags as ((U16))"}},
	{{"\texport var flags as Byte", "\texport var flags as (U16) with (U16)"}},
	{{"\texport var flags as Byte", "\texport var flags as Array with Array with String"}},
	{{"\texport var flags as Byte", "\texport var flags as frozen with Array with diag.U32"}},
	{{"\texport var flags as Byte", "\texport var flags as table.IntMap with Count"}},
	{{"\texport var flags as Byte", "\texport var flags as table.IntMap with U16"}},
	{{"\texport var flags as Byte", "\texport var flags as table.IntMap with String"}},
	{{"\texport var flags as Byte", "\texport var flags as table.StringMap with Record"}},
	{{"\texport var flags as Byte", "\texport var flags as table.StringMap with (Array with Record)"}},
	{{"\texport var flags as Byte", "\texport var flags as table.IntMap with Count, Count"}},
	{{"\texport var flags as Byte", "\texport var flags as RecordList with Count"}},
	{{"\texport var flags as Byte", "\texport var flags as nope.Thing"}},
	{{"\texport var flags as Byte", "\texport var flags as diag.Nothing"}},
	{{"\texport var flags as Byte", "\texport var flags as ast.U16"}},
	{{"\texport var flags as Byte", "\texport var flags as ir.IrFunction"}},
	{{"\texport var flags as Byte", "\texport var flags as ir.IrKind"}},
	{{"\texport var flags as Byte", "\texport var flags as CountSource"}},
	{{"\texport var flags as Byte", "\texport var flags as ArmKind"}},
	{{"\texport var flags as Byte", "\texport var flags as Undeclared"}},
	{{"\texport var flags as Byte", "\texport var flags as"}},
	{{"\texport var flags as Byte", "\texport var flags  as Byte"}},
	{{"\texport var flags as Byte", "\texport var flags as Byte\n\texport var more as Array with NodeID"}},
	{{"\texport var lists as U32List", "\texport var lists as ir.IrFunction"}},
	{{"\texport var module as diag.ModuleID", "\texport var module as Count"}},
	u16("int(0 to 70000)"),
	u16("int(0 to 255)"),
	u16("int(0 to 256)"),
	u16("int(0 to 4294967296)"),
	u16("int(-5 to 65535)"),
	u16("int(0 to x)"),
	u16("int(x to 5)"),
	u16("int(0 65535)"),
	u16("int( 0  to  65535 )"),
	u16("bits(16)"),
	u16("bits(8)"),
	u16("bits(64)"),
	u16("bits(+64)"),
	u16("bits(65)"),
	u16("bits(0)"),
	u16("bits( 12)"),
	u16("bits(x)"),
	u16("bits()"),
	u16("bits(99999999999999999999)"),
	u16("int(i64.min to i64.max)"),
	u16("int(i64.min to 5)"),
	u16("int(0 to u64.max)"),
	u16("int(0 to i64.max)"),
	u16("int(0 to i32.max)"),
	u16("int(0 to u32.max)"),
	u16("int(0x0 to 0xFFFF_FFFF)"),
	u16("int(0 to 0b1111)"),
	u16("int(0 to 0o17)"),
	u16("int(0 to 017)"),
	u16("int(0 to 08)"),
	u16("int(0 to 0x)"),
	u16("int(0 to 1__0)"),
	u16("int(0 to _10)"),
	u16("int(0 to 10_)"),
	u16("int(0 to 0_7)"),
	u16("int(0 to 0x_F)"),
	u16("int(-0 to 9)"),
	u16("int(+1 to 5)"),
	u16("int(0 to -1)"),
	u16("int(0 to 99999999999999999999999)"),
	u16("int(-99999999999999999999999 to 5)"),
	u16("int(0 to 18446744073709551615)"),
	u16("int(0 to 18446744073709551616)"),
	u16("int(-9223372036854775808 to 9223372036854775807)"),
	u16("Count"),
	u16("diag.U32"),
	u16("Missing"),
	{{"end 'Tree'", "end 'Treee'"}},
	appendText("type Tree\nend 'Tree'"),
	appendText("export typealias U16 = Count"),
	appendText("union Odd uses A, B implements Error\n\tone(a A, b B)\nend 'Odd'"),
	appendText("type Spaced uses A ,  B\nend 'Spaced'"),
	appendText("type Unended"),
	appendText("enum Bad uses\nend 'Bad'"),
}

// cacheTablesCases are changes of a union and an enum that a stored value holds.
var cacheTablesCases = []tableChange{
	{{"\tstated(count Count)", "\tstated(count)"}},
	{{"\tstated(count Count)", "\tstated(count Count, more cown with Count)"}},
	{{"\tstated(count Count)", "\tstated(count Count, more Array with (table.IntMap with Count))"}},
	{{"\tstated(count Count)", "\tstated(count Count, pair (Count))"}},
	{{"\tstated(count Count)", "\tstated()"}},
	{{"\tstated(count Count)", "\tstated"}},
	{{"\tstated(count Count)", "\tstated(count Count) = 3"}},
	{{"\tstated(count Count)", "\tstated(count Count) junk"}},
	{{"\tstated(count Count)", "\tstated(count Count)) = (x)"}},
	{{"\tstated(count Count)", "\tstated( count  Count )"}},
	{{"\treceiver(local LocalID)", "\treceiver(local LocalID)\n\tnone"}},
	{{"\tarmThen\n", "\tarmThen = 4\n"}},
	{{"\tarmThen\n", "\tarmThen\n\tarmElse\n"}},
	{{"\tarmThen\n", "\tarmThen(x Count)\n"}},
	{{"\tarmThen\n", "\texport function x()\n"}},
	{{"end 'ArmKind'", "end 'ArmKinds'"}},
}

// cacheDiagCases are changes of the module ids, which every tree stores.
var cacheDiagCases = []tableChange{
	{{"export typealias ModuleID = int(-1 to 2147483647)", "export typealias ModuleID = int(-1 to i32.max)"}},
	{{"export typealias ModuleID = int(-1 to 2147483647)", "export typealias ModuleID = int(i64.min to i64.max)"}},
	{{"export typealias ModuleID = int(-1 to 2147483647)", "export typealias ModuleID = int(0 to 2147483647)"}},
	{{"export typealias ModuleID = int(-1 to 2147483647)", "export typealias ModuleID = U32"}},
	{{"export typealias U32 = int(0 to 4294967295)", "export typealias U32 = int(0 to 4294967296)"}},
	{{"export typealias U32 = int(0 to 4294967295)", "export typealias U32 = bits(32)"}},
}

// cacheMapCases are changes of the maps' declarations.
var cacheMapCases = []tableChange{
	{{"export type IntMap uses V", "export type IntMap uses V, W"}},
	{{"export type StringMap uses V", "export type StringMap"}},
}

// cacheIrCases are changes of an IR function's declaration.
var cacheIrCases = []tableChange{
	{{"\texport var paramCount as Count", "\texport var paramCount as FullRangeInt"}},
	{{"\texport var paramCount as Count", "\texport var paramCount as ast.U16"}},
	{{"\texport var paramCount as Count", "\texport var paramCount as opt.Leaves"}},
	{{"\tkindScalar\n", "\tkindScalar = 5\n"}},
	{{"\texport var name as String", "\texport var name as Array with ast.Tree"}},
}

// cacheOptCases are changes of the leaves, which opt stores.
var cacheOptCases = []tableChange{
	{{"\tvar slot as Count", "\tvar slot as String"}},
	{{"\tvar slot as Count", "\tvar slot as ir.IrKind"}},
	{{"\tvar slot as Count", "\tvar slot as table.IntMap with ast.Record"}},
}

// cacheCheckCases are changes of a module's checked functions.
var cacheCheckCases = []tableChange{
	{{"\texport var entry as ast.FuncID", "\texport var entry as ast.Tree"}},
	{{"\texport var entry as ast.FuncID", "\texport var entry as table.StringMap with ast.FuncID"}},
	{{"\texport var entry as ast.FuncID", "\texport var entry as frozen with ast.FuncIDList"}},
}
