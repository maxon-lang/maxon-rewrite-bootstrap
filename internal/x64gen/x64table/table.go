package x64table

// The instruction table of the x64 encoder: the source of truth for self/backend/x64_gen.maxon. A row is a form, one
// instruction with one shape of operands, named as maxon's X64Backend.maxon names its encoders (encodeMovRegReg,
// encodeLoadRegBaseDisp, encodePushReg). A Choice selects among forms by the value of an immediate, as the Go backend's
// AddImm and MovImm do, and a Sequence is several forms in a row that the backend always emits together.

import "minimaxon/internal/targetgen/target"

// Encoding constants that the generated helpers and the reference encoder of the test both read.
const (
	rexBase     = 0x40
	rexWide     = 0x08
	rexReg      = 0x04
	rexRm       = 0x01
	rexIndex    = 0x02
	modRegister = 0xC0
	modDisp8    = 0x40
	modDisp32   = 0x80
	ripRelative = 5
	sibRsp      = 0x24
	// sibFollows is the r/m field that says a SIB byte follows the ModRM byte; sibScaleField and sibIndexField are what
	// the SIB byte's scale and index fields are multiplied by.
	sibFollows    = 4
	sibScaleField = 64
	sibIndexField = 8
	// wordScale, dwordScale and byteScale are the scales of an index of words, of doublewords and of bytes.
	wordScale      = 8
	dwordScale     = 4
	byteScale      = 1
	rspLowBits     = 4
	rbpLowBits     = 5
	regFieldScale  = 8
	lowRegisters   = 8
	byteRegisters  = 4
	conditionCodes = 16
	imm8Min        = -128
	imm8Max        = 127
	imm32Min       = -1 << 31
	imm32Max       = 1<<31 - 1
	imm32UMax      = 1<<32 - 1
	byteValues     = 256
	imm32Values    = 1 << 32
	imm32Bytes     = 4
	imm64Bytes     = 8
	rel32Bytes     = 4
	opcodeHigh     = 0x0F
	// operandSizePrefix makes an instruction's operand 16 bits wide, and is the mandatory prefix of the packed-double
	// forms of SSE2 (movq, ucomisd, roundsd).
	operandSizePrefix = 0x66
	// scalarDoublePrefix is the mandatory prefix of the scalar-double forms of SSE2 (addsd, cvtsi2sd).
	scalarDoublePrefix = 0xF2
	// lockPrefix makes the read, change and write of a memory operand one indivisible step, and a full fence.
	lockPrefix = 0xF0
	// gsSegmentPrefix addresses memory from the base of gs, which on Windows x64 is the running thread's TEB, and
	// fsSegmentPrefix from the base of fs, which on Linux x64 is the thread pointer that arch_prctl and clone set.
	gsSegmentPrefix = 0x65
	fsSegmentPrefix = 0x64
	// repPrefix is also the mandatory prefix of pause, which is a rep nop, and of tzcnt, which is a rep bsf.
	repPrefix = 0xF3
	// nopOpcode is the second byte of the multi-byte nop, 0F 1F /0, and oneByteNop the nop of one byte.
	nopOpcode  = 0x1F
	oneByteNop = 0x90
	// int3Opcode is the one-byte trap.
	int3Opcode = 0xCC
	// The VEX prefix: its two forms' first bytes, and the bits of the bytes after. R, X, B and vvvv are written
	// inverted, so a bit that is set says that the register is below r8, and a vvvv field of 1111 is the one that names
	// no register. vexMap0F is the map of the plain 0F escape, which the two-byte form stands for; the other two are the
	// escapes 0F 38 and 0F 3A.
	vexTwoByte    = 0xC5
	vexThreeByte  = 0xC4
	vexRegBit     = 0x80
	vexIndexBit   = 0x40
	vexRmBit      = 0x20
	vexWideBit    = 0x80
	vexLengthBit  = 0x04
	vexVvvvScale  = 8
	vexVvvvMask   = 15
	vexMap0F      = 1
	vexMap0F38    = 2
	vexMap0F3A    = 3
	vexPrefixNone = 0
	vexPrefix66   = 1
	vexPrefixF3   = 2
	vexPrefixF2   = 3
)

// constant is a name and the value that the generated Maxon gives it.
type constant struct {
	name  string
	value int
}

var constants = []constant{
	{"rexBase", rexBase},
	{"rexWide", rexWide},
	{"rexReg", rexReg},
	{"rexRm", rexRm},
	{"rexIndex", rexIndex},
	{"modRegister", modRegister},
	{"modDisp8", modDisp8},
	{"modDisp32", modDisp32},
	{"ripRelative", ripRelative},
	{"sibRsp", sibRsp},
	{"sibFollows", sibFollows},
	{"sibScaleField", sibScaleField},
	{"sibIndexField", sibIndexField},
	{"rspLowBits", rspLowBits},
	{"rbpLowBits", rbpLowBits},
	{"regFieldScale", regFieldScale},
	{"lowRegisters", lowRegisters},
	{"byteRegisters", byteRegisters},
	{"conditionCodes", conditionCodes},
	{"imm8Min", imm8Min},
	{"imm8Max", imm8Max},
	{"imm32Min", imm32Min},
	{"imm32Max", imm32Max},
	{"imm32UMax", imm32UMax},
	{"byteValues", byteValues},
	{"imm32Values", imm32Values},
	{"imm32Bytes", imm32Bytes},
	{"imm64Bytes", imm64Bytes},
	{"rel32Bytes", rel32Bytes},
	{"vexTwoByte", vexTwoByte},
	{"vexThreeByte", vexThreeByte},
	{"vexRegBit", vexRegBit},
	{"vexIndexBit", vexIndexBit},
	{"vexRmBit", vexRmBit},
	{"vexWideBit", vexWideBit},
	{"vexLengthBit", vexLengthBit},
	{"vexVvvvScale", vexVvvvScale},
	{"vexVvvvMask", vexVvvvMask},
	{"vexMap0F", vexMap0F},
}

// registers are the general registers in the order of their encoding numbers, which is the order of maxon's X64Register,
// and vectorRegisters the xmm registers, which the register allocator numbers after the general ones: a register's
// number is its index in registers, or len(registers) plus its index here. Both are the target table's.
var (
	registers       = target.X64.Names(target.General)
	vectorRegisters = target.X64.Names(target.Vector)
)

// condition is a condition code and the number that is added to the opcode of jcc and setcc: the machine IR's conditions
// (isa.Conditions), in order, whose names are maxon's X64CondCode.
type condition struct {
	name string
	code int
}

var conditions = []condition{
	{"overflow", 0x0},
	{"noOverflow", 0x1},
	{"below", 0x2},
	{"aboveEqual", 0x3},
	{"equal", 0x4},
	{"notEqual", 0x5},
	{"belowEqual", 0x6},
	{"above", 0x7},
	{"sign", 0x8},
	{"noSign", 0x9},
	{"parity", 0xA},
	{"noParity", 0xB},
	{"less", 0xC},
	{"greaterEqual", 0xD},
	{"lessEqual", 0xE},
	{"greater", 0xF},
}

// kind is what an operand is.
type kind int

const (
	kindReg      kind = iota // a general register
	kindMem                  // [base + disp], the displacement as short as it can be
	kindMemIndex             // [base + index*scale + disp], through a SIB byte, the displacement as short as it can be
	kindRip                  // [rip + disp32], whose displacement a fixup patches
	kindImm8                 // a signed byte
	kindImm32                // a signed doubleword
	kindImm32U               // an unsigned doubleword
	kindImm64                // a quadword
	kindRel32                // a signed doubleword relative to the end of the instruction
	kindCond                 // a condition code, added to the last opcode byte
)

// field is where an operand's bits go.
type field int

