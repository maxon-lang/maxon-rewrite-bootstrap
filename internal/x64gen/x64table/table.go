package x64table

// The instruction table of the x64 encoder: the source of truth for self/backend/x64_gen.maxon. A row is a form, one
// instruction with one shape of operands, named as maxon's X64Backend.maxon names its encoders (encodeMovRegReg,
// encodeLoadRegBaseDisp, encodePushReg). A Choice selects among forms by the value of an immediate, as the Go backend's
// AddImm and MovImm do, and a Sequence is several forms in a row that the backend always emits together.

import "minimaxon/internal/target"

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

// constant is a name and the value that the generated Maxon gives it: the const rows of the table.
type constant struct {
	name  string
	value int
}

// registers are the general registers in the order of their encoding numbers, which is the order of maxon's X64Register,
// and vectorRegisters the xmm registers, which the register allocator numbers after the general ones: a register's
// number is its index in registers, or len(registers) plus its index here. Both are the target table's.
var (
	registers       = target.X64.Names(target.General)
	vectorRegisters = target.X64.Names(target.Vector)
)

// condition is a condition code and the number that is added to the opcode of jcc and setcc: the cond rows, the machine
// IR's conditions (machineConditions) in order, whose names are maxon's X64CondCode.
type condition struct {
	name string
	code int
	line int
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
	// line is the line of the table's row of the form, or of the legacy form of a twin.
	line int
}

// choice is a form picked by the value of an immediate.
type choice struct {
	name         string
	alternatives []string // form names, the first whose immediate holds the value wins
	line         int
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
	line     int
}

func xmm(name string, f field, a access) operand {
	return operand{name: name, kind: kindReg, field: f, vector: true, access: a}
}

// noEffects are the effects of a form that has none.
var noEffects = effects{}
