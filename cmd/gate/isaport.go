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

// isaPorts are the ports proved while their Go generators are kept: internal/textgen, an entry for each file whose changes its
// cases make (the table of the classes and categories and Unicode's data files).
var isaPorts = []isaPort{
	unicodePort("runtime/unicode.tsv", unicodeTableCases),
	unicodePort("internal/textgen/ucd/GraphemeBreakProperty.txt", unicodeGraphemeCases),
	unicodePort("internal/textgen/ucd/emoji-data.txt", unicodeEmojiCases),
	unicodePort("internal/textgen/ucd/DerivedGeneralCategory.txt", unicodeCategoryCases),
}

// unicodeInputs are what internal/textgen reads: its table and Unicode's data files.
var unicodeInputs = []string{
	"runtime/unicode.tsv", "internal/textgen/ucd/GraphemeBreakProperty.txt", "internal/textgen/ucd/emoji-data.txt",
	"internal/textgen/ucd/DerivedGeneralCategory.txt",
}

var unicodeOutputs = []string{
	"runtime/unicode_gen.maxon", "self/interp/unicode_gen.maxon", "self/syntax/unicode_gen.maxon", "runtime/ucdtables_gen.maxon",
	"self/interp/ucdtables_gen.maxon",
}

// unicodePort is the port of internal/textgen with the cases that change one of its inputs.
func unicodePort(table string, cases []tableChange) isaPort {
	var inputs []string
	for _, in := range unicodeInputs {
		if in != table {
			inputs = append(inputs, in)
		}
	}
	return isaPort{table: table, inputs: inputs, goDir: "internal/textgen", genName: "unicode", outputs: unicodeOutputs, cases: cases}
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

// unicodeTableCases are changes of the table that its reader refuses, or that change the tables.
var unicodeTableCases = []tableChange{
	{{"class\tclassOther\t-", "klass\tclassOther\t-"}},
	{{"class\tclassOther\t-", "class\tclassOther"}},
	{{"category\tCn", "category\tCn\t-"}},
	{{"class\tclassPrepend\tPrepend\n", ""}},
	{{"class\tclassPrepend\tPrepend", "class\tclassPrepend\tPrepends"}},
	{{"class\tclassCarriageReturn\tCR\nclass\tclassLineFeed\tLF", "class\tclassLineFeed\tLF\nclass\tclassCarriageReturn\tCR"}},
	{{"class\tclassHangulLV\tLV\n", ""}},
	{{"class\tclassHangulLV\tLV", "class\tclassHangulLV\tLVT"}},
	{{"class\tclassOther\t-", "class\tclassOther\tCR"}},
	{{"category\tCs\n", ""}},
	{{"category\tLu\ncategory\tLl", "category\tLl\ncategory\tLu"}},
	appendText("class\tclassMore\tMore"),
	appendText("category\tXx"),
	appendText("category\tA0\ncategory\tA1\ncategory\tA2\ncategory\tA3\ncategory\tA4\ncategory\tA5\ncategory\tA6\ncategory\tA7\ncategory\tA8\ncategory\tA9\ncategory\tB0\ncategory\tB1\ncategory\tB2\ncategory\tB3\ncategory\tB4"),
	appendText("category\tA0\ncategory\tA1\ncategory\tA2\ncategory\tA3\ncategory\tA4\ncategory\tA5\ncategory\tA6\ncategory\tA7\ncategory\tA8\ncategory\tA9\ncategory\tB0\ncategory\tB1\ncategory\tB2"),
	appendText("# a comment\r"),
	appendText("category\tYy\r"),
}

// unicodeGraphemeCases are changes of the grapheme break properties.
var unicodeGraphemeCases = []tableChange{
	{{"0600..0605    ; Prepend", "0600..0605    ; Prepends"}},
	{{"0600..0605    ; Prepend", "0600..06G5    ; Prepend"}},
	{{"0600..0605    ; Prepend", "0600..110000    ; Prepend"}},
	{{"0600..0605    ; Prepend", "0600.0605    ; Prepend"}},
	{{"0600..0605    ; Prepend", "0600..    ; Prepend"}},
	{{"0600..0605    ; Prepend", "..0605    ; Prepend"}},
	{{"0600..0605    ; Prepend", "+600    ; Prepend"}},
	{{"0600..0605    ; Prepend", "0000600    ; Prepend"}},
	{{"0600..0605    ; Prepend", "0605..0600    ; Prepend"}},
	{{"0600..0605    ; Prepend", "0600..0605    ; Control"}},
	{{"0600..0605    ; Prepend", "0600..0605    ; Prepend ; more"}},
	{{"0600..0605    ; Prepend", "0600..0605      Prepend"}},
	{{"0600..0605    ; Prepend", "0600..0605    ; Prepend\r"}},
	{{"0600..0605    ; Prepend", "06aa..06Af    ; Prepend"}},
	{{"AC00          ; LV", "AC00          ; LVT"}},
	{{"000D          ; CR", "000D          ; LF"}},
	{{"0000..0009    ; Control", "0000..0009    ; Prepend"}},
	appendText("AC01 ; LV"),
	appendText("1F600 ; Extend"),
	appendText("10FFFF ; Control"),
	appendText("# 0041 ; Control"),
	appendText("0041 # ; Control"),
	appendText("  0041  ;  Control  "),
}

// unicodeEmojiCases are changes of the emoji data.
var unicodeEmojiCases = []tableChange{
	{{"00A9          ; Extended_Pictographic", "00A9          ; Extended_Pictographics"}},
	{{"00A9          ; Extended_Pictographic", "00A9          ; Extend"}},
	{{"00A9          ; Extended_Pictographic", "00Z9          ; Extended_Pictographic"}},
	appendText("0041 ; Extended_Pictographic"),
	appendText("AC00 ; Extended_Pictographic"),
}

// unicodeCategoryCases are changes of the General_Category data.
var unicodeCategoryCases = []tableChange{
	{{"0378..0379    ; Cn", "0378..0379    ; Xx"}},
	{{"0378..0379    ; Cn", "0378..037G    ; Cn"}},
	{{"0378..0379    ; Cn", "0378..110000    ; Cn"}},
	{{"0378..0379    ; Cn", "0378..0379    ; Lu"}},
	{{"0378..0379    ; Cn", "0378..0379    ; Cn ; x"}},
	{{"0378..0379    ; Cn", "0378..0379    ; Cn\r"}},
	{{"0378..0379    ; Cn", "0378..0379    ;"}},
	{{"0041..005A    ; Lu", "0041..005A    ; Ll"}},
	{{"0041..005A    ; Lu", "005A..0041    ; Lu"}},
	appendText("E0080 ; So"),
	appendText("10000..10FFFF ; Co"),
	appendText("10000..10FFFF ; Cn"),
	appendText("1F600 ; Cn"),
	appendText("00e9 ; Lu"),
}
