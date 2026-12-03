package x64table

import (
	"errors"
	"minimaxon/internal/isa"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// tablePath is the instruction table's path from the repository's root.
const tablePath = "self/backend/x64.tsv"

// failLine is the line of the row that the check or the reader is at, which a failure names; 0 names the table alone.
var failLine int

// The table's rows, read once from the repository's root, which holds go.mod, above the working directory. A row the
// reader refuses panics with its message, as internal/target does.
var (
	constants  []constant
	conditions []condition
	forms      []form
	choices    []choice
	sequences  []sequence
	// wideLegacy are the forms of the wide rows, and wideLines their lines.
	wideLegacy []string
	wideLines  []int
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
			return "", errors.New("x64table: no go.mod at or above the working directory")
		}
		dir = up
	}
}

// rowColumns are how many columns a row of each kind has.
var rowColumns = map[string]int{
	"const": 3, "cond": 3, "form": 12, "operand": 7, "twins": 1, "wide": 2, "choice": 3, "sequence": 2, "step": 4, "named": 3,
}

// readTable reads the rows of the table's text into the forms, with the twins where the twins row is, and the other rows.
func readTable(text string) {
	var base []form
	twinsAt := -1
	// owner is the form or sequence that an operand row adds to: a form at an index of base, or the last sequence.
	ownerForm, ownerSequence := -1, false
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
			constants = append(constants, constant{cols[1], number(cols[2])})
		case "cond":
			conditions = append(conditions, condition{cols[1], number(cols[2]), n + 1})
		case "form":
			base = append(base, readForm(cols, n+1))
			ownerForm, ownerSequence = len(base)-1, false
		case "operand":
			o := readOperand(cols)
			switch {
			case ownerForm >= 0 && base[ownerForm].name == cols[1]:
				base[ownerForm].operands = append(base[ownerForm].operands, o)
			case ownerSequence && sequences[len(sequences)-1].name == cols[1]:
				sequences[len(sequences)-1].operands = append(sequences[len(sequences)-1].operands, o)
			default:
				fail("%s is not the form or sequence above", cols[1])
			}
		case "twins":
			if twinsAt >= 0 {
				fail("a second twins row")
			}
			twinsAt = len(base)
			ownerForm = -1
		case "wide":
			wideLegacy = append(wideLegacy, cols[1])
			wideLines = append(wideLines, n+1)
		case "choice":
			choices = append(choices, choice{cols[1], words(cols[2]), n + 1})
		case "sequence":
			sequences = append(sequences, sequence{name: cols[1], line: n + 1})
			ownerForm, ownerSequence = -1, true
		case "step":
			if !ownerSequence || sequences[len(sequences)-1].name != cols[1] {
				fail("%s is not the sequence above", cols[1])
			}
			s := &sequences[len(sequences)-1]
			s.steps = append(s.steps, step{cols[2], words(cols[3])})
		}
	}
	if twinsAt < 0 {
		forms = base
		return
	}
	fs := slices.Clone(base[:twinsAt])
	fs = append(fs, vexTwins(fs)...)
	fs = append(fs, wideTwins(fs)...)
	forms = append(fs, base[twinsAt:]...)
}