const (
	fieldNone   field = iota // after the opcode and the ModRM bytes, as an immediate or a displacement
	fieldReg                 // the reg field of the ModRM byte
	fieldRM                  // the r/m field of the ModRM byte, and its SIB and displacement for a memory operand
	fieldOpcode              // the low three bits of the last opcode byte, with REX.B for r8 and up
	fieldVvvv                // the vvvv field of a VEX prefix: the register that a three-operand form reads beside its r/m operand
)

// operand is one operand of a form. A register's name is its parameter in Maxon; a memory operand has the parameters
// base and disp, an indexed one base, index and disp, and every other kind a parameter named after it.
type operand struct {
	name  string
	kind  kind
	field field
	// byteReg says that the register is used as 8-bit register, where the numbers 4 to 7 are spl to dil only under a REX
	// prefix, which is then written even if it holds no bit.
	byteReg bool
	// vector says that the register is an xmm register, which the encoder is given as the general register of the same
	// encoding number and the allocator gives a value of the xmm class.
	vector bool
	// access is what the instruction does with a register operand; the base and the index of a memory operand are always
	// read.
	access access
	// scale is what an indexed memory operand multiplies its index by: 1, 2, 4 or 8.
	scale int
}

// access is whether an instruction reads a register operand, writes it, or both: a two-address form, whose result the
// machine IR gives a register of its own that the allocator must make the same as the operand's (a reuse).
type access int

const (
	accessNone access = iota // not a register operand
	read
	write
	readWrite
)

// alloc is what the register allocator needs of a form beyond its operands: the registers it reads or writes that no
// operand names, which instruction selection moves values into and out of, and whether the calling convention says
// what it reads and clobbers.
type alloc struct {
	// fixedUses are registers the form reads, fixedDefs registers it writes a result to, and clobbers registers it
	// leaves holding nothing.
	fixedUses, fixedDefs, clobbers []string
	// call clobbers what the calling convention of the call does not keep; ret reads the convention's result registers.
	call, ret bool
	// commutes says that a two-address form gives the same result with its two uses swapped, so the allocator may
	// reuse the second one's register when only that one dies.
	commutes bool
}

// modrm says what a form's ModRM byte is.
type modrm int

const (
	modNone     modrm = iota // there is none
	modOperands              // the operands fill the reg and r/m fields
	modDigit                 // the reg field is the form's /digit, an extension of the opcode
)

// effects are what the instruction selection asks of a form.
type effects struct {
	setsFlags, readsFlags, readsMemory, writesMemory bool
}

// vexSpec is what a VEX prefix says of a form beyond its operands: the implied mandatory prefix (pp), the implied escape
// bytes (mmmmm: the map), and the vector length (L; 0 for a scalar or a general register).
type vexSpec struct {
	pp, mmmmm int
	long      bool
	// mergesDest says that the form writes the low lane of its destination and takes the lanes above it from its vvvv register,
	// where a legacy form leaves them as the destination held them: the form has no vvvv operand, and the register that its
	// vvvv field names is the destination's.
	mergesDest bool
}

// form is one instruction with one shape of operands.
type form struct {
	name     string // "MovRegReg": the encoder is encodeMovRegReg
	mnemonic string
	operands []operand
	// prefix are mandatory prefix bytes, which come before REX. A VEX form has none: its prefix holds what they imply.
	prefix []byte
	// rexW is REX.W, or the W bit of a VEX prefix.
	rexW bool
	// vex, where set, makes the form's prefix a VEX prefix: it takes the place of the mandatory prefix, REX and the escape
	// bytes of the opcode.
	vex *vexSpec
	// opcode includes the 0F escape. With an operand in fieldOpcode or of kindCond the last byte is the base that the
	// operand is added to. A VEX form's is its last byte alone: the map is the prefix's.
	opcode []byte
	modrm  modrm
	digit  int
	// merges says that a legacy xmm form writes only the low lane of its destination, which keeps the lanes above it; its VEX
	// twin takes them from the destination's own register (vexSpec.mergesDest).
	merges bool
	// legacyOnly says that an xmm form has no VEX encoding, so it has no twin (the SHA extensions).
	legacyOnly bool
	effects
	alloc
}

// choice is a form picked by the value of an immediate.
type choice struct {
	name         string
	alternatives []string // form names, the first whose immediate holds the value wins
}

// step is one form of a sequence and where each of its operands comes from: a parameter of the sequence, or a register.
type step struct {
	form string
	args []string
}

type sequence struct {
	name     string
	operands []operand
	steps    []step
}

func reg(name string, f field, a access) operand {
	return operand{name: name, kind: kindReg, field: f, access: a}
}

func byteReg(name string, f field, a access) operand {
	return operand{name: name, kind: kindReg, field: f, byteReg: true, access: a}
}

func xmm(name string, f field, a access) operand {
	return operand{name: name, kind: kindReg, field: f, vector: true, access: a}
}

func mem() operand { return operand{name: "base", kind: kindMem, field: fieldRM} }

// memIndex is [base + index*scale + disp]: an element of a buffer, at an index the scale makes a byte offset.
func memIndex(scale int) operand {
	return operand{name: "base", kind: kindMemIndex, field: fieldRM, scale: scale}
}

func rip() operand { return operand{name: "disp", kind: kindRip, field: fieldRM} }

func imm8() operand { return operand{name: "imm", kind: kindImm8} }

func imm32() operand { return operand{name: "imm", kind: kindImm32} }

func imm32U() operand { return operand{name: "imm", kind: kindImm32U} }

func imm64() operand { return operand{name: "imm", kind: kindImm64} }

func rel32() operand { return operand{name: "rel", kind: kindRel32} }

func cond() operand { return operand{name: "cond", kind: kindCond, field: fieldNone} }

var (
	// divides reads the dividend from rdx:rax and writes the quotient to rax and the remainder to rdx.
	divides = alloc{fixedUses: []string{"rax", "rdx"}, fixedDefs: []string{"rax", "rdx"}}
	// widens multiplies rax by its operand into the 128 bits of rdx:rax.
	widens = alloc{fixedUses: []string{"rax"}, fixedDefs: []string{"rax", "rdx"}}
	// stringScan walks rsi and rdi for rcx bytes, and leaves the three past where it stopped.
	stringScan = alloc{fixedUses: []string{"rsi", "rdi", "rcx"}, clobbers: []string{"rsi", "rdi", "rcx"}}
	flags      = effects{setsFlags: true}
	noEffects  = effects{}
	reads      = effects{readsMemory: true}
	writes     = effects{writesMemory: true}
	readsFlag  = effects{readsFlags: true}
	carries    = effects{setsFlags: true, readsFlags: true}
)

// aluRegReg are the instructions of the shape op r/m64, r64: the destination is the r/m operand.
func aluRegReg(name, mnemonic string, opcode byte, left, right string, leftAccess access, e effects) form {
	return form{
		name: name, mnemonic: mnemonic, operands: []operand{reg(left, fieldRM, leftAccess), reg(right, fieldReg, read)},
		rexW: true, opcode: []byte{opcode}, modrm: modOperands, effects: e,
	}
}

// commutative marks a two-address form whose uses may be swapped.
func commutative(f form) form {
	f.commutes = true
	return f
}

// group1 are add, and, sub and cmp with an immediate: one opcode for a byte and one for a doubleword, and a /digit.
func group1(mnemonic string, digit int, a access) []form {
	return []form{
		{
			name: capitalize(mnemonic) + "RegImm8", mnemonic: mnemonic, operands: []operand{reg("dest", fieldRM, a), imm8()},
			rexW: true, opcode: []byte{0x83}, modrm: modDigit, digit: digit, effects: flags,
		},
		{
			name: capitalize(mnemonic) + "RegImm32", mnemonic: mnemonic, operands: []operand{reg("dest", fieldRM, a), imm32()},
			rexW: true, opcode: []byte{0x81}, modrm: modDigit, digit: digit, effects: flags,
		},
	}
}

