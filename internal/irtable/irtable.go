// Package irtable reads the table of IR operations, self/ir/ops.tsv, for the Go generators that check against it until
// their ports to gen/: internal/rulegen checks the operations and operands of the rewrite rules against it, and
// internal/irgen writes self/ir's records, printer, visitors and evaluators from it while gen/ir proves its port. gen/ir
// checks the table; this reader reads its rows, and panics on a row it cannot read with the place and the problem that
// gen/ir names.
package irtable

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

// Operand is one operand of an operation, of the table's line Line.
type Operand struct {
	Name  string
	Kind  Kind
	Field Field
	Count Field
	Enum  string
	Flag  string
	Text  string
	Line  int
}

// Result is what an operation gives.
type Result int

const (
	NoResult Result = iota
	ValueResult
	OptionalResult
)

// Effect is what an operation does besides reading its operands and writing its result.
type Effect string

const (
	EffReads     Effect = "Reads"
	EffWrites    Effect = "Writes"
	EffCalls     Effect = "Calls"
	EffAllocates Effect = "Allocates"
	EffFrees     Effect = "Frees"
	EffExits     Effect = "Exits"
	// EffFails is the effect of an operation that can fail, which the generator derives and gives the last bit.
	EffFails Effect = "Fails"
)

// Op is an operation, an instruction or a terminator when Term is set, of the table's line Line.
type Op struct {
	Name     string
	Term     bool
	Doc      string
	Result   Result
	Operands []Operand
	Effects  []Effect
	Text     string
	Eval     Eval
	Line     int
}

// Enum is a small closed set an operand names.
type Enum struct {
	Name, Prefix, Doc string
	Cases             []EnumCase
	Line              int
}

// EnumCase is a value of an enum.
type EnumCase struct {
	Name, Text string
	Eval       CaseEval
	Line       int
}

// Flag is a bit of a record's flags.
type Flag struct {
	Name, Doc string
	Line      int
}

// EvalForm is how an operation is computed.
type EvalForm int

const (
	EvalUnset EvalForm = iota
	EvalNone
	EvalByCase
	EvalCall
)

// Domain is what the operands of an operation that its cases compute are.
type Domain int

const (
	OverWords Domain = iota
	OverDoubles
)

// Eval says what an operation computes (the table's header, "computes").
type Eval struct {
	Form       EvalForm
	Of         string
	Over       Domain
	Func, Fits string
}

// CaseForm is what one case of an enum computes.
type CaseForm int

const (
	CaseNone CaseForm = iota
	CaseWrap
	CaseDivide
	CaseBitwise
	CaseShift
	CaseOrder
	CaseDouble
	CaseRange
	CaseHigh
)

// Order is how two numbers compare.
type Order int

const (
	OrdLess Order = iota
	OrdEqual
	OrdGreater
	OrdUnordered
)

var orderWords = []string{"less", "equal", "greater", "unordered"}

// BitOp is a bit by bit operation.
type BitOp int

const (
	BitAnd BitOp = iota
	BitOr
	BitXor
)

var bitWords = []string{"and", "or", "xor"}

// CaseEval is what one case of an enum computes.
type CaseEval struct {
	Form                     CaseForm
	Wrap                     string
	FitsUnsigned, FitsSigned string
	Remainder                bool
	Bits                     BitOp
	Left                     bool
	Holds                    []Order
	Func                     string
	Zero, Unsigned           bool
}

// Table is every row of the table.
type Table struct {
	Ops              []Op
	Enums            []Enum
	Flags, TermFlags []Flag
	Effects          []Effect
}

var table = load()

var (
	// Ops are the operations, instructions and terminators, in the order of their opcodes.
	Ops = table.Ops
	// Enums are the small closed sets that operands name.
	Enums = table.Enums
	// Flags are the bits of an instruction's flags, in the order of their bits.
	Flags = table.Flags
	// TermFlags are the bits of a terminator's flags, in the order of their bits.
	TermFlags = table.TermFlags
	// Effects are the effects of an operation in the order of their bits, without EffFails, which comes last.
	Effects = table.Effects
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

// columns is how many columns a row of each kind has.
var columns = map[string]int{"effect": 2, "enum": 4, "case": 5, "flag": 3, "termflag": 3, "instr": 7, "term": 7, "operand": 9}

// Parse reads the table's text.
func Parse(text string) (Table, error) {
	var t Table
	for n, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if err := t.row(n+1, strings.Split(line, "\t")); err != nil {
			return Table{}, fmt.Errorf("%s:%d: %w", TablePath, n+1, err)
		}
	}
	return t, nil
}

