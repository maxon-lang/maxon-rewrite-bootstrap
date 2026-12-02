package x64table

import (
	"slices"
	"strings"
)

// The VEX twins. Every legacy xmm form has one, the same instruction in the VEX encoding that a function at level avx2 uses,
// derived from the legacy row so that the two cannot disagree: the mandatory prefix is the twin's pp, the escape bytes its
// map and REX.W its W bit. A twin takes the machine operands of its legacy form in the same order, so that a machine
// instruction becomes its twin by changing its form alone (self/backend/vexify.maxon):
//
//   - a two-address form (add, xor, shuffle by a second vector: a destination that is read and written) becomes a
//     three-operand one, whose result is its own register and whose old destination is the vvvv operand read in the place
//     of the reused register; the twin has no reuse, so the allocator makes no copy for it;
//   - the shifts by an immediate, whose legacy form shifts the register in r/m, take their source in r/m and their result in
//     vvvv, as the VEX forms do; and a scalar form that keeps the lanes above its result (sqrtsd, roundsd, cvtsi2sd) names
//     its destination in the vvvv field (vexSpec.mergesDest);
//   - every other form, a move, a load, a store, a conversion to a general register, takes the plain VEX encoding with the
//     vvvv field unused.
//
// The SHA extensions have no VEX form and no twin.

const (
	// escape0F38 and escape0F3A are the second byte of the three-byte escapes of the legacy opcodes, which a twin's map
	// says.
	escape0F38 = 0x38
	escape0F3A = 0x3A
)

// vexTwinName is the name of the twin of a legacy form, and whether the form has one: the mnemonic in the VEX spelling, a
// register more where the twin takes the old destination as an operand. A form of the name of its twin is told by the V.
func vexTwinName(f form) (string, bool) {
	if !hasTwin(f) {
		return "", false
	}
	name := "V" + lowerFirst(f.name)
	if addsRegister(f) {
		at := strings.Index(name, "Reg")
		if at < 0 {
			fail("%s has no register to name its twin's after", f.name)
		}
		name = name[:at+len("Reg")] + "Reg" + name[at+len("Reg"):]
	}
	return name, true
}

// hasTwin is whether a form is a legacy xmm form that has a VEX encoding.
func hasTwin(f form) bool {
	if f.vex != nil || f.legacyOnly {
		return false
	}
	return slices.ContainsFunc(f.operands, func(o operand) bool { return o.vector })
}

// addsRegister is whether the twin of a legacy form has one more register operand than it: a form that reads and writes its
// destination reads the old one as the twin's vvvv operand.
func addsRegister(f form) bool {
	d, ok := f.defOperand()
	return ok && d.access == readWrite
}

// vexTwins are the twins of the forms of fs that have one, in their order.
func vexTwins(fs []form) []form {
	var out []form
	for _, f := range fs {
		if t, ok := vexTwin(f); ok {
			out = append(out, t)
		}
	}
	return out
}

// vexTwin is the VEX form of a legacy xmm form.
func vexTwin(f form) (form, bool) {
	name, ok := vexTwinName(f)
	if !ok {
		return form{}, false
	}
	spec := vexSpec{mergesDest: f.merges}
	switch {
	case len(f.prefix) == 0:
		spec.pp = vexPrefixNone
	case slices.Equal(f.prefix, []byte{operandSizePrefix}):
		spec.pp = vexPrefix66
	case slices.Equal(f.prefix, []byte{repPrefix}):
		spec.pp = vexPrefixF3
	case slices.Equal(f.prefix, []byte{scalarDoublePrefix}):
		spec.pp = vexPrefixF2
	default:
		fail("%s has the prefix % X, which no VEX prefix says", f.name, f.prefix)
	}
	if f.opcode[0] != opcodeHigh {
		fail("%s is an xmm form with no 0F escape", f.name)
	}
	opcode := f.opcode[1:]
	spec.mmmmm = vexMap0F
	if len(opcode) == 2 {
		switch opcode[0] {
		case escape0F38:
			spec.mmmmm = vexMap0F38
		case escape0F3A:
			spec.mmmmm = vexMap0F3A
		default:
			fail("%s has the escape 0F %02X, which no VEX map says", f.name, opcode[0])
		}
		opcode = opcode[1:]
	}
	if len(opcode) != 1 {
		fail("%s has an opcode of %d bytes after its escape", f.name, len(opcode))
	}
	t := f
	t.name, t.mnemonic = name, "v"+f.mnemonic
	t.prefix, t.opcode, t.vex = nil, slices.Clone(opcode), &spec
	t.merges, t.commutes = false, false
	t.operands = twinOperands(f)
	return t, true
}