// groupF7 are the instructions of one operand with opcode F7: not, neg, mul, div and idiv.
func groupF7(name, mnemonic string, digit int, a access, e effects, al alloc) form {
	return form{
		name: name, mnemonic: mnemonic, operands: []operand{reg("reg", fieldRM, a)},
		rexW: true, opcode: []byte{0xF7}, modrm: modDigit, digit: digit, effects: e, alloc: al,
	}
}

// shiftCl are the shifts by cl.
func shiftCl(name, mnemonic string, digit int) form {
	return form{
		name: name, mnemonic: mnemonic, operands: []operand{reg("reg", fieldRM, readWrite)},
		rexW: true, opcode: []byte{0xD3}, modrm: modDigit, digit: digit, effects: flags,
		fixedUses: []string{"rcx"},
	}
}

// ripReg are the instructions that move between a register and [rip + disp32].
func ripReg(name, mnemonic string, opcode byte, regIsFirst bool, e effects) form {
	ops := []operand{reg("dest", fieldReg, write), rip()}
	if !regIsFirst {
		ops = []operand{rip(), reg("src", fieldReg, read)}
	}
	return form{name: name, mnemonic: mnemonic, operands: ops, rexW: true, opcode: []byte{opcode}, modrm: modOperands, effects: e}
}

var forms = buildForms()

