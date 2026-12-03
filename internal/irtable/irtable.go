// Package irtable reads the table of IR operations, self/ir/ops.tsv, for internal/rulegen, which checks the operations and
// operands of the rewrite rules against it until its port to gen/. gen/ir checks the table and writes self/ir's code from
// it, so this reader takes only what rulegen reads (the operations, their operands and the enums' cases), and panics on a row
// it cannot read.
package irtable

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// TablePath is the table's path from the repository's root.
const TablePath = "self/ir/ops.tsv"

// Kind is what an operand is, which says how it is read, written, printed and encoded (the table's header).
type Kind int

const (
	KReg Kind = iota
	KRegs
	KMoreRegs
	KSlot
	KInt
	KWord
	KSymbol
	KEnum
	KFlag
	KBlock
	KFail
	KText
	KType
	KCallee
	KRoutine
	KErrorReg
	KBody
	KDatum
	KFrameBox
	KCases
	KTable
	KFloats
	KFailure
	KEdgeArgs
	KMoreEdgeArgs
)

// kindWords are the kinds as the table names them, in the order of Kind.
var kindWords = []string{"reg", "regs", "moreRegs", "slot", "int", "word", "symbol", "enum", "flag", "block", "fail", "text",
	"type", "callee", "routine", "errorReg", "body", "datum", "frameBox", "cases", "table", "floats", "failure", "edgeArgs",
	"moreEdgeArgs"}

// Field is a field of a record.
type Field string

const (
	FDst      Field = "dst"
	FA        Field = "a"
	FB        Field = "b"
	FC        Field = "c"
	FImm      Field = "imm"
	FSub      Field = "sub"
	FFlags    Field = "flags"
	FValue    Field = "value"
	FThen     Field = "target"
	FElse     Field = "other"
	FFirst    Field = "first"
	FCount    Field = "count"
	FArgs     Field = "args"
	FThenArgs Field = "targetArgs"
	FElseArgs Field = "otherArgs"
)

// Operand is one operand of an operation.
type Operand struct {
	Name  string
	Kind  Kind
	Field Field
	Count Field
	Enum  string
	Flag  string
	Text  string
}

// Result is what an operation gives.
type Result int

const (
	NoResult Result = iota
	ValueResult
	OptionalResult
)

// Op is an operation, an instruction or a terminator when Term is set.
type Op struct {
	Name     string
	Term     bool
	Result   Result
	Operands []Operand
}

// Enum is a small closed set an operand names.
type Enum struct {
	Name, Prefix string
	Cases        []EnumCase
}

// EnumCase is a value of an enum.
type EnumCase struct {
	Name, Text string
}

// Table is the rows of the table that rulegen reads.
type Table struct {
	Ops   []Op
	Enums []Enum
}

var table = load()

var (
	// Ops are the operations, instructions and terminators, in the order of their opcodes.
	Ops = table.Ops
	// Enums are the small closed sets that operands name.
	Enums = table.Enums
)

// load reads the table from the repository's root, which holds go.mod, above the working directory.
func load() Table {
	root, err := repositoryRoot()
	if err != nil {
		panic(err)
	}
	text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(TablePath)))
	if err != nil {
		panic(err)
	}
	t, err := Parse(string(text))
	if err != nil {
		panic(err)
	}
	return t
}

// repositoryRoot is the nearest directory at or above the working directory that holds go.mod.
func repositoryRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		up := filepath.Dir(dir)
		if up == dir {
			return "", errors.New("irtable: no go.mod at or above the working directory")
		}
		dir = up
	}
}

// columns is how many columns a row of each kind has; rulegen reads the rows of enum, case, instr, term and operand.
var columns = map[string]int{"effect": 2, "enum": 4, "case": 5, "flag": 3, "termflag": 3, "instr": 7, "term": 7, "operand": 9}

// Parse reads the table's text.
func Parse(text string) (Table, error) {
	var t Table
	for n, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if err := t.row(strings.Split(line, "\t")); err != nil {
			return Table{}, fmt.Errorf("%s:%d: %w", TablePath, n+1, err)
		}
	}
	return t, nil
}

func (t *Table) row(cols []string) error {
	need, ok := columns[cols[0]]
	if !ok {
		return fmt.Errorf("%s is no kind of row", cols[0])
	}
	if len(cols) != need {
		return fmt.Errorf("a %s row has %d columns, found %d", cols[0], need, len(cols))
	}
	switch cols[0] {
	case "enum":
		t.Enums = append(t.Enums, Enum{Name: cols[1], Prefix: cols[2]})
	case "case":
		if len(t.Enums) == 0 || t.Enums[len(t.Enums)-1].Name != cols[1] {
			return fmt.Errorf("a case of %s, which is not the enum above it", cols[1])
		}
		e := &t.Enums[len(t.Enums)-1]
		e.Cases = append(e.Cases, EnumCase{Name: cols[2], Text: cols[3]})
	case "instr", "term":
		results := map[string]Result{"-": NoResult, "value": ValueResult, "optional": OptionalResult}
		result, ok := results[cols[2]]
		if !ok {
			return fmt.Errorf("%s is no result", cols[2])
		}
		t.Ops = append(t.Ops, Op{Name: cols[1], Term: cols[0] == "term", Result: result})
	case "operand":
		if len(t.Ops) == 0 || t.Ops[len(t.Ops)-1].Name != cols[1] {
			return fmt.Errorf("an operand of %s, which is not the operation above it", cols[1])
		}
		kind := slices.Index(kindWords, cols[3])
		if kind < 0 {
			return fmt.Errorf("%s is no kind of operand", cols[3])
		}
		text := ""
		if cols[8] != "-" {
			if len(cols[8]) < 2 || !strings.HasPrefix(cols[8], `"`) || !strings.HasSuffix(cols[8], `"`) {
				return fmt.Errorf("%s is no text in double quotes", cols[8])
			}
			text = cols[8][1 : len(cols[8])-1]
		}
		o := &t.Ops[len(t.Ops)-1]
		o.Operands = append(o.Operands, Operand{Name: cols[2], Kind: Kind(kind), Field: Field(cell(cols[4])),
			Count: Field(cell(cols[5])), Enum: cell(cols[6]), Flag: cell(cols[7]), Text: text})
	}
	return nil
}

// cell is a cell of the table, "" where it is -.
func cell(text string) string {
	if text == "-" {
		return ""
	}
	return text
}
