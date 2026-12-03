package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// irTable is the table that both internal/irgen and gen's ir read, and irOutputs the files that both write, while the Go
// generator is kept to prove the port byte for byte.
const irTable = "self/ir/ops.tsv"

var irOutputs = []string{"self/ir/ir_gen.maxon", "self/ir/evaluate_gen.maxon"}

// irSameAsGo proves gen's ir the Go generator's port: run after the Go generators have written the files, gen writes the same
// bytes over them; with the files deleted, gen ir alone writes them again with the same bytes; and for each table of irPortCases
// both generators refuse it with the same message, or both write the same files.
func irSameAsGo(gen string) error {
	goSums, err := irHashes()
	if err != nil {
		return err
	}
	if err := quiet(nil, gen); err != nil {
		return err
	}
	if err := irSameHashes(goSums, "gen"); err != nil {
		return err
	}
	for _, path := range irOutputs {
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	if err := quiet(nil, gen, "ir"); err != nil {
		return err
	}
	if err := irSameHashes(goSums, "gen ir from scratch"); err != nil {
		return err
	}
	return irCasesSameAsGo(gen)
}

// irHashes is the content hash of each output.
func irHashes() (map[string][32]byte, error) {
	sums := map[string][32]byte{}
	for _, path := range irOutputs {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		sums[path] = sha256.Sum256(data)
	}
	return sums, nil
}

// irSameHashes fails naming the first output whose bytes are no longer the Go's.
func irSameHashes(goSums map[string][32]byte, what string) error {
	sums, err := irHashes()
	if err != nil {
		return err
	}
	for _, path := range irOutputs {
		if sums[path] != goSums[path] {
			return fmt.Errorf("%s wrote %s other than internal/irgen writes it", what, path)
		}
	}
	return nil
}

// irCasesSameAsGo runs both generators on each table of irPortCases, each in a tree of its own, and fails naming the first
// table they disagree on.
func irCasesSameAsGo(gen string) error {
	table, err := os.ReadFile(irTable)
	if err != nil {
		return err
	}
	gen, err = filepath.Abs(gen)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "irport")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	goGen := filepath.Join(dir, "irgen"+filepath.Ext(gen))
	if err := quiet(nil, "go", "build", "-o", goGen, "./internal/irgen"); err != nil {
		return err
	}
	problems := make([]error, len(irPortCases))
	var wg sync.WaitGroup
	for i, c := range irPortCases {
		src, err := c.apply(string(table))
		if err != nil {
			return err
		}
		wg.Go(func() { problems[i] = irCaseSameAsGo(gen, goGen, filepath.Join(dir, fmt.Sprint(i)), src) })
	}
	wg.Wait()
	for i, problem := range problems {
		if problem != nil {
			return fmt.Errorf("the table changed by %q: %w", irPortCases[i], problem)
		}
	}
	return nil
}

// irCaseSameAsGo runs both generators on the table src in the tree, which a go.mod marks as the repository's root for the Go's
// reader (internal/irtable): the Go one from its own directory, from which it names its outputs ../../self/ir/.
func irCaseSameAsGo(gen, goGen, tree, src string) error {
	goDir := filepath.Join(tree, "internal", "irgen")
	for _, d := range []string{"self/ir", "internal/irgen"} {
		if err := os.MkdirAll(filepath.Join(tree, d), 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(tree, "go.mod"), []byte("module irport\n"), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tree, filepath.FromSlash(irTable)), []byte(src), 0o644); err != nil {
		return err
	}
	goMessage, goErr := output(nil, goDir, goGen)
	goFiles, err := takeIrOutputs(tree)
	if err != nil {
		return err
	}
	genMessage, genErr := output(nil, tree, gen, "ir")
	genFiles, err := takeIrOutputs(tree)
	if err != nil {
		return err
	}
	goMessage = irMessage(goMessage, "irgen: ", "panic: ")
	genMessage = irMessage(genMessage, "gen ir: ")
	switch {
	case (goErr == nil) != (genErr == nil):
		return fmt.Errorf("internal/irgen says %q (%v) and gen ir %q (%v)", goMessage, goErr, genMessage, genErr)
	case goMessage != genMessage:
		return fmt.Errorf("internal/irgen says %q and gen ir %q", goMessage, genMessage)
	}
	for _, path := range irOutputs {
		if goFiles[path] != genFiles[path] {
			return fmt.Errorf("gen ir writes %s other than internal/irgen", path)
		}
	}
	return nil
}

// irMessage is the first line a generator wrote, without the prefix that names the program: the Go's reader panics on a row it
// cannot read, and its generator says what the check refused.
func irMessage(text string, prefixes ...string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	for _, p := range prefixes {
		line = strings.TrimPrefix(line, p)
	}
	return line
}