func buildForms() []form {
	var fs []form
	fs = append(fs,
		aluRegReg("MovRegReg", "mov", 0x89, "dest", "src", write, noEffects),
		commutative(aluRegReg("AddRegReg", "add", 0x01, "dest", "src", readWrite, flags)),
		aluRegReg("SubRegReg", "sub", 0x29, "dest", "src", readWrite, flags),
		// adc and sbb add or subtract the carry flag as well: a word of a sum or a difference of several words.
		commutative(aluRegReg("AdcRegReg", "adc", 0x11, "dest", "src", readWrite, carries)),
		aluRegReg("SbbRegReg", "sbb", 0x19, "dest", "src", readWrite, carries),

		commutative(aluRegReg("AndRegReg", "and", 0x21, "dest", "src", readWrite, flags)),
		commutative(aluRegReg("OrRegReg", "or", 0x09, "dest", "src", readWrite, flags)),
		commutative(aluRegReg("XorRegReg", "xor", 0x31, "dest", "src", readWrite, flags)),
		aluRegReg("CmpRegReg", "cmp", 0x39, "left", "right", read, flags),
		aluRegReg("TestRegReg", "test", 0x85, "left", "right", read, flags),
		commutative(form{
			name: "ImulRegReg", mnemonic: "imul", operands: []operand{reg("dest", fieldReg, readWrite), reg("src", fieldRM, read)},
			rexW: true, opcode: []byte{opcodeHigh, 0xAF}, modrm: modOperands, effects: flags,
		}),
		// tzcnt is BMI1's: a processor without it runs the encoding as bsf, which gives the same count of every word but 0.
		form{
			name: "BswapReg", mnemonic: "bswap", operands: []operand{reg("dest", fieldOpcode, readWrite)},
			rexW: true, opcode: []byte{opcodeHigh, 0xC8}, effects: noEffects,
		},
		// bswap of the low 32 bits, which clears the upper half: the bytes of a word that a 32-bit load read, in the other order.
		form{
			name: "Bswap32Reg", mnemonic: "bswap", operands: []operand{reg("dest", fieldOpcode, readWrite)},
			opcode: []byte{opcodeHigh, 0xC8}, effects: noEffects,
		},
		form{
			name: "TzcntRegReg", mnemonic: "tzcnt", operands: []operand{reg("dest", fieldReg, write), reg("src", fieldRM, read)},
			prefix: []byte{repPrefix}, rexW: true, opcode: []byte{opcodeHigh, 0xBC}, modrm: modOperands, effects: flags,
		},
		// cmovcc moves its source into its destination where the condition holds, and leaves the destination else: the
		// length of a String, which its word holds one of two ways, is chosen with no branch.
		form{
			name: "CmovccRegReg", mnemonic: "cmovcc", operands: []operand{cond(), reg("dest", fieldReg, readWrite), reg("src", fieldRM, read)},
			rexW: true, opcode: []byte{opcodeHigh, 0x40}, modrm: modOperands, effects: readsFlag,
		},
		form{
			name: "LoadRegBaseDisp", mnemonic: "mov", operands: []operand{reg("dest", fieldReg, write), mem()},
			rexW: true, opcode: []byte{0x8B}, modrm: modOperands, effects: reads,
		},
		form{
			name: "StoreBaseDispReg", mnemonic: "mov", operands: []operand{mem(), reg("src", fieldReg, read)},
			rexW: true, opcode: []byte{0x89}, modrm: modOperands, effects: writes,
		},
		form{
			name: "LeaRegBaseDisp", mnemonic: "lea", operands: []operand{reg("dest", fieldReg, write), mem()},
			rexW: true, opcode: []byte{0x8D}, modrm: modOperands, effects: noEffects,
		},
		form{
			name: "MovzxRegByteBaseDisp", mnemonic: "movzx", operands: []operand{reg("dest", fieldReg, write), mem()},
			rexW: true, opcode: []byte{opcodeHigh, 0xB6}, modrm: modOperands, effects: reads,
		},
		form{
			name: "StoreBaseDispReg8", mnemonic: "mov", operands: []operand{mem(), byteReg("src", fieldReg, read)},
			opcode: []byte{0x88}, modrm: modOperands, effects: writes,
		},
		// The indexed forms read and write an element of a buffer: a word at index*8, or a byte at index.
		form{
			name: "LoadRegBaseIndex8Disp", mnemonic: "mov", operands: []operand{reg("dest", fieldReg, write), memIndex(wordScale)},
			rexW: true, opcode: []byte{0x8B}, modrm: modOperands, effects: reads,
		},
		form{
			name: "StoreBaseIndex8DispReg", mnemonic: "mov", operands: []operand{memIndex(wordScale), reg("src", fieldReg, read)},
			rexW: true, opcode: []byte{0x89}, modrm: modOperands, effects: writes,
		},
		form{
			name: "LeaRegBaseIndex8Disp", mnemonic: "lea", operands: []operand{reg("dest", fieldReg, write), memIndex(wordScale)},
			rexW: true, opcode: []byte{0x8D}, modrm: modOperands, effects: noEffects,
		},
		// The address of a byte of a buffer, base plus index, which a place of a byte-sized type lent by address is.
		form{
			name: "LeaRegBaseIndex1Disp", mnemonic: "lea", operands: []operand{reg("dest", fieldReg, write), memIndex(byteScale)},
			rexW: true, opcode: []byte{0x8D}, modrm: modOperands, effects: noEffects,
		},
		// A word at a byte offset, base plus index, which an address the runtime adds up is.
		form{
			name: "LoadRegBaseIndex1Disp", mnemonic: "mov", operands: []operand{reg("dest", fieldReg, write), memIndex(byteScale)},
			rexW: true, opcode: []byte{0x8B}, modrm: modOperands, effects: reads,
		},
		form{
			name: "StoreBaseIndex1DispReg", mnemonic: "mov", operands: []operand{memIndex(byteScale), reg("src", fieldReg, read)},
			rexW: true, opcode: []byte{0x89}, modrm: modOperands, effects: writes,
		},
		form{
			name: "MovzxRegByteBaseIndex1Disp", mnemonic: "movzx", operands: []operand{reg("dest", fieldReg, write), memIndex(byteScale)},
			rexW: true, opcode: []byte{opcodeHigh, 0xB6}, modrm: modOperands, effects: reads,
		},
		form{
			name: "StoreBaseIndex1DispReg8", mnemonic: "mov", operands: []operand{memIndex(byteScale), byteReg("src", fieldReg, read)},
			opcode: []byte{0x88}, modrm: modOperands, effects: writes,
		},
		form{
			name: "MovzxRegWordBaseDisp", mnemonic: "movzx", operands: []operand{reg("dest", fieldReg, write), mem()},
			rexW: true, opcode: []byte{opcodeHigh, 0xB7}, modrm: modOperands, effects: reads,
		},
		// A 32-bit move clears the upper half of its destination: the mask of a word's low 32 bits in one instruction.
		form{
			name: "MovReg32Reg", mnemonic: "mov", operands: []operand{reg("dest", fieldRM, write), reg("src", fieldReg, read)},
			opcode: []byte{0x89}, modrm: modOperands, effects: noEffects,
		},
		// A 32-bit load clears the upper half of its register, which is the zero extension a raw load gives.
		form{
			name: "LoadReg32BaseDisp", mnemonic: "mov", operands: []operand{reg("dest", fieldReg, write), mem()},
			opcode: []byte{0x8B}, modrm: modOperands, effects: reads,
		},
		form{
			name: "StoreBaseDispReg16", mnemonic: "mov", operands: []operand{mem(), reg("src", fieldReg, read)},
			prefix: []byte{operandSizePrefix}, opcode: []byte{0x89}, modrm: modOperands, effects: writes,
		},
		form{
			name: "StoreBaseDispReg32", mnemonic: "mov", operands: []operand{mem(), reg("src", fieldReg, read)},
			opcode: []byte{0x89}, modrm: modOperands, effects: writes,
		},
		form{
			name: "StoreBaseDispImm8", mnemonic: "mov", operands: []operand{mem(), imm8()},
			opcode: []byte{0xC6}, modrm: modDigit, digit: 0, effects: writes,
		},
		// The doubleword is sign-extended to the word it stores.
		form{
			name: "StoreBaseDispImm32", mnemonic: "mov", operands: []operand{mem(), imm32()},
			rexW: true, opcode: []byte{0xC7}, modrm: modDigit, digit: 0, effects: writes,
		},
		form{
			name: "MovzxRegReg8", mnemonic: "movzx", operands: []operand{reg("dest", fieldReg, write), byteReg("src", fieldRM, read)},
			rexW: true, opcode: []byte{opcodeHigh, 0xB6}, modrm: modOperands, effects: noEffects,
		},
		form{
			name: "SetccReg", mnemonic: "setcc", operands: []operand{cond(), byteReg("dest", fieldRM, write)},
			opcode: []byte{opcodeHigh, 0x90}, modrm: modDigit, digit: 0, effects: readsFlag,
		},
		form{
			name: "MovRegImm32", mnemonic: "mov", operands: []operand{reg("dest", fieldOpcode, write), imm32U()},
			opcode: []byte{0xB8}, effects: noEffects,
		},
		form{
			name: "MovRegImm32Signed", mnemonic: "mov", operands: []operand{reg("dest", fieldRM, write), imm32()},
			rexW: true, opcode: []byte{0xC7}, modrm: modDigit, digit: 0, effects: noEffects,
		},
		form{
			name: "MovRegImm64", mnemonic: "mov", operands: []operand{reg("dest", fieldOpcode, write), imm64()},
			rexW: true, opcode: []byte{0xB8}, effects: noEffects,
		},
	)
	for _, g := range []struct {
		mnemonic string
		digit    int
		access   access
	}{{"add", 0, readWrite}, {"and", 4, readWrite}, {"sub", 5, readWrite}, {"cmp", 7, read}, {"or", 1, readWrite}, {"xor", 6, readWrite}} {
		fs = append(fs, group1(g.mnemonic, g.digit, g.access)...)
	}
	fs = append(fs,
		// imul with an immediate writes the product into a register of its own, which need not be the one it reads.
		form{
			name: "ImulRegRegImm8", mnemonic: "imul", operands: []operand{reg("dest", fieldReg, write), reg("src", fieldRM, read), imm8()},
			rexW: true, opcode: []byte{0x6B}, modrm: modOperands, effects: flags,
		},
		form{
			name: "ImulRegRegImm32", mnemonic: "imul", operands: []operand{reg("dest", fieldReg, write), reg("src", fieldRM, read), imm32()},
			rexW: true, opcode: []byte{0x69}, modrm: modOperands, effects: flags,
		},
		// The shifts by a count below the word's bits, which no branch need guard.
		form{
			name: "ShlRegImm8", mnemonic: "shl", operands: []operand{reg("reg", fieldRM, readWrite), imm8()},
			rexW: true, opcode: []byte{0xC1}, modrm: modDigit, digit: 4, effects: flags,
		},
		form{
			name: "ShrRegImm8", mnemonic: "shr", operands: []operand{reg("reg", fieldRM, readWrite), imm8()},
			rexW: true, opcode: []byte{0xC1}, modrm: modDigit, digit: 5, effects: flags,
		},
		// A rotation left by a count below the bits it turns; of 32 bits, it clears the upper half of the register.
		form{
			name: "RolRegImm8", mnemonic: "rol", operands: []operand{reg("reg", fieldRM, readWrite), imm8()},
			rexW: true, opcode: []byte{0xC1}, modrm: modDigit, digit: 0, effects: flags,
		},
		form{
			name: "Rol32RegImm8", mnemonic: "rol", operands: []operand{reg("reg", fieldRM, readWrite), imm8()},
			opcode: []byte{0xC1}, modrm: modDigit, digit: 0, effects: flags,
		},
		// A rotation of the low 16 bits by 8 swaps their two bytes and leaves the bits above them as they were, which are 0
		// in the word of a 16-bit pattern: byteSwapped of one.
		form{
			name: "Rol16RegImm8", mnemonic: "rol", operands: []operand{reg("reg", fieldRM, readWrite), imm8()},
			prefix: []byte{operandSizePrefix}, opcode: []byte{0xC1}, modrm: modDigit, digit: 0, effects: flags,
		},
		// A 32-bit add clears the upper half of its destination: the low 32 bits of a sum, whose high bits no operand's
		// reach.
		commutative(form{
			name: "Add32RegReg", mnemonic: "add", operands: []operand{reg("dest", fieldRM, readWrite), reg("src", fieldReg, read)},
			opcode: []byte{0x01}, modrm: modOperands, effects: flags,
		}),
		// A comparison of a register with a word in memory, which need not be loaded into a register first.
		form{
			name: "CmpRegBaseDisp", mnemonic: "cmp", operands: []operand{reg("left", fieldReg, read), mem()},
			rexW: true, opcode: []byte{0x3B}, modrm: modOperands, setsFlags: true, readsMemory: true,
		},
		// The 32-bit exclusive or of a register with itself clears the whole register in two or three bytes; the encoder
		// writes it for a constant 0 where the flags it writes are dead.
		form{
			name: "XorReg32Reg32", mnemonic: "xor", operands: []operand{reg("dest", fieldRM, readWrite), reg("src", fieldReg, read)},
			opcode: []byte{0x31}, modrm: modOperands, effects: flags,
		},
		// leave drops a frame: it sets rsp to rbp and pops rbp.
		form{name: "Leave", mnemonic: "leave", opcode: []byte{0xC9}, effects: reads},
	)
	fs = append(fs,
		groupF7("NotReg", "not", 2, readWrite, noEffects, alloc{}),
		groupF7("NegReg", "neg", 3, readWrite, flags, alloc{}),
		groupF7("MulReg", "mul", 4, read, flags, widens),
		groupF7("ImulReg", "imul", 5, read, flags, widens),
		groupF7("DivReg", "div", 6, read, flags, divides),
		groupF7("IdivReg", "idiv", 7, read, flags, divides),
		form{
			name: "Cqo", mnemonic: "cqo", rexW: true, opcode: []byte{0x99}, effects: noEffects,
			fixedUses: []string{"rax"}, fixedDefs: []string{"rdx"},
		},
		shiftCl("ShlRegCl", "shl", 4),
		shiftCl("ShrRegCl", "shr", 5),
		shiftCl("SarRegCl", "sar", 7),
		form{
			name: "SarRegImm8", mnemonic: "sar", operands: []operand{reg("reg", fieldRM, readWrite), imm8()},
			rexW: true, opcode: []byte{0xC1}, modrm: modDigit, digit: 7, effects: flags,
		},
		form{name: "PushReg", mnemonic: "push", operands: []operand{reg("reg", fieldOpcode, read)}, opcode: []byte{0x50}, effects: writes},
		// The doubleword is sign-extended to the word it pushes.
		form{name: "PushImm32", mnemonic: "push", operands: []operand{imm32()}, opcode: []byte{0x68}, effects: writes},
		form{name: "PopReg", mnemonic: "pop", operands: []operand{reg("reg", fieldOpcode, write)}, opcode: []byte{0x58}, effects: reads},
		form{name: "Ret", mnemonic: "ret", opcode: []byte{0xC3}, effects: reads, ret: true},
		form{name: "Ud2", mnemonic: "ud2", opcode: []byte{opcodeHigh, 0x0B}, effects: noEffects},
		form{
			name: "RepMovsb", mnemonic: "rep movsb", prefix: []byte{0xF3}, opcode: []byte{0xA4},
			readsMemory: true, writesMemory: true, alloc: stringScan,
		},
		form{
			name: "RepStosq", mnemonic: "rep stosq", prefix: []byte{0xF3}, rexW: true, opcode: []byte{0xAB}, effects: writes,
			fixedUses: []string{"rdi", "rcx", "rax"}, clobbers: []string{"rdi", "rcx"},
		},
		form{
			name: "RepeCmpsb", mnemonic: "repe cmpsb", prefix: []byte{0xF3}, opcode: []byte{0xA6},
			setsFlags: true, readsMemory: true, alloc: stringScan,
		},
		ripReg("LeaRegRip", "lea", 0x8D, true, noEffects),
		ripReg("LoadRegRip", "mov", 0x8B, true, reads),
		ripReg("StoreRipReg", "mov", 0x89, false, writes),
		form{
			name: "CallRip", mnemonic: "call", operands: []operand{rip()},
			opcode: []byte{0xFF}, modrm: modDigit, digit: 2, readsMemory: true, writesMemory: true,
			call: true,
		},
		form{
			name: "CallReg", mnemonic: "call", operands: []operand{reg("reg", fieldRM, read)},
			opcode: []byte{0xFF}, modrm: modDigit, digit: 2, readsMemory: true, writesMemory: true,
			call: true,
		},
		// The atomic forms and the thread's context, which the runtime's scheduler is written on (README, "The runtime").
		form{
			name: "LockXaddBaseDispReg", mnemonic: "lock xadd", operands: []operand{mem(), reg("src", fieldReg, readWrite)},
			prefix: []byte{lockPrefix}, rexW: true, opcode: []byte{opcodeHigh, 0xC1}, modrm: modOperands,
			setsFlags: true, readsMemory: true, writesMemory: true,
		},
		// xchg with a memory operand is locked whether or not it has the prefix.
		form{
			name: "XchgBaseDispReg", mnemonic: "xchg", operands: []operand{mem(), reg("src", fieldReg, readWrite)},
			rexW: true, opcode: []byte{0x87}, modrm: modOperands, readsMemory: true, writesMemory: true,
		},
		form{
			name: "LockCmpxchgBaseDispReg", mnemonic: "lock cmpxchg", operands: []operand{mem(), reg("src", fieldReg, read)},
			prefix: []byte{lockPrefix}, rexW: true, opcode: []byte{opcodeHigh, 0xB1}, modrm: modOperands,
			setsFlags: true, readsMemory: true, writesMemory: true,
			fixedUses: []string{"rax"}, fixedDefs: []string{"rax"},
		},
		form{name: "Pause", mnemonic: "pause", prefix: []byte{repPrefix}, opcode: []byte{oneByteNop}, effects: noEffects},
		form{
			name: "LoadRegGsBaseDisp", mnemonic: "mov", operands: []operand{reg("dest", fieldReg, write), mem()},
			prefix: []byte{gsSegmentPrefix}, rexW: true, opcode: []byte{0x8B}, modrm: modOperands, effects: reads,
		},
		form{
			name: "LoadRegFsBaseDisp", mnemonic: "mov", operands: []operand{reg("dest", fieldReg, write), mem()},
			prefix: []byte{fsSegmentPrefix}, rexW: true, opcode: []byte{0x8B}, modrm: modOperands, effects: reads,
		},
		// The stub's switch between stacks moves the TEB's bounds of the running stack with it, and the code a stopped
		// green thread is made to return into keeps the flags: forms that only the entry stub writes.
		form{
			name: "StoreGsBaseDispReg", mnemonic: "mov", operands: []operand{mem(), reg("src", fieldReg, read)},
			prefix: []byte{gsSegmentPrefix}, rexW: true, opcode: []byte{0x89}, modrm: modOperands, effects: writes,
		},
		form{name: "Pushfq", mnemonic: "pushfq", opcode: []byte{0x9C}, readsFlags: true, writesMemory: true},
		form{name: "Popfq", mnemonic: "popfq", opcode: []byte{0x9D}, setsFlags: true, readsMemory: true},
		// A system call is a call of the system call convention, which says what it reads and clobbers: rcx and r11,
		// which the instruction itself overwrites, among them.
		form{
			name: "Syscall", mnemonic: "syscall", opcode: []byte{opcodeHigh, 0x05}, readsMemory: true, writesMemory: true,
			call: true,
		},
		form{name: "JmpRel32", mnemonic: "jmp", operands: []operand{rel32()}, opcode: []byte{0xE9}, effects: noEffects},
		// The indexed jump: through a register, which ends the block whose edges the TableEntry forms before it name. A
		// TableEntry is a successor, which the encoder writes as a doubleword of the table after the jump and not as an
		// instruction.
		form{
			name: "JmpReg", mnemonic: "jmp", operands: []operand{reg("reg", fieldRM, read)},
			opcode: []byte{0xFF}, modrm: modDigit, digit: 4, effects: noEffects,
		},
		form{name: "TableEntry", mnemonic: ".long", operands: []operand{rel32()}, opcode: []byte{int3Opcode}, effects: noEffects},
		// A signed doubleword of a table of them, base plus index times 4, which the jump adds to the table's address.
		form{
			name: "MovsxdRegBaseIndex4Disp", mnemonic: "movsxd", operands: []operand{reg("dest", fieldReg, write), memIndex(dwordScale)},
			rexW: true, opcode: []byte{0x63}, modrm: modOperands, effects: reads,
		},
		form{name: "CallRel32", mnemonic: "call", operands: []operand{rel32()}, opcode: []byte{0xE8}, effects: writes, call: true},
		form{
			name: "JccRel32", mnemonic: "jcc", operands: []operand{cond(), rel32()},
			opcode: []byte{opcodeHigh, 0x80}, effects: readsFlag,
		},
	)
	fs = append(append(fs, sseForms()...), vexForms()...)
	fs = append(fs, vexTwins(fs)...)
	return append(append(fs, wideTwins(fs)...), fillForms()...)
}

