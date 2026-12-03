package arm64table

import (
	"errors"
	"minimaxon/internal/isa"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// tablePath is the instruction table's path from the repository's root.
const tablePath = "self/backend/arm64.tsv"

// failLine is the line of the row that the check or the reader is at, which a failure names; 0 names the table alone.
var failLine int

// constant is a name and the value that the generated Maxon gives it, as a bit pattern where pattern says so.
type constant struct {
	name    string
	value   uint64
	pattern bool
}

// The table's rows, read once from the repository's root, which holds go.mod, above the working directory. A row the
// reader refuses panics with its message, as internal/target does.
var (
	constants  []constant
	conditions []condition
	forms      []form
)

func init() {
	root, err := repositoryRoot()
	if err != nil {
		panic(err)
	}
	text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(tablePath)))
	if err != nil {
		panic(err)
	}
	if msg := readOrRefuse(string(text)); msg != "" {
		panic(msg)
	}
	failLine = 0
}

// readOrRefuse reads the table, and is the message of a row it refuses or empty.
func readOrRefuse(text string) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			te, ok := r.(*tableError)
			if !ok {
				panic(r)
			}
			msg = te.msg
		}
	}()
	readTable(text)
	return ""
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
			return "", errors.New("arm64table: no go.mod at or above the working directory")
		}
		dir = up
	}
}

// rowColumns are how many columns a row of each kind has.
var rowColumns = map[string]int{"const": 3, "pattern": 3, "cond": 3, "form": 9, "operand": 9, "named": 3}

// readTable reads the rows of the table's text: the constants, the conditions, and the forms with their operands.
func readTable(text string) {
	for n, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		failLine = n + 1
		cols := strings.Split(line, "\t")
		want, ok := rowColumns[cols[0]]
		if !ok {
			fail("no row kind %s", cols[0])
		}
		if len(cols) != want {
			fail("a %s row has %d columns, found %d", cols[0], want, len(cols))
		}
		switch cols[0] {
		case "named":
			readNamed(cols)
		case "const":
			constants = append(constants, constant{cols[1], uint64(number(cols[2])), false})
		case "pattern":
			constants = append(constants, constant{cols[1], pattern(cols[2]), true})
		case "cond":
			conditions = append(conditions, condition{cols[1], number(cols[2]), n + 1})
		case "form":
			forms = append(forms, readForm(cols, n+1))
		case "operand":
			if len(forms) == 0 || forms[len(forms)-1].name != cols[1] {
				fail("%s is not the form above", cols[1])
			}
			f := &forms[len(forms)-1]
			f.operands = append(f.operands, readOperand(cols))
		}
	}
}

// readForm is a form row, without its operands.
func readForm(cols []string, line int) form {
	op := pattern(cols[3])
	if op > 0xFFFFFFFF {
		fail("%s is no opcode", cols[3])
	}
	f := form{name: cols[1], mnemonic: cols[2], opcode: uint32(op), line: line}
	for _, w := range words(cols[4]) {
		switch w {
		case "direct":
			f.direct = true
		case "call":
			f.call = true
		case "ret":
			f.ret = true
		default:
			fail("%s is no flag of a form", w)
		}
	}
	for _, w := range words(cols[5]) {
		switch w {
		case "setsFlags":
			f.setsFlags = true
		case "readsFlags":
			f.readsFlags = true
		case "readsMemory":
			f.readsMemory = true
		case "writesMemory":
			f.writesMemory = true
		default:
			fail("%s is no effect", w)
		}
	}
	f.fixedUses, f.fixedDefs, f.clobbers = words(cols[6]), words(cols[7]), words(cols[8])
	return f
}

// kindWords are the words of the operand kinds, in the order of kind.
var kindWords = []string{"reg", "imm", "disp", "mask", "cond", "rel", "address", "pageOffset", "word"}