func (t *Table) row(line int, cols []string) error {
	need, ok := columns[cols[0]]
	if !ok {
		return fmt.Errorf("%s is no kind of row", cols[0])
	}
	if len(cols) != need {
		return fmt.Errorf("a %s row has %d columns, found %d", cols[0], need, len(cols))
	}
	switch cols[0] {
	case "effect":
		t.Effects = append(t.Effects, Effect(cols[1]))
	case "enum":
		t.Enums = append(t.Enums, Enum{Name: cols[1], Prefix: cols[2], Doc: doc(cols[3]), Line: line})
	case "case":
		if len(t.Enums) == 0 || t.Enums[len(t.Enums)-1].Name != cols[1] {
			return fmt.Errorf("a case of %s, which is not the enum above it", cols[1])
		}
		ev, ok := caseEval(cols[4])
		if !ok {
			return fmt.Errorf("%q is no way to compute", cols[4])
		}
		e := &t.Enums[len(t.Enums)-1]
		e.Cases = append(e.Cases, EnumCase{Name: cols[2], Text: cols[3], Eval: ev, Line: line})
	case "flag":
		t.Flags = append(t.Flags, Flag{Name: cols[1], Doc: doc(cols[2]), Line: line})
	case "termflag":
		t.TermFlags = append(t.TermFlags, Flag{Name: cols[1], Doc: doc(cols[2]), Line: line})
	case "instr", "term":
		results := map[string]Result{"-": NoResult, "value": ValueResult, "optional": OptionalResult}
		result, ok := results[cols[2]]
		if !ok {
			return fmt.Errorf("%s is no result", cols[2])
		}
		var effects []Effect
		for _, w := range words(cols[3]) {
			effects = append(effects, Effect(w))
		}
		ev, ok := opEval(cols[4])
		if !ok {
			return fmt.Errorf("%q is no way to compute", cols[4])
		}
		t.Ops = append(t.Ops, Op{Name: cols[1], Term: cols[0] == "term", Result: result, Effects: effects, Eval: ev,
			Text: cell(cols[5]), Doc: doc(cols[6]), Line: line})
	case "operand":
		if len(t.Ops) == 0 || t.Ops[len(t.Ops)-1].Name != cols[1] {
			return fmt.Errorf("an operand of %s, which is not the operation above it", cols[1])
		}
		kind := -1
		for i, w := range kindWords {
			if w == cols[3] {
				kind = i
			}
		}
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
			Count: Field(cell(cols[5])), Enum: cell(cols[6]), Flag: cell(cols[7]), Text: text, Line: line})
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

// doc is a doc cell as the comment of the generated code has it, the line breaks of which start with //.
func doc(text string) string {
	return strings.ReplaceAll(cell(text), `\n`, "\n// ")
}

// words are the words of a cell.
func words(text string) []string {
	return strings.Fields(cell(text))
}

// opEval reads what an operation computes.
func opEval(text string) (Eval, bool) {
	w := strings.Fields(text)
	switch {
	case len(w) == 1 && w[0] == "-":
		return Eval{Form: EvalUnset}, true
	case len(w) == 1 && w[0] == "none":
		return Eval{Form: EvalNone}, true
	case (len(w) == 2 || len(w) == 3) && w[0] == "call":
		e := Eval{Form: EvalCall, Func: w[1]}
		if len(w) == 3 {
			e.Fits = w[2]
		}
		return e, true
	case (len(w) == 3 || len(w) == 4) && w[0] == "cases" && (w[2] == "words" || w[2] == "doubles"):
		e := Eval{Form: EvalByCase, Of: w[1], Over: OverWords}
		if w[2] == "doubles" {
			e.Over = OverDoubles
		}
		if len(w) == 4 {
			e.Func = w[3]
		}
		return e, true
	}
	return Eval{}, false
}

// caseEval reads what a case computes.
func caseEval(text string) (CaseEval, bool) {
	w := strings.Fields(text)
	if len(w) == 0 {
		return CaseEval{}, false
	}
	orders := func(ws []string) ([]Order, bool) {
		var out []Order
		for _, x := range ws {
			i := index(orderWords, x)
			if i < 0 {
				return nil, false
			}
			out = append(out, Order(i))
		}
		return out, true
	}
	switch {
	case len(w) == 1 && w[0] == "-":
		return CaseEval{}, true
	case len(w) == 4 && w[0] == "wrap":
		return CaseEval{Form: CaseWrap, Wrap: w[1], FitsUnsigned: w[2], FitsSigned: w[3]}, true
	case len(w) == 1 && w[0] == "quotient":
		return CaseEval{Form: CaseDivide}, true
	case len(w) == 1 && w[0] == "remainder":
		return CaseEval{Form: CaseDivide, Remainder: true}, true
	case len(w) == 2 && w[0] == "bitwise" && index(bitWords, w[1]) >= 0:
		return CaseEval{Form: CaseBitwise, Bits: BitOp(index(bitWords, w[1]))}, true
	case len(w) == 2 && w[0] == "shift" && (w[1] == "left" || w[1] == "right"):
		return CaseEval{Form: CaseShift, Left: w[1] == "left"}, true
	case w[0] == "holds":
		holds, ok := orders(w[1:])
		return CaseEval{Form: CaseOrder, Holds: holds}, ok
	case len(w) == 2 && w[0] == "double":
		return CaseEval{Form: CaseDouble, Func: w[1]}, true
	case len(w) == 2 && w[0] == "high":
		return CaseEval{Form: CaseHigh, Func: w[1]}, true
	case len(w) >= 3 && w[0] == "range" && (w[1] == "zero" || w[1] == "bound") && (w[2] == "signed" || w[2] == "unsigned"):
		holds, ok := orders(w[3:])
		return CaseEval{Form: CaseRange, Zero: w[1] == "zero", Unsigned: w[2] == "unsigned", Holds: holds}, ok
	}
	return CaseEval{}, false
}

func index(list []string, w string) int {
	for i, x := range list {
		if x == w {
			return i
		}
	}
	return -1
}