// twinOperands are the operands of a twin: those of its legacy form, with the destination of a two-address form written and
// the register that it read beside it.
func twinOperands(f form) []operand {
	ops := slices.Clone(f.operands)
	if !addsRegister(f) {
		return ops
	}
	at := slices.IndexFunc(ops, func(o operand) bool { return o.access == readWrite })
	dest := ops[at]
	var first, second operand
	switch dest.field {
	case fieldReg:
		// The destination is the reg field and the other operand is r/m: the old destination is a register of vvvv.
		dest.access = write
		first, second = dest, xmm("left", fieldVvvv, read)
	case fieldRM:
		// A shift by an immediate has its operand in r/m: the twin shifts its source into the register of vvvv.
		if f.modrm != modDigit {
			fail("%s reads and writes an r/m operand and has no digit", f.name)
		}
		first, second = xmm("dest", fieldVvvv, write), xmm("src", fieldRM, read)
	default:
		fail("%s reads and writes an operand of field %d", f.name, dest.field)
	}
	out := append(slices.Clone(ops[:at]), first, second)
	return append(out, ops[at+1:]...)
}

// wideLegacy are the legacy xmm forms whose twin has a 256-bit counterpart, the L = 1 form of AVX2 on a whole ymm register: the
// forms that the SHA-256 and SHA-512 routines of AVX2 are written with (Go's crypto/internal/fips140/sha256 and sha512 for amd64:
// the moves, vpxor, vpor, vpand, vpaddd and vpaddq, the shifts of 32-bit and 64-bit lanes, vpshufb, vpshufd and vpalignr), the search
// of bytes (vpcmpeqb, and vpmovmskb, whose 256-bit form VpmovmskbYmmRegXmm keeps the Xmm of its legacy form's name for its source), and
// xorps, whose twin is the exclusive or that exchanges two registers. A form is added with its first user. The forms with a
// vector of the read-only data for an operand have none (a constant is 16 bytes, and AVX2 reads 32 without an alignment rule
// only from a register or a frame), nor do the AES, carry-less and float forms, which are not AVX2.
var wideLegacy = []string{
	"MovapsRegReg", "MovupsRegBaseDisp", "MovupsBaseDispReg", "MovupsRegBaseIndex1Disp", "MovupsBaseIndex1DispReg",
	"XorpsRegReg", "PxorRegReg", "PandRegReg", "PorRegReg", "PadddRegReg", "PaddqRegReg", "PshufbRegReg",
	"PsrlqRegImm8", "PsllqRegImm8", "PsrldRegImm8", "PslldRegImm8", "PshufdRegRegImm8", "PalignrRegRegImm8",
	"PcmpeqbRegReg", "PmovmskbRegXmm",
}

// wideTwinName is the name of the 256-bit counterpart of the twin of a legacy form, and whether the form has one: the twin's name
// with Ymm after its mnemonic.
func wideTwinName(f form) (string, bool) {
	name, ok := vexTwinName(f)
	if !ok || !slices.Contains(wideLegacy, f.name) {
		return "", false
	}
	mnemonic := capitalize("v" + f.mnemonic)
	if !strings.HasPrefix(name, mnemonic) {
		fail("the twin %s of %s does not start with its mnemonic %s", name, f.name, mnemonic)
	}
	return mnemonic + "Ymm" + strings.TrimPrefix(name, mnemonic), true
}

// wideTwins are the 256-bit counterparts of the twins of the forms of fs that have one, in their order.
func wideTwins(fs []form) []form {
	var out []form
	for _, f := range fs {
		name, ok := wideTwinName(f)
		if !ok {
			continue
		}
		t, _ := vexTwin(f)
		t.name = name
		spec := *t.vex
		spec.long = true
		t.vex = &spec
		out = append(out, t)
	}
	for _, name := range wideLegacy {
		if !slices.ContainsFunc(fs, func(f form) bool { return f.name == name }) {
			fail("%s is named by wideLegacy and is no form", name)
		}
	}
	return out
}

// checkTwins refuses a twin that does not stand where its legacy form does: the machine operands of the two are in the same
// order and of the same classes, and what the allocator and the selection ask of them is the same, but for the reuse that
// the twin has none of.
func checkTwins() {
	for _, f := range forms {
		name, ok := vexTwinName(f)
		if !ok {
			continue
		}
		t := formByName(name)
		switch {
		case f.machineOperands() != t.machineOperands() || f.vectorMask() != t.vectorMask():
			fail("%s and its twin %s have other register operands", f.name, name)
		case f.effects != t.effects || !slices.Equal(f.fixedUses, t.fixedUses) || !slices.Equal(f.fixedDefs, t.fixedDefs) || !slices.Equal(f.clobbers, t.clobbers):
			fail("%s and its twin %s have other effects", f.name, name)
		case t.reuses() || t.commutes:
			fail("the twin %s of %s reuses a register, which a VEX form has no need to", name, f.name)
		}
		if hasDef(f) != hasDef(t) {
			fail("%s and its twin %s do not both define a register", f.name, name)
		}
	}
}

func hasDef(f form) bool {
	_, ok := f.defOperand()
	return ok
}