// takeIrOutputs reads and removes the outputs written in the tree, by their path from its root.
func takeIrOutputs(tree string) (map[string]string, error) {
	files := map[string]string{}
	for _, path := range irOutputs {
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

// irChange is a change of the table: each of its pairs replaces the first place of its old text with its new, and an empty old
// text appends the new one.
type irChange [][2]string

func (c irChange) apply(table string) (string, error) {
	for _, pair := range c {
		if pair[0] == "" {
			table += pair[1]
			continue
		}
		if !strings.Contains(table, pair[0]) {
			return "", fmt.Errorf("the IR port's case %q no longer finds its place in %s", pair[0], irTable)
		}
		table = strings.Replace(table, pair[0], pair[1], 1)
	}
	return table, nil
}

// irZz appends an instruction Zz with the template text and the operand rows.
func irZz(text string, operands ...string) irChange {
	var rows strings.Builder
	rows.WriteString("instr\tZz\tvalue\t-\tnone\t" + text + "\tZz is a test.\n")
	for _, o := range operands {
		rows.WriteString("operand\tZz\t" + o + "\n")
	}
	return irChange{{"", rows.String()}}
}

// irPortCases are changes of the table that one problem each refuses, a case of each problem the generator can find, and
// changes that it generates.
var irPortCases = []irChange{
	{{"", "bogus\tx\n"}},
	{{"", "effect\tA\tB\n"}},
	{{"", "case\tBinOp\tX\tx\t-\n"}},
	{{"", "operand\tConst\tX\treg\ta\t-\t-\t-\t-\n"}},
	{{"operand\tThrow\tErr\treg", "operand\tThrow\tErr\tregister"}},
	{{"term\tTrap\t-", "term\tTrap\tmaybe"}},
	{{"\tcall notWord\t", "\tcall\t"}},
	{{"\tshift left\n", "\tshift up\n"}},
	{{"\" else \"", "else"}},
	{{"", "term\tThrow\t-\t-\tnone\tthrow\tagain\n"}},
	{{"term\tTrap\t-", "term\tTrap\tvalue"}},
	{{"", "operand\tThrow\tErr\treg\tvalue\t-\t-\t-\t-\n"}},
	{{"operand\tThrow\tErr\treg\tvalue", "operand\tThrow\tErr\treg\timm"}},
	irZz("zz{F}", "F\tfloats\ta\t-\t-\t-\t\" floats \""),
	irZz("zz {A}{B}", "A\treg\ta\t-\t-\t-\t-", "B\treg\ta\t-\t-\t-\t-"),
	irZz("zz {A}", "A\treg\ta\tb\t-\t-\t-"),
	irZz("zz {A}", "A\tmoreRegs\tc\t-\t-\t-\t-"),
	{{"", "term\tZt\t-\t-\tnone\tzt {T}{M}\tZt is a test.\noperand\tZt\tT\tblock\ttarget\t-\t-\t-\t-\noperand\tZt\tM\tmoreEdgeArgs\totherArgs\t-\t-\t-\t-\n"}},
	{{"", "term\tZt\t-\t-\tnone\tzt {E}\tZt is a test.\noperand\tZt\tE\tedgeArgs\targs\ttargetArgs\t-\t-\t-\n"}},
	irZz("zz {E}", "E\tenum\tsub\t-\tNope\t-\t-"),
	irZz("zz{F}", "F\tflag\tflags\t-\t-\tNope\t\" f\""),
	irZz("zz{F}", "F\tflag\tflags\t-\t-\tChecked\t-"),
	irZz("zz", "A\treg\ta\t-\t-\t-\t-"),
	irZz("zz {Q}"),
	{{"", "instr\tZz\tvalue\tTeleports\tnone\tzz\tZz is a test.\n"}},
	{{"", "instr\tZz\tvalue\tExits\tnone\tzz\tZz is a test.\n"}},
	irZz("zz {"),
	{{"", "instr\tZz\tvalue\t-\tcases Op words\tzz\tZz is a test.\n"}},
	{{"", "instr\tZz\tvalue\t-\tcall f\tzz {A}{B}{C}\tZz is a test.\noperand\tZz\tA\treg\ta\t-\t-\t-\t-\noperand\tZz\tB\treg\tb\t-\t-\t-\t-\noperand\tZz\tC\treg\tvalue\t-\t-\t-\t-\n"}},
	{{"", "instr\tZz\tvalue\t-\tcall f\tzz {S}\tZz is a test.\noperand\tZz\tS\tslot\timm\t-\t-\t-\t-\n"}},
	{{"", "instr\tZz\tvalue\t-\tcases W words\tzz.{W}\tZz is a test.\noperand\tZz\tW\tenum\tsub\t-\tRawWidth\t-\t-\n"}},
	{{"instr\tConst\tvalue\t-\tnone", "instr\tConst\tvalue\t-\t-"}},
	{{"call negateWord negateFits", "call negateWord"}},
	{{"cases Op words\t{Op}{Unsigned}", "cases Left words\t{Op}{Unsigned}"}},
	{{"case\tRawWidth\t8\t8\t-", "case\tRawWidth\t8\t8\tquotient"}},
	{{"\tshift left\n", "\t-\n"}},
	{{"operand\tBin\tUnsigned\tflag\tflags\t-\t-\tUnsigned\t\".u\"\n", ""}},
	{{"cases Op doubles\tf{Op} {Left}", "cases Op words\tf{Op} {Left}"}},
	{{"\tquotient\n", "\tholds less\n"}},
	{{"\tholds equal\n", "\tholds\n"}},
	{{"\tholds equal\n", "\tholds less equal greater\n"}},
	{{"cases Op doubles ast.floatCompare", "cases Op doubles"}},
	{{"range zero signed greater equal", "range zero unsigned greater equal"}},
	{{"operand\tCmp\tUnsigned\tflag\tflags\t-\t-\tUnsigned\t\".u\"\n", ""}, {"cmp.{Op}{Unsigned} {Left}", "cmp.{Op} {Left}"}},
	{{"\tnot {Src}\t", "\t{Src} not\t"}},
	{{"\tnot {Src}\t", "\tnot\" {Src}\t"}},
	{{"\tnot {Src}\t", "\tnot\\ {Src}\t"}},
	{},
	irZz("zz {A}, {B}{F}", "A\treg\ta\t-\t-\t-\t-", "B\tword\timm\t-\t-\t-\t-", "F\tflag\tflags\t-\t-\tBorrow\t\" borrow\""),
	{{"", "enum\tZe\tZe\tZe is a test.\ncase\tZe\tOne\tone\t-\ncase\tZe\tTwo\ttwo\t-\nflag\tZf\tZf is a test.\n"}},
}