// readForm is a form row, without its operands.
func readForm(cols []string, line int) form {
	f := form{name: cols[1], mnemonic: cols[2], prefix: hexBytes(cols[3]), opcode: hexBytes(cols[4]), line: line}
	switch m := cols[5]; {
	case m == "-":
	case m == "/r":
		f.modrm = modOperands
	case len(m) == 2 && m[0] == '/' && m[1] >= '0' && m[1] <= '9':
		f.modrm, f.digit = modDigit, int(m[1]-'0')
	default:
		fail("%s is no ModRM byte", m)
	}
	if cols[6] != "-" {
		f.vex = readVex(cols[6])
	}
	for _, w := range words(cols[7]) {
		switch w {
		case "rexW":
			f.rexW = true
		case "commutes":
			f.commutes = true
		case "merges":
			f.merges = true
		case "legacyOnly":
			f.legacyOnly = true
		case "call":
			f.call = true
		case "ret":
			f.ret = true
		default:
			fail("%s is no flag of a form", w)
		}
	}
	for _, w := range words(cols[8]) {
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
	f.fixedUses, f.fixedDefs, f.clobbers = words(cols[9]), words(cols[10]), words(cols[11])
	return f
}

// readVex is a vex cell: its pp, its map and 256 for the length of a ymm register.
func readVex(cell string) *vexSpec {
	ws := words(cell)
	if len(ws) < 2 || len(ws) > 3 || (len(ws) == 3 && ws[2] != "256") {
		fail("%s is no VEX prefix", cell)
	}
	spec := &vexSpec{long: len(ws) == 3}
	switch ws[0] {
	case "np":
		spec.pp = vexPrefixNone
	case "66":
		spec.pp = vexPrefix66
	case "F3":
		spec.pp = vexPrefixF3
	case "F2":
		spec.pp = vexPrefixF2
	default:
		fail("%s is no VEX prefix", cell)
	}
	switch ws[1] {
	case "0F":
		spec.mmmmm = vexMap0F
	case "0F38":
		spec.mmmmm = vexMap0F38
	case "0F3A":
		spec.mmmmm = vexMap0F3A
	default:
		fail("%s is no VEX prefix", cell)
	}
	return spec
}

// operandKind is a kind of an operand row: the kind, and whether it is a byte register or an xmm one.
type operandKind struct {
	word            string
	kind            kind
	byteReg, vector bool
}

var operandKinds = []operandKind{
	{"reg", kindReg, false, false}, {"byteReg", kindReg, true, false}, {"xmm", kindReg, false, true},
	{"mem", kindMem, false, false}, {"memIndex", kindMemIndex, false, false}, {"rip", kindRip, false, false},
	{"imm8", kindImm8, false, false}, {"imm32", kindImm32, false, false}, {"imm32U", kindImm32U, false, false},
	{"imm64", kindImm64, false, false}, {"rel32", kindRel32, false, false}, {"cond", kindCond, false, false},
}

// readOperand is an operand row.
func readOperand(cols []string) operand {
	o := operand{name: cols[2]}
	at := slices.IndexFunc(operandKinds, func(k operandKind) bool { return k.word == cols[3] })
	if at < 0 {
		fail("%s is no operand kind", cols[3])
	}
	o.kind, o.byteReg, o.vector = operandKinds[at].kind, operandKinds[at].byteReg, operandKinds[at].vector
	switch cols[4] {
	case "-":
		o.field = fieldNone
	case "reg":
		o.field = fieldReg
	case "rm":
		o.field = fieldRM
	case "opcode":
		o.field = fieldOpcode
	case "vvvv":
		o.field = fieldVvvv
	default:
		fail("%s is no field", cols[4])
	}
	switch cols[5] {
	case "-":
		o.access = accessNone
	case "read":
		o.access = read
	case "write":
		o.access = write
	case "readWrite":
		o.access = readWrite
	default:
		fail("%s is no access", cols[5])
	}
	if cols[6] != "-" {
		o.scale = number(cols[6])
	}
	return o
}

// words are the words of a cell, none where it is -.
func words(cell string) []string {
	if cell == "-" {
		return nil
	}
	return strings.Fields(cell)
}

// maxDigits is the most digits a number of the table has, so that none overflows a word.
const maxDigits = 15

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

// hexBytes are a cell's bytes, each two hexadecimal digits, none where it is -.
func hexBytes(cell string) []byte {
	var out []byte
	for _, w := range words(cell) {
		if len(w) != 2 || strings.IndexByte("0123456789ABCDEF", w[0]) < 0 || strings.IndexByte("0123456789ABCDEF", w[1]) < 0 {
			fail("%s is no byte", w)
		}
		out = append(out, byte(strings.IndexByte("0123456789ABCDEF", w[0])*16+strings.IndexByte("0123456789ABCDEF", w[1])))
	}
	return out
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