// vexForms are the forms of BMI1 and BMI2 that take general registers: a rotate by an immediate, the shifts by a count in
// any register, and the and of one register with the complement of another. Each is a three-operand form, whose result
// register is its own and whose second source is in the VEX prefix's vvvv field, so none is two-address and none
// needs rcx; the shifts and the rotate leave the flags alone. The 32-bit forms are the ones with VEX.W clear, which
// clear the upper half of their result as every 32-bit instruction does.
func vexForms() []form {
	scalar := func(pp, mmmmm int) *vexSpec { return &vexSpec{pp: pp, mmmmm: mmmmm} }
	rorx := func(name string, wide bool) form {
		return form{
			name: name, mnemonic: "rorx", operands: []operand{reg("dest", fieldReg, write), reg("src", fieldRM, read), imm8()},
			rexW: wide, vex: scalar(vexPrefixF2, vexMap0F3A), opcode: []byte{0xF0}, modrm: modOperands, effects: noEffects,
		}
	}
	// The shifts are one opcode, F7, of three prefixes: shlx 66, sarx F3, shrx F2.
	shiftx := func(name, mnemonic string, pp int, wide bool) form {
		return form{
			name: name, mnemonic: mnemonic, operands: []operand{reg("dest", fieldReg, write), reg("src", fieldRM, read), reg("count", fieldVvvv, read)},
			rexW: wide, vex: scalar(pp, vexMap0F38), opcode: []byte{0xF7}, modrm: modOperands, effects: noEffects,
		}
	}
	// andn gives the second operand without the bits of the first: the first is the vvvv register, and it sets the sign and
	// zero flags of its result and clears the carry and overflow flags.
	andn := func(name string, wide bool) form {
		return form{
			name: name, mnemonic: "andn", operands: []operand{reg("dest", fieldReg, write), reg("clear", fieldVvvv, read), reg("src", fieldRM, read)},
			rexW: wide, vex: scalar(vexPrefixNone, vexMap0F38), opcode: []byte{0xF2}, modrm: modOperands, effects: flags,
		}
	}
	return []form{
		// vzeroupper clears the upper halves of every ymm register, which a function at level avx2 writes before a call and a
		// return (the VEX twins of the xmm forms are made of the legacy forms, vexTwins).
		{name: "Vzeroupper", mnemonic: "vzeroupper", vex: scalar(vexPrefixNone, vexMap0F), opcode: []byte{0x77}, effects: noEffects},
		rorx("RorxRegRegImm8", true),
		rorx("Rorx32RegRegImm8", false),
		shiftx("ShlxRegRegReg", "shlx", vexPrefix66, true),
		shiftx("Shlx32RegRegReg", "shlx", vexPrefix66, false),
		shiftx("ShrxRegRegReg", "shrx", vexPrefixF2, true),
		shiftx("Shrx32RegRegReg", "shrx", vexPrefixF2, false),
		shiftx("SarxRegRegReg", "sarx", vexPrefixF3, true),
		shiftx("Sarx32RegRegReg", "sarx", vexPrefixF3, false),
		andn("AndnRegRegReg", true),
		andn("Andn32RegRegReg", false),
		// The forms of AVX2 on a whole ymm register that have no legacy form to be the counterpart of (the others are
		// wideTwins), which the SHA routines are written with: vperm2i128 takes each 128-bit half of its result from one of the
		// four halves of its two sources (the immediate's low and high nibbles), vinserti128 replaces the half the immediate's
		// bit 0 names of its vvvv source by an xmm register, vbroadcasti128 repeats the 16 bytes at an address, and vpblendd
		// takes each 32-bit lane of its result from one of two sources by a bit of the immediate.
		vexImm3("Vperm2i128YmmRegRegRegImm8", "vperm2i128", 0x46),
		vexImm3("Vinserti128YmmRegRegRegImm8", "vinserti128", 0x38),
		vexImm3("VpblenddYmmRegRegRegImm8", "vpblendd", 0x02),
		{
			name: "Vbroadcasti128YmmRegRip", mnemonic: "vbroadcasti128", operands: []operand{xmm("dest", fieldReg, write), rip()},
			vex: ymm(vexPrefix66, vexMap0F38), opcode: []byte{0x5A}, modrm: modOperands, effects: reads,
		},
	}
}

