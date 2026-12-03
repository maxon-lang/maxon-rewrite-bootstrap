package arm64table

// The types of the arm64 instruction table, self/backend/arm64.tsv (read.go reads it): a form is one instruction with one
// shape of operands, whose encoding is one 32-bit word: its opcode, the bits every instance has, with each operand's field
// added. A direct form is one that only hand-written code writes, with the registers it names itself (the frame's saves
// and restores, a multiply-add of four registers): it has an encoder, and is no form of the machine IR.

import "minimaxon/internal/target"

// The fields of an instruction word that the check and the golden tests name: the bit each starts at, and how many bits
// it has. The table's operand rows give each operand's own.
const (
	wordBytes = 4
	// regBits is the width of a register's field, and zeroRegister the number that is sp where an operand names the
	// stack and the zero register everywhere else.
	regBits      = 5
	zeroRegister = 31
	imm12Bits    = 12
	// imm16At is a move-wide immediate's halfword.
	imm16At   = 5
	imm16Bits = 16
	// fpImmAt is the 8 bits of a floating-point immediate: its sign, 3 bits of its exponent and 4 of its fraction.
	fpImmAt   = 13
	fpImmBits = 8
	sixBits   = 6
	// immloAt and immhiAt are where adr and adrp keep the low two bits and the rest of their 21-bit distance.
	immloAt   = 29
	immloBits = 2
	immhiAt   = 5
	// laneShiftLimit is the most a 64-bit lane is shifted by, which ushr's field takes the shift from, and
	// lane32ShiftLimit the most a 32-bit lane is.
	laneShiftLimit   = 64
	lane32ShiftLimit = 32
)

// registers are the general registers in the order of their encoding numbers, which is the order of maxon's
// Arm64Register, and vectorRegisters the d registers, which the register allocator numbers after the general ones: a
// register's number is its index in registers, or len(registers) plus its index here. Both are the target table's.
var (
	registers       = target.Arm64.Names(target.General)
	vectorRegisters = target.Arm64.Names(target.Vector)
)

// condition is a condition of the machine IR (machineConditions, in order) and the arm64 condition code that tests it.
// After a subs or a cmp, x64's below is arm64's lo (carry clear) and its aboveEqual hs. After an fcmp, unordered sets V,
// so parity, which x64's ucomisd sets for unordered, is vs.
type condition struct {
	name string
	code int
	line int
}

// alwaysCode is the first of the codes al and nv, which test nothing and have no opposite for cset to invert to.
const alwaysCode = 0xE

// kind is what an operand is.
type kind int

const (
	kindReg kind = iota // a register in a 5-bit field
	kindImm             // an unsigned field, given as its value
	// kindDisp is a memory offset in bytes, which the field holds in units of scale, unsigned or in two's complement.
	kindDisp
	kindMask // a logical immediate, given as its value and held as N:immr:imms
	kindCond // a condition, held as its code
	// kindRel is a branch's distance in bytes from the instruction, held in words, which a label patches.
	kindRel
	// kindAddress is adr's distance in bytes or adrp's in pages, held in 21 bits split into immhi and immlo, which a
	// reference patches.
	kindAddress
	// kindPageOffset is the low 12 bits of an address in units of the access, which the reference that patches the
	// adrp before it patches too.
	kindPageOffset
	// kindWord is any word, given as its value, which no field holds: a form of one is the ladder of moves that sets its
	// register to the word (ladderForm), not one instruction word.
	kindWord
)

// access is whether an instruction reads a register operand, writes it, or both: a form whose result the machine IR
// gives a register of its own that the allocator must make the same as the operand's (a reuse).
type access int

const (
	accessNone access = iota // not a register operand
	read
	write
	readWrite
)

// operand is one operand of a form: its parameter's name, what it is, and its field.
type operand struct {
	name string
	kind kind
	at   int
	bits int
	// access is what the instruction does with a register operand.
	access access
	// vector says that the register is a d register, which the encoder is given as the general register of the same
	// encoding number and the allocator gives a value of the vector class.
	vector bool
	// stack says that the register's 31 is sp; elsewhere it is the zero register.
	stack bool
	// scale is the bytes of a unit of an offset's or a distance's field.
	scale int
	// signed says that an offset's or a distance's field is two's complement.
	signed bool
	// invert says that a condition's field holds the opposite condition, as cset's does.
	invert bool
}

// alloc is what the register allocator needs of a form beyond its operands: the registers it reads or writes that no
// operand names, which instruction selection moves values into and out of, and whether the calling convention says
// what it reads and clobbers.
type alloc struct {
	fixedUses, fixedDefs, clobbers []string
	call, ret                      bool
}

// effects are what the instruction selection asks of a form.
type effects struct {
	setsFlags, readsFlags, readsMemory, writesMemory bool
}

// form is one instruction with one shape of operands.
type form struct {
	name     string // "AddRegReg": the encoder is encodeArm64AddRegReg
	mnemonic string
	opcode   uint32
	operands []operand
	// direct says that only hand-written code writes the form, so it is no form of the machine IR.
	direct bool
	effects
	alloc
	// line is the line of the form's row.
	line int
}

// ladderName is the form of the ladder, whose encoder writes the moves of encodeArm64MovImm.
const ladderName = "MovRegWord"

// isLadder is whether a form is the ladder: its words are its moves, not an opcode with fields.
func (f form) isLadder() bool { return f.name == ladderName }