// readOperand is an operand row.
func readOperand(cols []string) operand {
	o := operand{name: cols[2]}
	k := slices.Index(kindWords, cols[3])
	if k < 0 {
		fail("%s is no operand kind", cols[3])
	}
	o.kind = kind(k)
	o.at, o.bits = numberOrNone(cols[4]), numberOrNone(cols[5])
	switch cols[6] {
	case "-":
		o.access = accessNone
	case "read":
		o.access = read
	case "write":
		o.access = write
	case "readWrite":
		o.access = readWrite
	default:
		fail("%s is no access", cols[6])
	}
	for _, w := range words(cols[7]) {
		switch w {
		case "vector":
			o.vector = true
		case "stack":
			o.stack = true
		case "signed":
			o.signed = true
		case "invert":
			o.invert = true
		default:
			fail("%s is no attribute of an operand", w)
		}
	}
	o.scale = numberOrNone(cols[8])
	return o
}

// words are the words of a cell, none where it is -.
func words(cell string) []string {
	if cell == "-" {
		return nil
	}
	return strings.Fields(cell)
}

// maxDigits is the most digits a number of the table has, so that none overflows a word, and patternDigits the most a
// pattern has, its 64 bits.
const (
	maxDigits     = 15
	patternDigits = 16
)

// numberOrNone is a cell's integer, 0 where it is -.
func numberOrNone(cell string) int {
	if cell == "-" {
		return 0
	}
	return number(cell)
}

// number is a cell's integer: decimal, or hexadecimal after 0x, with an optional minus sign.
func number(cell string) int {
	digits, negative := strings.CutPrefix(cell, "-")
	base := 10
	if rest, ok := strings.CutPrefix(digits, "0x"); ok {
		digits, base = rest, 16
	}
	if digits == "" || len(digits) > maxDigits {
		fail("%s is no number", cell)
	}
	v := 0
	for _, c := range digits {
		d := strings.IndexRune("0123456789ABCDEF", c)
		if d < 0 || d >= base {
			fail("%s is no number", cell)
		}
		v = v*base + d
	}
	if negative {
		return -v
	}
	return v
}

// pattern is a cell's bit pattern: 0x and up to 16 hexadecimal digits.
func pattern(cell string) uint64 {
	digits, ok := strings.CutPrefix(cell, "0x")
	if !ok || digits == "" || len(digits) > patternDigits {
		fail("%s is no pattern", cell)
	}
	var v uint64
	for _, c := range digits {
		d := strings.IndexRune("0123456789ABCDEF", c)
		if d < 0 {
			fail("%s is no pattern", cell)
		}
		v = v<<4 | uint64(d)
	}
	return v
}

// namedRoles are the roles of the named rows, in the order of isa.Named.
var namedRoles = []string{"jump", "trap", "tableJump", "kernel", "xorGeneral", "xorVector", "xorVectorVex", "xorVectorWide", "toVector", "toGeneral"}

// named are the forms of the named rows by their roles.
var named = map[string]string{}

// readNamed reads a named row.
func readNamed(cols []string) {
	if !slices.Contains(namedRoles, cols[1]) {
		fail("%s is no role of a named form", cols[1])
	}
	if _, ok := named[cols[1]]; ok {
		fail("%s is named twice", cols[1])
	}
	named[cols[1]] = cols[2]
}

// namedForms are the forms of the named rows as isa.Named names them, a case of the form enum each, empty for a role no
// row names.
func namedForms() isa.Named {
	at := func(role string) string {
		if f := named[role]; f != "" {
			return lowerFirst(f)
		}
		return ""
	}
	return isa.Named{
		Jump: at("jump"), Trap: at("trap"), TableJump: at("tableJump"), Kernel: at("kernel"),
		XorGeneral: at("xorGeneral"), XorVector: at("xorVector"), XorVectorVex: at("xorVectorVex"), XorVectorWide: at("xorVectorWide"),
		ToVector: at("toVector"), ToGeneral: at("toGeneral"),
	}
}