// ymm is the VEX prefix of a 256-bit form of AVX2.
func ymm(pp, mmmmm int) *vexSpec { return &vexSpec{pp: pp, mmmmm: mmmmm, long: true} }

// vexImm3 is a 256-bit three-operand form of the map 0F 3A with a prefix of 66 and an immediate, whose result is in the reg
// field, its first source in vvvv and its second in r/m.
func vexImm3(name, mnemonic string, op byte) form {
	return form{
		name: name, mnemonic: mnemonic,
		operands: []operand{xmm("dest", fieldReg, write), xmm("left", fieldVvvv, read), xmm("src", fieldRM, read), imm8()},
		vex:      ymm(vexPrefix66, vexMap0F3A), opcode: []byte{op}, modrm: modOperands, effects: noEffects,
	}
}

// fillForms fill code up to a boundary. int3 fills a gap that nothing runs, between functions, so that a stray jump into
// one traps. The nops pad code that may run, before a loop's head, one instruction of each length up to the longest the
// Intel manual recommends (vol. 2B, NOP), as AMD's optimization guide recommends them too: 0F 1F /0 with a memory operand
// of rax, whose ModRM byte, SIB byte and zero displacement give the length, and the operand-size prefix for one byte more.
// The operand is never read, so its bytes are fixed and stand in the opcode.
func fillForms() []form {
	const (
		raxOnly       = 0x00 // ModRM [rax], or a SIB byte of rax indexed by rax at scale 1
		zeroDisp8     = 0x00
		raxIndexedSib = 0x00
	)
	nop := func(name string, prefix []byte, opcode ...byte) form {
		return form{name: name, mnemonic: "nop", prefix: prefix, opcode: opcode, effects: noEffects}
	}
	zeroDisp32 := []byte{0, 0, 0, 0}
	return []form{
		{name: "Int3", mnemonic: "int3", opcode: []byte{int3Opcode}, effects: noEffects},
		nop("Nop1", nil, oneByteNop),
		nop("Nop2", []byte{operandSizePrefix}, oneByteNop),
		nop("Nop3", nil, opcodeHigh, nopOpcode, raxOnly),
		nop("Nop4", nil, opcodeHigh, nopOpcode, modDisp8, zeroDisp8),
		nop("Nop5", nil, opcodeHigh, nopOpcode, modDisp8|sibFollows, raxIndexedSib, zeroDisp8),
		nop("Nop6", []byte{operandSizePrefix}, opcodeHigh, nopOpcode, modDisp8|sibFollows, raxIndexedSib, zeroDisp8),
		nop("Nop7", nil, append([]byte{opcodeHigh, nopOpcode, modDisp32}, zeroDisp32...)...),
		nop("Nop8", nil, append([]byte{opcodeHigh, nopOpcode, modDisp32 | sibFollows, raxIndexedSib}, zeroDisp32...)...),
		nop("Nop9", []byte{operandSizePrefix}, append([]byte{opcodeHigh, nopOpcode, modDisp32 | sibFollows, raxIndexedSib}, zeroDisp32...)...),
	}
}

// sseForms are the SSE2 forms of the floats, which are in xmm registers: a form that names only xmm registers has them
// in its ModRM byte as a general form has general ones, and a conversion or a movq names one of each class. A scalar
// double is the low 64 bits of its register; movaps copies the whole register, so a copy depends on nothing the
// register held, and movups saves and restores all 128 bits of a register the convention keeps.
func sseForms() []form {
	sse := func(name, mnemonic string, prefix []byte, op byte, operands []operand, e effects) form {
		return form{name: name, mnemonic: mnemonic, operands: operands, prefix: prefix, opcode: []byte{opcodeHigh, op}, modrm: modOperands, effects: e}
	}
	twoAddress := func(name, mnemonic string, op byte) form {
		return sse(name, mnemonic, []byte{scalarDoublePrefix}, op, []operand{xmm("dest", fieldReg, readWrite), xmm("src", fieldRM, read)}, noEffects)
	}
	oneAddress := func(name, mnemonic string, prefix []byte, op byte) form {
		return sse(name, mnemonic, prefix, op, []operand{xmm("dest", fieldReg, write), xmm("src", fieldRM, read)}, noEffects)
	}
	wide := func(f form) form {
		f.rexW = true
		return f
	}
	// merging is a scalar form that writes the low lane of its destination and keeps the lanes above it.
	merging := func(f form) form {
		f.merges = true
		return f
	}
	return []form{
		oneAddress("MovapsRegReg", "movaps", nil, 0x28),
		commutative(sse("XorpsRegReg", "xorps", nil, 0x57, []operand{xmm("dest", fieldReg, readWrite), xmm("src", fieldRM, read)}, noEffects)),
		commutative(twoAddress("AddsdRegReg", "addsd", 0x58)),
		twoAddress("SubsdRegReg", "subsd", 0x5C),
		commutative(twoAddress("MulsdRegReg", "mulsd", 0x59)),
		twoAddress("DivsdRegReg", "divsd", 0x5E),
		merging(oneAddress("SqrtsdRegReg", "sqrtsd", []byte{scalarDoublePrefix}, 0x51)),
		sse("UcomisdRegReg", "ucomisd", []byte{operandSizePrefix}, 0x2E, []operand{xmm("left", fieldReg, read), xmm("right", fieldRM, read)}, flags),
		{
			name: "RoundsdRegRegImm8", mnemonic: "roundsd", operands: []operand{xmm("dest", fieldReg, write), xmm("src", fieldRM, read), imm8()},
			prefix: []byte{operandSizePrefix}, opcode: []byte{opcodeHigh, 0x3A, 0x0B}, modrm: modOperands, effects: noEffects, merges: true,
		},
		wide(merging(sse("Cvtsi2sdRegReg", "cvtsi2sd", []byte{scalarDoublePrefix}, 0x2A, []operand{xmm("dest", fieldReg, write), reg("src", fieldRM, read)}, noEffects))),
		wide(sse("Cvttsd2siRegReg", "cvttsd2si", []byte{scalarDoublePrefix}, 0x2C, []operand{reg("dest", fieldReg, write), xmm("src", fieldRM, read)}, noEffects)),
		wide(sse("MovqXmmReg", "movq", []byte{operandSizePrefix}, 0x6E, []operand{xmm("dest", fieldReg, write), reg("src", fieldRM, read)}, noEffects)),
		wide(sse("MovqRegXmm", "movq", []byte{operandSizePrefix}, 0x7E, []operand{reg("dest", fieldRM, write), xmm("src", fieldReg, read)}, noEffects)),
		sse("MovsdRegBaseDisp", "movsd", []byte{scalarDoublePrefix}, 0x10, []operand{xmm("dest", fieldReg, write), mem()}, reads),
		sse("MovsdBaseDispReg", "movsd", []byte{scalarDoublePrefix}, 0x11, []operand{mem(), xmm("src", fieldReg, read)}, writes),
		sse("MovsdRegBaseIndex8Disp", "movsd", []byte{scalarDoublePrefix}, 0x10, []operand{xmm("dest", fieldReg, write), memIndex(wordScale)}, reads),
		sse("MovsdBaseIndex8DispReg", "movsd", []byte{scalarDoublePrefix}, 0x11, []operand{memIndex(wordScale), xmm("src", fieldReg, read)}, writes),
		sse("MovsdRegRip", "movsd", []byte{scalarDoublePrefix}, 0x10, []operand{xmm("dest", fieldReg, write), rip()}, reads),
		sse("MovupsRegBaseDisp", "movups", nil, 0x10, []operand{xmm("dest", fieldReg, write), mem()}, reads),
		sse("MovapsRegRip", "movaps", nil, 0x28, []operand{xmm("dest", fieldReg, write), rip()}, reads),
		sse("MovupsBaseDispReg", "movups", nil, 0x11, []operand{mem(), xmm("src", fieldReg, read)}, writes),
		sse("MovupsRegBaseIndex1Disp", "movups", nil, 0x10, []operand{xmm("dest", fieldReg, write), memIndex(1)}, reads),
		sse("MovupsBaseIndex1DispReg", "movups", nil, 0x11, []operand{memIndex(1), xmm("src", fieldReg, read)}, writes),
		// The integer forms of SSE2, SSSE3 and SSE4.1 on a whole 128-bit vector (the IR's VecBin and VecShift). A form
		// with a memory operand reads it aligned, as every legacy SSE form but movups does, so its operand is a constant
		// of the read-only data, whose vectors are aligned.
		commutative(packed("PxorRegReg", "pxor", 0xEF)),
		commutative(packed("PandRegReg", "pand", 0xDB)),
		commutative(packed("PorRegReg", "por", 0xEB)),
		commutative(packed("PadddRegReg", "paddd", 0xFE)),
		commutative(packed("PaddqRegReg", "paddq", 0xD4)),
		packedRip(packed("PxorRegRip", "pxor", 0xEF)),
		packedRip(packed("PandRegRip", "pand", 0xDB)),
		packedRip(packed("PorRegRip", "por", 0xEB)),
		packedRip(packed("PadddRegRip", "paddd", 0xFE)),
		packedRip(packed("PaddqRegRip", "paddq", 0xD4)),
		pshufb("PshufbRegReg"),
		packedRip(pshufb("PshufbRegRip")),
		packedShift("PsrlqRegImm8", "psrlq", 2),
		packedShift("PsrldqRegImm8", "psrldq", 3),
		packedShift("PsllqRegImm8", "psllq", 6),
		packedShift("PslldqRegImm8", "pslldq", 7),
		packedShift32("PsrldRegImm8", "psrld", 2),
		packedShift32("PslldRegImm8", "pslld", 6),
		{
			name: "PinsrqXmmRegImm8", mnemonic: "pinsrq", operands: []operand{xmm("dest", fieldReg, readWrite), reg("src", fieldRM, read), imm8()},
			prefix: []byte{operandSizePrefix}, rexW: true, opcode: []byte{opcodeHigh, 0x3A, 0x22}, modrm: modOperands, effects: noEffects,
		},
		{
			name: "PextrqRegXmmImm8", mnemonic: "pextrq", operands: []operand{reg("dest", fieldRM, write), xmm("src", fieldReg, read), imm8()},
			prefix: []byte{operandSizePrefix}, rexW: true, opcode: []byte{opcodeHigh, 0x3A, 0x16}, modrm: modOperands, effects: noEffects,
		},
		// The shuffles of SSE2 and SSE4.1 by an immediate: pshufd's 32-bit lanes, palignr's bytes of two vectors and
		// pblendw's 16-bit lanes.
		{
			name: "PshufdRegRegImm8", mnemonic: "pshufd", operands: []operand{xmm("dest", fieldReg, write), xmm("src", fieldRM, read), imm8()},
			prefix: []byte{operandSizePrefix}, opcode: []byte{opcodeHigh, 0x70}, modrm: modOperands, effects: noEffects,
		},
		packedImm("PalignrRegRegImm8", "palignr", 0x0F),
		packedImm("PblendwRegRegImm8", "pblendw", 0x0E),
		// AES-NI's rounds and PCLMULQDQ's carry-less product.
		packed38("AesencRegReg", "aesenc", 0xDC),
		packed38("AesenclastRegReg", "aesenclast", 0xDD),
		packed38("AesdecRegReg", "aesdec", 0xDE),
		packed38("AesdeclastRegReg", "aesdeclast", 0xDF),
		{
			name: "AesimcRegReg", mnemonic: "aesimc", operands: []operand{xmm("dest", fieldReg, write), xmm("src", fieldRM, read)},
			prefix: []byte{operandSizePrefix}, opcode: []byte{opcodeHigh, 0x38, 0xDB}, modrm: modOperands, effects: noEffects,
		},
		packedImm("PclmulqdqRegRegImm8", "pclmulqdq", 0x44),
		// The SHA extensions' SHA-256 instructions, which have no prefix: sha256rnds2 reads its third operand, the
		// message words with their constants, in xmm0.
		{
			name: "Sha256rnds2RegReg", mnemonic: "sha256rnds2", operands: []operand{xmm("dest", fieldReg, readWrite), xmm("src", fieldRM, read)},
			opcode: []byte{opcodeHigh, 0x38, 0xCB}, modrm: modOperands, effects: noEffects, fixedUses: []string{"xmm0"}, legacyOnly: true,
		},
		sha("Sha256msg1RegReg", "sha256msg1", 0xCC),
		sha("Sha256msg2RegReg", "sha256msg2", 0xCD),
		// The SHA extensions' SHA-1 instructions: sha1rnds4's round function is its immediate, and sha1nexte, sha1msg1 and
		// sha1msg2 take two vectors as sha256msg1 does.
		{
			name: "Sha1rnds4RegRegImm8", mnemonic: "sha1rnds4", operands: []operand{xmm("dest", fieldReg, readWrite), xmm("src", fieldRM, read), imm8()},
			opcode: []byte{opcodeHigh, 0x3A, 0xCC}, modrm: modOperands, effects: noEffects, legacyOnly: true,
		},
		sha("Sha1nexteRegReg", "sha1nexte", 0xC8),
		sha("Sha1msg1RegReg", "sha1msg1", 0xC9),
		sha("Sha1msg2RegReg", "sha1msg2", 0xCA),
		// The search of bytes: pcmpeqb makes a byte of 255 where the bytes of its two vectors are equal and 0 where they are
		// not, and pmovmskb gathers the top bit of each byte of its vector into the low 16 bits of a general register.
		commutative(packed("PcmpeqbRegReg", "pcmpeqb", 0x74)),
		{
			name: "PmovmskbRegXmm", mnemonic: "pmovmskb", operands: []operand{reg("dest", fieldReg, write), xmm("src", fieldRM, read)},
			prefix: []byte{operandSizePrefix}, opcode: []byte{opcodeHigh, 0xD7}, modrm: modOperands, effects: noEffects,
		},
		// xgetbv reads the extended control register that ecx names into edx:eax: the state the operating system saves, which
		// cpuid's OSXSAVE bit says it may be asked for. ecx is left as it was.
		{
			name: "Xgetbv", mnemonic: "xgetbv", opcode: []byte{opcodeHigh, 0x01, 0xD0}, effects: noEffects,
			fixedUses: []string{"rcx"}, fixedDefs: []string{"rax", "rdx"},
		},
		// cpuid reads the leaf in eax and the subleaf in ecx, and writes the four registers of its answer.
		{
			name: "Cpuid", mnemonic: "cpuid", opcode: []byte{opcodeHigh, 0xA2}, effects: noEffects,
			fixedUses: []string{"rax", "rcx"}, fixedDefs: []string{"rax", "rbx", "rcx", "rdx"},
		},
	}
}

// packed38 is a two-address form of the three-byte opcodes 66 0F 38 op /r on a whole vector.
func packed38(name, mnemonic string, op byte) form {
	return form{
		name: name, mnemonic: mnemonic, operands: []operand{xmm("dest", fieldReg, readWrite), xmm("src", fieldRM, read)},
		prefix: []byte{operandSizePrefix}, opcode: []byte{opcodeHigh, 0x38, op}, modrm: modOperands, effects: noEffects,
	}
}

// packedImm is a two-address form of the three-byte opcodes 66 0F 3A op /r ib on a whole vector.
func packedImm(name, mnemonic string, op byte) form {
	return form{
		name: name, mnemonic: mnemonic, operands: []operand{xmm("dest", fieldReg, readWrite), xmm("src", fieldRM, read), imm8()},
		prefix: []byte{operandSizePrefix}, opcode: []byte{opcodeHigh, 0x3A, op}, modrm: modOperands, effects: noEffects,
	}
}

// sha is a two-address form of the SHA extensions, NP 0F 38 op /r, which has no VEX encoding.
func sha(name, mnemonic string, op byte) form {
	return form{
		name: name, mnemonic: mnemonic, operands: []operand{xmm("dest", fieldReg, readWrite), xmm("src", fieldRM, read)},
		opcode: []byte{opcodeHigh, 0x38, op}, modrm: modOperands, effects: noEffects, legacyOnly: true,
	}
}

// packed is a two-address integer form of SSE2 on a whole vector: 66 0F op /r.
func packed(name, mnemonic string, op byte) form {
	return form{
		name: name, mnemonic: mnemonic, operands: []operand{xmm("dest", fieldReg, readWrite), xmm("src", fieldRM, read)},
		prefix: []byte{operandSizePrefix}, opcode: []byte{opcodeHigh, op}, modrm: modOperands, effects: noEffects,
	}
}

// pshufb is SSSE3's shuffle of the bytes of a vector by the picks of another: 66 0F 38 00 /r.
func pshufb(name string) form {
	return form{
		name: name, mnemonic: "pshufb", operands: []operand{xmm("dest", fieldReg, readWrite), xmm("src", fieldRM, read)},
		prefix: []byte{operandSizePrefix}, opcode: []byte{opcodeHigh, 0x38, 0x00}, modrm: modOperands, effects: noEffects,
	}
}

// packedRip is a two-address vector form whose source is a vector of the read-only data instead of a register.
func packedRip(f form) form {
	f.operands = []operand{f.operands[0], rip()}
	f.effects = reads
	return f
}

// packedShift is a shift of SSE2 by an immediate, 66 0F 73 /digit ib: of each 64-bit lane by bits, or of the whole
// vector by bytes.
func packedShift(name, mnemonic string, digit int) form {
	return form{
		name: name, mnemonic: mnemonic, operands: []operand{xmm("dest", fieldRM, readWrite), imm8()},
		prefix: []byte{operandSizePrefix}, opcode: []byte{opcodeHigh, 0x73}, modrm: modDigit, digit: digit, effects: noEffects,
	}
}

// packedShift32 is a shift of SSE2 by an immediate of each 32-bit lane by bits, 66 0F 72 /digit ib.
func packedShift32(name, mnemonic string, digit int) form {
	return form{
		name: name, mnemonic: mnemonic, operands: []operand{xmm("dest", fieldRM, readWrite), imm8()},
		prefix: []byte{operandSizePrefix}, opcode: []byte{opcodeHigh, 0x72}, modrm: modDigit, digit: digit, effects: noEffects,
	}
}

// choices are what the backend asks for by the value of an immediate: the shortest form that holds it.
var choices = []choice{
	{"AddRegImm", []string{"AddRegImm8", "AddRegImm32"}},
	{"AndRegImm", []string{"AndRegImm8", "AndRegImm32"}},
	{"SubRegImm", []string{"SubRegImm8", "SubRegImm32"}},
	{"CmpRegImm", []string{"CmpRegImm8", "CmpRegImm32"}},
	{"MovRegImm", []string{"MovRegImm32", "MovRegImm32Signed", "MovRegImm64"}},
}

// sequences are forms the backend never emits one of alone.
var sequences = []sequence{
	{
		name:     "SetccRax",
		operands: []operand{cond()},
		steps: []step{
			{"SetccReg", []string{"cond", "rax"}},
			{"MovzxRegReg8", []string{"rax", "rax"}},
		},
	},
}
