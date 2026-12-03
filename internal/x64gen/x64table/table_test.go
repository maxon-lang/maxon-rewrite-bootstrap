package x64table

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
)

// refEncode encodes a form the way the table says, independently of the assembler and of the Maxon that is generated
// from the table: vals are the values of the form's parameters, in order.
func refEncode(f form, vals []int64) []byte {
	var regField, rmField, indexField, opcodeReg, vvvv, base, index, disp, imm int64
	var memory, indexed, ripMem, force bool
	var scale int
	var cc int64
	var trailing []operand
	next := 0
	take := func() int64 { v := vals[next]; next++; return v }
	for _, o := range f.operands {
		switch o.kind {
		case kindReg:
			r := take()
			force = force || (o.byteReg && r >= byteRegisters)
			switch o.field {
			case fieldReg:
				regField = r
			case fieldRM:
				rmField = r
			case fieldOpcode:
				opcodeReg = r
				rmField = r
			case fieldVvvv:
				vvvv = r
			}
		case kindMem:
			base, disp = take(), take()
			rmField, memory = base, true
		case kindMemIndex:
			base, index, disp = take(), take(), take()
			rmField, indexField, indexed, scale = base, index, true, o.scale
		case kindRip:
			disp = take()
			ripMem = true
		case kindCond:
			cc = take()
		default:
			imm = take()
			trailing = append(trailing, o)
		}
	}
	out := append([]byte{}, f.prefix...)
	if f.vex != nil {
		if f.vex.mergesDest {
			vvvv = regField
		}
		out = append(out, refVex(f, regField, indexField, rmField, vvvv)...)
	} else {
		rex := byte(rexBase | (regField>>3)<<2 | (indexField>>3)<<1 | rmField>>3)
		if f.rexW {
			rex |= rexWide
		}
		if rex != rexBase || force {
			out = append(out, rex)
		}
	}
	for i, op := range f.opcode {
		if i == len(f.opcode)-1 {
			if hasField(f, fieldOpcode) {
				op += byte(opcodeReg & (lowRegisters - 1))
			}
			if hasKind(f, kindCond) {
				op += byte(cc)
			}
		}
		out = append(out, op)
	}
	reg := regField & (lowRegisters - 1)
	if f.modrm == modDigit {
		reg = int64(f.digit)
	}
	switch {
	case f.modrm == modNone:
	case memory:
		out = append(out, refMem(reg, base, disp)...)
	case indexed:
		out = append(out, refMemIndex(reg, base, index, scale, disp)...)
	case ripMem:
		out = append(out, byte(reg*regFieldScale+ripRelative))
		out = binary.LittleEndian.AppendUint32(out, uint32(disp))
	default:
		out = append(out, byte(modRegister+reg*regFieldScale+rmField&(lowRegisters-1)))
	}
	for _, o := range trailing {
		switch o.kind {
		case kindImm8:
			out = append(out, byte(imm))
		case kindImm64:
			out = binary.LittleEndian.AppendUint64(out, uint64(imm))
		default:
			out = binary.LittleEndian.AppendUint32(out, uint32(imm))
		}
	}
	return out
}

// refVex is the VEX prefix of a form, written from the Intel manual (vol. 2A, 2.3): the three-byte form C4 R'X'B'mmmmm,
// W vvvv'Lpp, and the two-byte form C5 R'vvvv'Lpp where the map is 0F, W is clear and X and B are not needed.
func refVex(f form, regField, indexField, rmField, vvvv int64) []byte {
	r, x, b := byte(^(regField>>3)&1), byte(^(indexField>>3)&1), byte(^(rmField>>3)&1)
	w := byte(0)
	if f.rexW {
		w = 1
	}
	l := byte(0)
	if f.vex.long {
		l = 1
	}
	nvvvv := byte(^vvvv & 0xF)
	if f.vex.mmmmm == 1 && w == 0 && x == 1 && b == 1 {
		return []byte{0xC5, r<<7 | nvvvv<<3 | l<<2 | byte(f.vex.pp)}
	}
	return []byte{0xC4, r<<7 | x<<6 | b<<5 | byte(f.vex.mmmmm), w<<7 | nvvvv<<3 | l<<2 | byte(f.vex.pp)}
}

func refMem(reg, base, disp int64) []byte {
	rm := base & (lowRegisters - 1)
	var out []byte
	switch {
	case disp == 0 && rm != rbpLowBits:
		out = append(out, byte(reg*regFieldScale+rm))
	case disp >= imm8Min && disp <= imm8Max:
		out = append(out, byte(modDisp8+reg*regFieldScale+rm))
	default:
		out = append(out, byte(modDisp32+reg*regFieldScale+rm))
	}
	if rm == rspLowBits {
		out = append(out, sibRsp)
	}
	switch {
	case disp == 0 && rm != rbpLowBits:
	case disp >= imm8Min && disp <= imm8Max:
		out = append(out, byte(disp))
	default:
		out = binary.LittleEndian.AppendUint32(out, uint32(disp))
	}
	return out
}

// refMemIndex is the ModRM byte, the SIB byte and the displacement of [base + index*scale + disp].
func refMemIndex(reg, base, index int64, scale int, disp int64) []byte {
	rm := base & (lowRegisters - 1)
	sib := byte(scaleBitsOf(scale)*sibScaleField + int(index&(lowRegisters-1))*sibIndexField + int(rm))
	switch {
	case disp == 0 && rm != rbpLowBits:
		return []byte{byte(reg*regFieldScale + sibFollows), sib}
	case disp >= imm8Min && disp <= imm8Max:
		return []byte{byte(modDisp8 + reg*regFieldScale + sibFollows), sib, byte(disp)}
	default:
		return binary.LittleEndian.AppendUint32([]byte{byte(modDisp32 + reg*regFieldScale + sibFollows), sib}, uint32(disp))
	}
}

// immRange is the values that an immediate kind holds.
func immRange(k kind) (lo, hi int64) {
	switch k {
	case kindImm8:
		return imm8Min, imm8Max
	case kindImm32:
		return imm32Min, imm32Max
	case kindImm32U:
		return 0, imm32UMax
	case kindImm64:
		return math.MinInt64, math.MaxInt64
	default:
		panic(fmt.Sprintf("kind %d is no immediate", k))
	}
}

// refChoose is the alternative of a choice that its value picks.
func refChoose(c choice, vals []int64) form {
	f := formByName(c.alternatives[0])
	imm := vals[len(vals)-1]
	for _, name := range c.alternatives {
		f = formByName(name)
		if lo, hi := immRange(immediateKindOf(f)); imm >= lo && imm <= hi {
			return f
		}
	}
	panic(fmt.Sprintf("no alternative of %s holds %d", c.name, imm))
}

func refSequence(s sequence, vals []int64) []byte {
	own := paramsOf(s.operands)
	var out []byte
	for _, st := range s.steps {
		args := make([]int64, len(st.args))
		for i, a := range st.args {
			if r := registerIndex(a); r >= 0 {
				args[i] = int64(r)
				continue
			}
			for j, p := range own {
				if p.name == a {
					args[i] = vals[j]
				}
			}
		}
		out = append(out, refEncode(formByName(st.form), args)...)
	}
	return out
}

var (
	regSpread    = []int64{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	dispSpread   = []int64{0, 1, -1, 8, 127, -128, 128, -129, 255, 256, 0x1000, -0x1000, math.MaxInt32, math.MinInt32}
	imm8Spread   = []int64{-128, -1, 0, 1, 5, 127}
	imm32USpread = []int64{0, 1, 0x7FFFFFFF, 0x80000000, 0xFFFFFFFF}
	imm64Spread  = []int64{0, 1, 255, math.MaxInt32, 0x80000000, math.MaxUint32, 1 << 32, 1 << 40, -1, math.MinInt32, math.MinInt32 - 1, math.MaxInt64, math.MinInt64, 0x123456789ABCDEF0}
	immSpread    = []int64{math.MinInt32, -129, -128, -1, 0, 1, 127, 128, 0x1234, math.MaxInt32}
	condSpread   = regSpread
	ripSpread    = []int64{0}
)

// spreads are the values to try of each parameter of operands. A relative target is not one of them: where the backend
// writes it depends on its labels, so the branches have a test of their own.
func spreads(ops []operand) [][]int64 {
	var out [][]int64
	for _, o := range ops {
		switch o.kind {
		case kindReg:
			out = append(out, regSpread)
		case kindMem:
			out = append(out, regSpread, dispSpread)
		case kindMemIndex:
			out = append(out, regSpread, regSpread, dispSpread)
		case kindRip:
			out = append(out, ripSpread)
		case kindCond:
			out = append(out, condSpread)
		case kindImm8:
			out = append(out, imm8Spread)
		case kindImm32:
			out = append(out, immSpread)
		case kindImm32U:
			out = append(out, imm32USpread)
		case kindImm64:
			out = append(out, imm64Spread)
		default:
			panic(fmt.Sprintf("operand kind %d has no spread", o.kind))
		}
	}
	return out
}

// product calls f with each combination of the values.
func product(sets [][]int64, f func(vals []int64)) {
	vals := make([]int64, len(sets))
	var rec func(i int)
	rec = func(i int) {
		if i == len(sets) {
			f(vals)
			return
		}
		for _, v := range sets[i] {
			vals[i] = v
			rec(i + 1)
		}
	}
	rec(0)
}

// literal are the forms that the backend writes as raw bytes, with the arguments of the one use it has.
var literal = []struct {
	form string
	vals []int64
	want []byte
}{
	{"Ud2", nil, []byte{0x0F, 0x0B}},
	// The indexed jump, from the SDM's encodings: jmp rax and jmp r9; movsxd rax, [rcx+rdx*4] and movsxd r9, [r13+r12*4+0x10].
	{"JmpReg", []int64{0}, []byte{0xFF, 0xE0}},
	{"JmpReg", []int64{9}, []byte{0x41, 0xFF, 0xE1}},
	{"MovsxdRegBaseIndex4Disp", []int64{0, 1, 2, 0}, []byte{0x48, 0x63, 0x04, 0x91}},
	{"MovsxdRegBaseIndex4Disp", []int64{9, 13, 12, 0x10}, []byte{0x4F, 0x63, 0x4C, 0xA5, 0x10}},
	// mov eax, ecx; mov r9d, r12d; mov eax, r8d.
	{"MovReg32Reg", []int64{0, 1}, []byte{0x89, 0xC8}},
	{"MovReg32Reg", []int64{9, 12}, []byte{0x45, 0x89, 0xE1}},
	{"MovReg32Reg", []int64{0, 8}, []byte{0x44, 0x89, 0xC0}},
	// The vector forms, from the SDM's encodings: pxor xmm1, xmm2; pxor xmm9, xmm10; pand, por, paddd and pshufb xmm1,
	// xmm2; the shifts of xmm1 and xmm9 by 8; pinsrq xmm1, rax, 1 and xmm9, r10, 1; pextrq rax, xmm1, 1 and r10, xmm9, 1.
	{"PxorRegReg", []int64{1, 2}, []byte{0x66, 0x0F, 0xEF, 0xCA}},
	{"PxorRegReg", []int64{9, 10}, []byte{0x66, 0x45, 0x0F, 0xEF, 0xCA}},
	{"PandRegReg", []int64{1, 2}, []byte{0x66, 0x0F, 0xDB, 0xCA}},
	{"PorRegReg", []int64{1, 2}, []byte{0x66, 0x0F, 0xEB, 0xCA}},
	{"PadddRegReg", []int64{1, 2}, []byte{0x66, 0x0F, 0xFE, 0xCA}},
	{"PaddqRegReg", []int64{1, 2}, []byte{0x66, 0x0F, 0xD4, 0xCA}},
	{"PshufbRegReg", []int64{1, 2}, []byte{0x66, 0x0F, 0x38, 0x00, 0xCA}},
	// The memory forms, as LLVM's assembler encodes them: movups xmm1, [rax+rcx]; xmm9, [r13+r12+0x10]; movups [r10+r11],
	// xmm9; pshufb xmm1 and xmm9, pxor xmm1 and paddd xmm9 with [rip+0].
	{"MovupsRegBaseIndex1Disp", []int64{1, 0, 1, 0}, []byte{0x0F, 0x10, 0x0C, 0x08}},
	{"MovupsRegBaseIndex1Disp", []int64{9, 13, 12, 0x10}, []byte{0x47, 0x0F, 0x10, 0x4C, 0x25, 0x10}},
	{"MovupsBaseIndex1DispReg", []int64{10, 11, 0, 9}, []byte{0x47, 0x0F, 0x11, 0x0C, 0x1A}},
	{"PshufbRegRip", []int64{1, 0}, []byte{0x66, 0x0F, 0x38, 0x00, 0x0D, 0, 0, 0, 0}},
	{"PshufbRegRip", []int64{9, 0}, []byte{0x66, 0x44, 0x0F, 0x38, 0x00, 0x0D, 0, 0, 0, 0}},
	{"PxorRegRip", []int64{1, 0}, []byte{0x66, 0x0F, 0xEF, 0x0D, 0, 0, 0, 0}},
	{"PadddRegRip", []int64{9, 0}, []byte{0x66, 0x44, 0x0F, 0xFE, 0x0D, 0, 0, 0, 0}},
	{"PaddqRegRip", []int64{9, 0}, []byte{0x66, 0x44, 0x0F, 0xD4, 0x0D, 0, 0, 0, 0}},
	{"PandRegRip", []int64{1, 0}, []byte{0x66, 0x0F, 0xDB, 0x0D, 0, 0, 0, 0}},
	{"PorRegRip", []int64{1, 0}, []byte{0x66, 0x0F, 0xEB, 0x0D, 0, 0, 0, 0}},
	{"PsrlqRegImm8", []int64{1, 8}, []byte{0x66, 0x0F, 0x73, 0xD1, 0x08}},
	{"PsrldqRegImm8", []int64{1, 8}, []byte{0x66, 0x0F, 0x73, 0xD9, 0x08}},
	{"PsllqRegImm8", []int64{1, 8}, []byte{0x66, 0x0F, 0x73, 0xF1, 0x08}},
	{"PsrldRegImm8", []int64{1, 7}, []byte{0x66, 0x0F, 0x72, 0xD1, 0x07}},
	{"PslldRegImm8", []int64{1, 12}, []byte{0x66, 0x0F, 0x72, 0xF1, 0x0C}},
	{"PslldqRegImm8", []int64{9, 8}, []byte{0x66, 0x41, 0x0F, 0x73, 0xF9, 0x08}},
	{"PinsrqXmmRegImm8", []int64{1, 0, 1}, []byte{0x66, 0x48, 0x0F, 0x3A, 0x22, 0xC8, 0x01}},
	{"PinsrqXmmRegImm8", []int64{9, 10, 1}, []byte{0x66, 0x4D, 0x0F, 0x3A, 0x22, 0xCA, 0x01}},
	{"PextrqRegXmmImm8", []int64{0, 1, 1}, []byte{0x66, 0x48, 0x0F, 0x3A, 0x16, 0xC8, 0x01}},
	{"PextrqRegXmmImm8", []int64{10, 9, 1}, []byte{0x66, 0x4D, 0x0F, 0x3A, 0x16, 0xCA, 0x01}},
	// The shuffles, the AES rounds, pclmulqdq, the SHA-256 instructions and cpuid, from the SDM's encodings: of xmm1 and
	// xmm2, and of xmm9 and xmm10 where a REX prefix comes between the mandatory prefix and the opcode.
	{"PshufdRegRegImm8", []int64{1, 2, 0x1B}, []byte{0x66, 0x0F, 0x70, 0xCA, 0x1B}},
	{"PshufdRegRegImm8", []int64{9, 10, 0x1B}, []byte{0x66, 0x45, 0x0F, 0x70, 0xCA, 0x1B}},
	{"PalignrRegRegImm8", []int64{1, 2, 8}, []byte{0x66, 0x0F, 0x3A, 0x0F, 0xCA, 0x08}},
	{"PblendwRegRegImm8", []int64{1, 2, 0xF0}, []byte{0x66, 0x0F, 0x3A, 0x0E, 0xCA, 0xF0}},
	{"AesencRegReg", []int64{1, 2}, []byte{0x66, 0x0F, 0x38, 0xDC, 0xCA}},
	{"AesencRegReg", []int64{9, 10}, []byte{0x66, 0x45, 0x0F, 0x38, 0xDC, 0xCA}},
	{"AesenclastRegReg", []int64{1, 2}, []byte{0x66, 0x0F, 0x38, 0xDD, 0xCA}},
	{"AesdecRegReg", []int64{1, 2}, []byte{0x66, 0x0F, 0x38, 0xDE, 0xCA}},
	{"AesdeclastRegReg", []int64{1, 2}, []byte{0x66, 0x0F, 0x38, 0xDF, 0xCA}},
	{"AesimcRegReg", []int64{1, 2}, []byte{0x66, 0x0F, 0x38, 0xDB, 0xCA}},
	{"PclmulqdqRegRegImm8", []int64{1, 2, 0x11}, []byte{0x66, 0x0F, 0x3A, 0x44, 0xCA, 0x11}},
	{"Sha256rnds2RegReg", []int64{1, 2}, []byte{0x0F, 0x38, 0xCB, 0xCA}},
	{"Sha256rnds2RegReg", []int64{9, 10}, []byte{0x45, 0x0F, 0x38, 0xCB, 0xCA}},
	{"Sha256msg1RegReg", []int64{1, 2}, []byte{0x0F, 0x38, 0xCC, 0xCA}},
	{"Sha256msg2RegReg", []int64{1, 2}, []byte{0x0F, 0x38, 0xCD, 0xCA}},
	{"Sha1rnds4RegRegImm8", []int64{1, 2, 3}, []byte{0x0F, 0x3A, 0xCC, 0xCA, 0x03}},
	{"Sha1rnds4RegRegImm8", []int64{9, 10, 0}, []byte{0x45, 0x0F, 0x3A, 0xCC, 0xCA, 0x00}},
	{"Sha1nexteRegReg", []int64{1, 2}, []byte{0x0F, 0x38, 0xC8, 0xCA}},
	{"Sha1nexteRegReg", []int64{9, 10}, []byte{0x45, 0x0F, 0x38, 0xC8, 0xCA}},
	{"Sha1msg1RegReg", []int64{1, 2}, []byte{0x0F, 0x38, 0xC9, 0xCA}},
	{"Sha1msg2RegReg", []int64{1, 2}, []byte{0x0F, 0x38, 0xCA, 0xCA}},
	{"Cpuid", nil, []byte{0x0F, 0xA2}},
	{"RepeCmpsb", nil, []byte{0xF3, 0xA6}},
	{"StoreBaseDispImm8", []int64{6, 0, '-'}, []byte{0xC6, 0x06, '-'}},
	{"StoreBaseDispImm32", []int64{6, 0, -2}, []byte{0x48, 0xC7, 0x06, 0xFE, 0xFF, 0xFF, 0xFF}},
	{"StoreBaseDispImm32", []int64{5, -8, 0}, []byte{0x48, 0xC7, 0x45, 0xF8, 0x00, 0x00, 0x00, 0x00}},
	{"StoreBaseDispImm32", []int64{12, 0x100, 1}, []byte{0x49, 0xC7, 0x84, 0x24, 0x00, 0x01, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00}},
	{"PushImm32", []int64{24}, []byte{0x68, 0x18, 0x00, 0x00, 0x00}},
	{"PushImm32", []int64{-1}, []byte{0x68, 0xFF, 0xFF, 0xFF, 0xFF}},
	{"SubRegImm32", []int64{4, 0}, []byte{0x48, 0x81, 0xEC, 0, 0, 0, 0}},
	{"CallReg", []int64{0}, []byte{0xFF, 0xD0}},
	{"CallReg", []int64{11}, []byte{0x41, 0xFF, 0xD3}},
	// The SSE2 forms, as the Intel manual encodes them: xmm registers in the reg and r/m fields, xmm8 to xmm15 by REX.R
	// and REX.B, and the mandatory prefix before REX.
	{"MovapsRegReg", []int64{1, 2}, []byte{0x0F, 0x28, 0xCA}},
	{"MovapsRegReg", []int64{9, 0}, []byte{0x44, 0x0F, 0x28, 0xC8}},
	{"MovapsRegReg", []int64{0, 15}, []byte{0x41, 0x0F, 0x28, 0xC7}},
	{"XorpsRegReg", []int64{0, 1}, []byte{0x0F, 0x57, 0xC1}},
	{"XorpsRegReg", []int64{8, 8}, []byte{0x45, 0x0F, 0x57, 0xC0}},
	{"AddsdRegReg", []int64{0, 1}, []byte{0xF2, 0x0F, 0x58, 0xC1}},
	{"AddsdRegReg", []int64{10, 3}, []byte{0xF2, 0x44, 0x0F, 0x58, 0xD3}},
	{"SubsdRegReg", []int64{2, 9}, []byte{0xF2, 0x41, 0x0F, 0x5C, 0xD1}},
	{"MulsdRegReg", []int64{0, 1}, []byte{0xF2, 0x0F, 0x59, 0xC1}},
	{"DivsdRegReg", []int64{7, 8}, []byte{0xF2, 0x41, 0x0F, 0x5E, 0xF8}},
	{"SqrtsdRegReg", []int64{1, 0}, []byte{0xF2, 0x0F, 0x51, 0xC8}},
	{"UcomisdRegReg", []int64{0, 1}, []byte{0x66, 0x0F, 0x2E, 0xC1}},
	{"UcomisdRegReg", []int64{12, 3}, []byte{0x66, 0x44, 0x0F, 0x2E, 0xE3}},
	{"RoundsdRegRegImm8", []int64{0, 1, 1}, []byte{0x66, 0x0F, 0x3A, 0x0B, 0xC1, 0x01}},
	{"RoundsdRegRegImm8", []int64{9, 10, 9}, []byte{0x66, 0x45, 0x0F, 0x3A, 0x0B, 0xCA, 0x09}},
	{"Cvtsi2sdRegReg", []int64{0, 0}, []byte{0xF2, 0x48, 0x0F, 0x2A, 0xC0}},
	{"Cvtsi2sdRegReg", []int64{9, 12}, []byte{0xF2, 0x4D, 0x0F, 0x2A, 0xCC}},
	{"Cvttsd2siRegReg", []int64{0, 0}, []byte{0xF2, 0x48, 0x0F, 0x2C, 0xC0}},
	{"Cvttsd2siRegReg", []int64{10, 11}, []byte{0xF2, 0x4D, 0x0F, 0x2C, 0xD3}},
	{"MovqXmmReg", []int64{0, 0}, []byte{0x66, 0x48, 0x0F, 0x6E, 0xC0}},
	{"MovqXmmReg", []int64{9, 1}, []byte{0x66, 0x4C, 0x0F, 0x6E, 0xC9}},
	{"MovqRegXmm", []int64{1, 0}, []byte{0x66, 0x48, 0x0F, 0x7E, 0xC1}},
	{"MovqRegXmm", []int64{8, 15}, []byte{0x66, 0x4D, 0x0F, 0x7E, 0xF8}},
	{"MovsdRegBaseDisp", []int64{0, 1, 0}, []byte{0xF2, 0x0F, 0x10, 0x01}},
	{"MovsdRegBaseDisp", []int64{1, 5, -8}, []byte{0xF2, 0x0F, 0x10, 0x4D, 0xF8}},
	{"MovsdRegBaseDisp", []int64{8, 12, 16}, []byte{0xF2, 0x45, 0x0F, 0x10, 0x44, 0x24, 0x10}},
	{"MovsdBaseDispReg", []int64{5, -16, 2}, []byte{0xF2, 0x0F, 0x11, 0x55, 0xF0}},
	{"MovsdBaseDispReg", []int64{13, 0, 9}, []byte{0xF2, 0x45, 0x0F, 0x11, 0x4D, 0x00}},
	{"MovsdRegBaseIndex8Disp", []int64{0, 1, 2, 0}, []byte{0xF2, 0x0F, 0x10, 0x04, 0xD1}},
	{"MovsdRegBaseIndex8Disp", []int64{9, 13, 12, 0}, []byte{0xF2, 0x47, 0x0F, 0x10, 0x4C, 0xE5, 0x00}},
	{"MovsdBaseIndex8DispReg", []int64{0, 1, 8, 1}, []byte{0xF2, 0x0F, 0x11, 0x4C, 0xC8, 0x08}},
	{"MovsdRegRip", []int64{3, 0}, []byte{0xF2, 0x0F, 0x10, 0x1D, 0x00, 0x00, 0x00, 0x00}},
	{"MovapsRegRip", []int64{3, 0}, []byte{0x0F, 0x28, 0x1D, 0x00, 0x00, 0x00, 0x00}},
	{"MovapsRegRip", []int64{12, 0}, []byte{0x44, 0x0F, 0x28, 0x25, 0x00, 0x00, 0x00, 0x00}},
	{"MovupsBaseDispReg", []int64{5, -32, 6}, []byte{0x0F, 0x11, 0x75, 0xE0}},
	{"MovupsBaseDispReg", []int64{5, -256, 15}, []byte{0x44, 0x0F, 0x11, 0xBD, 0x00, 0xFF, 0xFF, 0xFF}},
	{"MovupsRegBaseDisp", []int64{6, 5, -32}, []byte{0x0F, 0x10, 0x75, 0xE0}},
	// The atomic forms and the read of the thread's context, as the Intel manual encodes them.
	{"LockXaddBaseDispReg", []int64{1, 0, 0}, []byte{0xF0, 0x48, 0x0F, 0xC1, 0x01}},
	{"LockXaddBaseDispReg", []int64{12, 8, 9}, []byte{0xF0, 0x4D, 0x0F, 0xC1, 0x4C, 0x24, 0x08}},
	{"XchgBaseDispReg", []int64{1, 0, 0}, []byte{0x48, 0x87, 0x01}},
	{"XchgBaseDispReg", []int64{13, 0, 2}, []byte{0x49, 0x87, 0x55, 0x00}},
	{"LockCmpxchgBaseDispReg", []int64{1, 0, 2}, []byte{0xF0, 0x48, 0x0F, 0xB1, 0x11}},
	{"Pause", nil, []byte{0xF3, 0x90}},
	{"LoadRegGsBaseDisp", []int64{0, 1, 0x1480}, []byte{0x65, 0x48, 0x8B, 0x81, 0x80, 0x14, 0x00, 0x00}},
	{"LoadRegGsBaseDisp", []int64{9, 0, 0}, []byte{0x65, 0x4C, 0x8B, 0x08}},
	{"LoadRegFsBaseDisp", []int64{0, 1, 0}, []byte{0x64, 0x48, 0x8B, 0x01}},
	{"LoadRegFsBaseDisp", []int64{9, 0, 8}, []byte{0x64, 0x4C, 0x8B, 0x48, 0x08}},
	{"StoreGsBaseDispReg", []int64{11, 8, 0}, []byte{0x65, 0x49, 0x89, 0x43, 0x08}},
	{"StoreGsBaseDispReg", []int64{11, 0x1478, 0}, []byte{0x65, 0x49, 0x89, 0x83, 0x78, 0x14, 0x00, 0x00}},
	{"Pushfq", nil, []byte{0x9C}},
	{"Popfq", nil, []byte{0x9D}},
	{"Syscall", nil, []byte{0x0F, 0x05}},
	// The indexed forms, as LLVM's assembler encodes them: an index, a base whose low bits are rbp's or rsp's, extended
	// registers and the three lengths of displacement.
	{"LoadRegBaseIndex8Disp", []int64{0, 1, 2, 0}, []byte{0x48, 0x8B, 0x04, 0xD1}},
	{"LoadRegBaseIndex8Disp", []int64{9, 13, 12, 0}, []byte{0x4F, 0x8B, 0x4C, 0xE5, 0x00}},
	{"LoadRegBaseIndex8Disp", []int64{0, 5, 1, 16}, []byte{0x48, 0x8B, 0x44, 0xCD, 0x10}},
	{"LoadRegBaseIndex8Disp", []int64{3, 8, 15, 0x1000}, []byte{0x4B, 0x8B, 0x9C, 0xF8, 0x00, 0x10, 0x00, 0x00}},
	{"LoadRegBaseIndex8Disp", []int64{2, 4, 0, -8}, []byte{0x48, 0x8B, 0x54, 0xC4, 0xF8}},
	{"LeaRegBaseIndex8Disp", []int64{11, 4, 8, 8}, []byte{0x4E, 0x8D, 0x5C, 0xC4, 0x08}},
	{"LeaRegBaseIndex8Disp", []int64{0, 1, 2, 0}, []byte{0x48, 0x8D, 0x04, 0xD1}},
	{"LeaRegBaseIndex1Disp", []int64{0, 1, 2, 0}, []byte{0x48, 0x8D, 0x04, 0x11}},
	{"MovzxRegByteBaseIndex1Disp", []int64{0, 1, 2, 8}, []byte{0x48, 0x0F, 0xB6, 0x44, 0x11, 0x08}},
	{"MovzxRegByteBaseIndex1Disp", []int64{10, 12, 15, 0}, []byte{0x4F, 0x0F, 0xB6, 0x14, 0x3C}},
	{"MovzxRegByteBaseIndex1Disp", []int64{1, 13, 0, 0}, []byte{0x49, 0x0F, 0xB6, 0x4C, 0x05, 0x00}},
	{"StoreBaseIndex8DispReg", []int64{0, 3, 0, 14}, []byte{0x4C, 0x89, 0x34, 0xD8}},
	{"StoreBaseIndex8DispReg", []int64{5, 9, -129, 1}, []byte{0x4A, 0x89, 0x8C, 0xCD, 0x7F, 0xFF, 0xFF, 0xFF}},
	{"StoreBaseIndex1DispReg8", []int64{7, 6, 0, 6}, []byte{0x40, 0x88, 0x34, 0x37}},
	{"StoreBaseIndex1DispReg8", []int64{8, 0, 1, 1}, []byte{0x41, 0x88, 0x4C, 0x00, 0x01}},
	{"StoreBaseIndex1DispReg8", []int64{3, 12, 200, 15}, []byte{0x46, 0x88, 0xBC, 0x23, 0xC8, 0x00, 0x00, 0x00}},
	// The forms instruction selection added after the assembler was removed, as the Intel manual encodes them and LLVM's
	// disassembler reads them back: or and xor with an immediate, imul with an immediate, the shifts by a constant, the
	// forms with a memory operand, the 32-bit zeroing xor and leave.
	{"OrRegImm8", []int64{0, 1}, []byte{0x48, 0x83, 0xC8, 0x01}},
	{"OrRegImm8", []int64{12, -2}, []byte{0x49, 0x83, 0xCC, 0xFE}},
	{"OrRegImm32", []int64{1, 0x12345}, []byte{0x48, 0x81, 0xC9, 0x45, 0x23, 0x01, 0x00}},
	{"XorRegImm8", []int64{3, 127}, []byte{0x48, 0x83, 0xF3, 0x7F}},
	{"XorRegImm32", []int64{8, -256}, []byte{0x49, 0x81, 0xF0, 0x00, 0xFF, 0xFF, 0xFF}},
	{"ImulRegRegImm8", []int64{0, 1, 5}, []byte{0x48, 0x6B, 0xC1, 0x05}},
	{"ImulRegRegImm8", []int64{9, 12, -3}, []byte{0x4D, 0x6B, 0xCC, 0xFD}},
	{"ImulRegRegImm32", []int64{2, 13, 1000}, []byte{0x49, 0x69, 0xD5, 0xE8, 0x03, 0x00, 0x00}},
	{"ImulRegRegImm32", []int64{5, 4, -70000}, []byte{0x48, 0x69, 0xEC, 0x90, 0xEE, 0xFE, 0xFF}},
	{"ShlRegImm8", []int64{0, 3}, []byte{0x48, 0xC1, 0xE0, 0x03}},
	{"ShlRegImm8", []int64{13, 63}, []byte{0x49, 0xC1, 0xE5, 0x3F}},
	{"ShrRegImm8", []int64{1, 1}, []byte{0x48, 0xC1, 0xE9, 0x01}},
	{"ShrRegImm8", []int64{15, 32}, []byte{0x49, 0xC1, 0xEF, 0x20}},
	{"CmpRegBaseDisp", []int64{1, 3, 0}, []byte{0x48, 0x3B, 0x0B}},
	{"CmpRegBaseDisp", []int64{9, 13, 8}, []byte{0x4D, 0x3B, 0x4D, 0x08}},
	{"CmpRegBaseDisp", []int64{0, 4, 16}, []byte{0x48, 0x3B, 0x44, 0x24, 0x10}},
	{"CmpRegBaseDisp", []int64{10, 0, 0x1000}, []byte{0x4C, 0x3B, 0x90, 0x00, 0x10, 0x00, 0x00}},
	{"LoadRegBaseIndex1Disp", []int64{0, 1, 2, 0}, []byte{0x48, 0x8B, 0x04, 0x11}},
	{"LoadRegBaseIndex1Disp", []int64{9, 13, 12, 0}, []byte{0x4F, 0x8B, 0x4C, 0x25, 0x00}},
	{"LoadRegBaseIndex1Disp", []int64{3, 4, 5, 16}, []byte{0x48, 0x8B, 0x5C, 0x2C, 0x10}},
	{"StoreBaseIndex1DispReg", []int64{0, 3, 0, 14}, []byte{0x4C, 0x89, 0x34, 0x18}},
	{"StoreBaseIndex1DispReg", []int64{5, 9, -129, 1}, []byte{0x4A, 0x89, 0x8C, 0x0D, 0x7F, 0xFF, 0xFF, 0xFF}},
	{"XorReg32Reg32", []int64{0, 0}, []byte{0x31, 0xC0}},
	{"XorReg32Reg32", []int64{7, 7}, []byte{0x31, 0xFF}},
	{"XorReg32Reg32", []int64{9, 9}, []byte{0x45, 0x31, 0xC9}},
	{"Leave", nil, []byte{0xC9}},
	// The one-operand signed multiply, which gives the high word of a product in rdx.
	{"ImulReg", []int64{1}, []byte{0x48, 0xF7, 0xE9}},
	{"ImulReg", []int64{11}, []byte{0x49, 0xF7, 0xEB}},
	// A byte swap, whose register is in the opcode's last byte.
	{"BswapReg", []int64{0}, []byte{0x48, 0x0F, 0xC8}},
	{"BswapReg", []int64{12}, []byte{0x49, 0x0F, 0xCC}},
	// bswap eax; bswap r12d.
	{"Bswap32Reg", []int64{0}, []byte{0x0F, 0xC8}},
	{"Bswap32Reg", []int64{12}, []byte{0x41, 0x0F, 0xCC}},
	// rol rax, 16; rol r12, 7; rol eax, 16; rol r12d, 7.
	{"RolRegImm8", []int64{0, 16}, []byte{0x48, 0xC1, 0xC0, 0x10}},
	{"RolRegImm8", []int64{12, 7}, []byte{0x49, 0xC1, 0xC4, 0x07}},
	{"Rol32RegImm8", []int64{0, 16}, []byte{0xC1, 0xC0, 0x10}},
	// rol ax, 8; rol r12w, 8.
	{"Rol16RegImm8", []int64{0, 8}, []byte{0x66, 0xC1, 0xC0, 0x08}},
	{"Rol16RegImm8", []int64{12, 8}, []byte{0x66, 0x41, 0xC1, 0xC4, 0x08}},
	{"AdcRegReg", []int64{0, 1}, []byte{0x48, 0x11, 0xC8}},
	{"AdcRegReg", []int64{9, 12}, []byte{0x4D, 0x11, 0xE1}},
	{"SbbRegReg", []int64{0, 1}, []byte{0x48, 0x19, 0xC8}},
	{"Rol32RegImm8", []int64{12, 7}, []byte{0x41, 0xC1, 0xC4, 0x07}},
	// add eax, ecx; add r12d, r9d.
	{"Add32RegReg", []int64{0, 1}, []byte{0x01, 0xC8}},
	{"Add32RegReg", []int64{12, 9}, []byte{0x45, 0x01, 0xCC}},
	// The count of trailing zeros, whose mandatory prefix comes before REX.
	{"TzcntRegReg", []int64{0, 1}, []byte{0xF3, 0x48, 0x0F, 0xBC, 0xC1}},
	{"TzcntRegReg", []int64{9, 12}, []byte{0xF3, 0x4D, 0x0F, 0xBC, 0xCC}},
	{"TzcntRegReg", []int64{2, 15}, []byte{0xF3, 0x49, 0x0F, 0xBC, 0xD7}},
	// The conditional move, whose condition is added to its second opcode byte.
	{"CmovccRegReg", []int64{0xC, 0, 1}, []byte{0x48, 0x0F, 0x4C, 0xC1}},
	{"CmovccRegReg", []int64{0x2, 9, 12}, []byte{0x4D, 0x0F, 0x42, 0xCC}},
	{"CmovccRegReg", []int64{0x4, 2, 15}, []byte{0x49, 0x0F, 0x44, 0xD7}},
	// The search of bytes and xgetbv, as LLVM's assembler encodes them (clang 22): pcmpeqb xmm1, xmm2; xmm9, xmm10; xmm1,
	// xmm9; xmm9, xmm2; pmovmskb eax, xmm1; r9d, xmm10; eax, xmm9; r12d, xmm1; ebx, xmm0; xgetbv.
	{"PcmpeqbRegReg", []int64{1, 2}, []byte{0x66, 0x0F, 0x74, 0xCA}},
	{"PcmpeqbRegReg", []int64{9, 10}, []byte{0x66, 0x45, 0x0F, 0x74, 0xCA}},
	{"PcmpeqbRegReg", []int64{1, 9}, []byte{0x66, 0x41, 0x0F, 0x74, 0xC9}},
	{"PcmpeqbRegReg", []int64{9, 2}, []byte{0x66, 0x44, 0x0F, 0x74, 0xCA}},
	{"PmovmskbRegXmm", []int64{0, 1}, []byte{0x66, 0x0F, 0xD7, 0xC1}},
	{"PmovmskbRegXmm", []int64{9, 10}, []byte{0x66, 0x45, 0x0F, 0xD7, 0xCA}},
	{"PmovmskbRegXmm", []int64{0, 9}, []byte{0x66, 0x41, 0x0F, 0xD7, 0xC1}},
	{"PmovmskbRegXmm", []int64{12, 1}, []byte{0x66, 0x44, 0x0F, 0xD7, 0xE1}},
	{"PmovmskbRegXmm", []int64{3, 0}, []byte{0x66, 0x0F, 0xD7, 0xD8}},
	{"Xgetbv", nil, []byte{0x0F, 0x01, 0xD0}},
	// The VEX forms, as LLVM's assembler encodes them (clang 22) and its disassembler reads them back: the three-byte
	// prefix of every BMI form (the maps 0F38 and 0F3A have no two-byte one), the registers r8 and up in each of the reg,
	// r/m and vvvv fields, VEX.W for the 64-bit forms, and the two-byte prefix of the 0F map where the registers allow it.
	// rorx rax, rcx, 7; r9, r12, 63; rax, r8, 1; r13, rbx, 33; and the 32-bit forms eax, ecx, 7; r9d, r12d, 31; r10d, edx, 5.
	{"RorxRegRegImm8", []int64{0, 1, 7}, []byte{0xC4, 0xE3, 0xFB, 0xF0, 0xC1, 0x07}},
	{"RorxRegRegImm8", []int64{9, 12, 63}, []byte{0xC4, 0x43, 0xFB, 0xF0, 0xCC, 0x3F}},
	{"RorxRegRegImm8", []int64{0, 8, 1}, []byte{0xC4, 0xC3, 0xFB, 0xF0, 0xC0, 0x01}},
	{"RorxRegRegImm8", []int64{13, 3, 33}, []byte{0xC4, 0x63, 0xFB, 0xF0, 0xEB, 0x21}},
	{"Rorx32RegRegImm8", []int64{0, 1, 7}, []byte{0xC4, 0xE3, 0x7B, 0xF0, 0xC1, 0x07}},
	{"Rorx32RegRegImm8", []int64{9, 12, 31}, []byte{0xC4, 0x43, 0x7B, 0xF0, 0xCC, 0x1F}},
	{"Rorx32RegRegImm8", []int64{10, 2, 5}, []byte{0xC4, 0x63, 0x7B, 0xF0, 0xD2, 0x05}},
	// shlx rax, rcx, rdx; r9, r12, r10; rax, r8, rdx; rcx, rbx, r15; eax, ecx, edx; r9d, r12d, r10d.
	{"ShlxRegRegReg", []int64{0, 1, 2}, []byte{0xC4, 0xE2, 0xE9, 0xF7, 0xC1}},
	{"ShlxRegRegReg", []int64{9, 12, 10}, []byte{0xC4, 0x42, 0xA9, 0xF7, 0xCC}},
	{"ShlxRegRegReg", []int64{0, 8, 2}, []byte{0xC4, 0xC2, 0xE9, 0xF7, 0xC0}},
	{"ShlxRegRegReg", []int64{1, 3, 15}, []byte{0xC4, 0xE2, 0x81, 0xF7, 0xCB}},
	{"Shlx32RegRegReg", []int64{0, 1, 2}, []byte{0xC4, 0xE2, 0x69, 0xF7, 0xC1}},
	{"Shlx32RegRegReg", []int64{9, 12, 10}, []byte{0xC4, 0x42, 0x29, 0xF7, 0xCC}},
	// shrx rax, rcx, rdx; r9, r12, r10; r14, rbx, rax; eax, ecx, edx; r9d, r12d, r10d.
	{"ShrxRegRegReg", []int64{0, 1, 2}, []byte{0xC4, 0xE2, 0xEB, 0xF7, 0xC1}},
	{"ShrxRegRegReg", []int64{9, 12, 10}, []byte{0xC4, 0x42, 0xAB, 0xF7, 0xCC}},
	{"ShrxRegRegReg", []int64{14, 3, 0}, []byte{0xC4, 0x62, 0xFB, 0xF7, 0xF3}},
	{"Shrx32RegRegReg", []int64{0, 1, 2}, []byte{0xC4, 0xE2, 0x6B, 0xF7, 0xC1}},
	{"Shrx32RegRegReg", []int64{9, 12, 10}, []byte{0xC4, 0x42, 0x2B, 0xF7, 0xCC}},
	// sarx rax, rcx, rdx; r9, r12, r10; rax, r8, r11; eax, ecx, edx; r9d, r12d, r10d.
	{"SarxRegRegReg", []int64{0, 1, 2}, []byte{0xC4, 0xE2, 0xEA, 0xF7, 0xC1}},
	{"SarxRegRegReg", []int64{9, 12, 10}, []byte{0xC4, 0x42, 0xAA, 0xF7, 0xCC}},
	{"SarxRegRegReg", []int64{0, 8, 11}, []byte{0xC4, 0xC2, 0xA2, 0xF7, 0xC0}},
	{"Sarx32RegRegReg", []int64{0, 1, 2}, []byte{0xC4, 0xE2, 0x6A, 0xF7, 0xC1}},
	{"Sarx32RegRegReg", []int64{9, 12, 10}, []byte{0xC4, 0x42, 0x2A, 0xF7, 0xCC}},
	// andn rax, rcx, rdx; r9, r12, r10; rax, r8, rdx; rax, rcx, r9; r15, rbx, rsi; eax, ecx, edx; r9d, r12d, r10d.
	{"AndnRegRegReg", []int64{0, 1, 2}, []byte{0xC4, 0xE2, 0xF0, 0xF2, 0xC2}},
	{"AndnRegRegReg", []int64{9, 12, 10}, []byte{0xC4, 0x42, 0x98, 0xF2, 0xCA}},
	{"AndnRegRegReg", []int64{0, 8, 2}, []byte{0xC4, 0xE2, 0xB8, 0xF2, 0xC2}},
	{"AndnRegRegReg", []int64{0, 1, 9}, []byte{0xC4, 0xC2, 0xF0, 0xF2, 0xC1}},
	{"AndnRegRegReg", []int64{15, 3, 6}, []byte{0xC4, 0x62, 0xE0, 0xF2, 0xFE}},
	{"Andn32RegRegReg", []int64{0, 1, 2}, []byte{0xC4, 0xE2, 0x70, 0xF2, 0xC2}},
	{"Andn32RegRegReg", []int64{9, 12, 10}, []byte{0xC4, 0x42, 0x18, 0xF2, 0xCA}},
	// vzeroupper; vpxor xmm1, xmm2, xmm3; xmm9, xmm10, xmm11; xmm1, xmm9, xmm2; xmm9, xmm1, xmm2; xmm0, xmm15, xmm0.
	{"Vzeroupper", nil, []byte{0xC5, 0xF8, 0x77}},
	{"VpxorRegRegReg", []int64{1, 2, 3}, []byte{0xC5, 0xE9, 0xEF, 0xCB}},
	{"VpxorRegRegReg", []int64{9, 10, 11}, []byte{0xC4, 0x41, 0x29, 0xEF, 0xCB}},
	{"VpxorRegRegReg", []int64{1, 9, 2}, []byte{0xC5, 0xB1, 0xEF, 0xCA}},
	{"VpxorRegRegReg", []int64{9, 1, 2}, []byte{0xC5, 0x71, 0xEF, 0xCA}},
	{"VpxorRegRegReg", []int64{0, 15, 0}, []byte{0xC5, 0x81, 0xEF, 0xC0}},
	// vmovups xmm1, [rax+rcx]; xmm1, [r13+r12+0x10]; xmm9, [rax+r9+0x1000]; xmm3, [rbp+rsi]; xmm9, [rbx+r10]; xmm2, [r8+rdi-8].
	{"VmovupsRegBaseIndex1Disp", []int64{1, 0, 1, 0}, []byte{0xC5, 0xF8, 0x10, 0x0C, 0x08}},
	{"VmovupsRegBaseIndex1Disp", []int64{1, 13, 12, 0x10}, []byte{0xC4, 0x81, 0x78, 0x10, 0x4C, 0x25, 0x10}},
	{"VmovupsRegBaseIndex1Disp", []int64{9, 0, 9, 0x1000}, []byte{0xC4, 0x21, 0x78, 0x10, 0x8C, 0x08, 0x00, 0x10, 0x00, 0x00}},
	{"VmovupsRegBaseIndex1Disp", []int64{3, 5, 6, 0}, []byte{0xC5, 0xF8, 0x10, 0x5C, 0x35, 0x00}},
	{"VmovupsRegBaseIndex1Disp", []int64{9, 3, 10, 0}, []byte{0xC4, 0x21, 0x78, 0x10, 0x0C, 0x13}},
	{"VmovupsRegBaseIndex1Disp", []int64{2, 8, 7, -8}, []byte{0xC4, 0xC1, 0x78, 0x10, 0x54, 0x38, 0xF8}},
	// vmovups xmm1, [rax]; xmm1, [rsp+16]; xmm9, [rbp-32]; xmm1, [r9+0x1000]; xmm9, [r13]; xmm2, [r12+8].
	{"VmovupsRegBaseDisp", []int64{1, 0, 0}, []byte{0xC5, 0xF8, 0x10, 0x08}},
	{"VmovupsRegBaseDisp", []int64{1, 4, 16}, []byte{0xC5, 0xF8, 0x10, 0x4C, 0x24, 0x10}},
	{"VmovupsRegBaseDisp", []int64{9, 5, -32}, []byte{0xC5, 0x78, 0x10, 0x4D, 0xE0}},
	{"VmovupsRegBaseDisp", []int64{1, 9, 0x1000}, []byte{0xC4, 0xC1, 0x78, 0x10, 0x89, 0x00, 0x10, 0x00, 0x00}},
	{"VmovupsRegBaseDisp", []int64{9, 13, 0}, []byte{0xC4, 0x41, 0x78, 0x10, 0x4D, 0x00}},
	{"VmovupsRegBaseDisp", []int64{2, 12, 8}, []byte{0xC4, 0xC1, 0x78, 0x10, 0x54, 0x24, 0x08}},
	// The fill between functions and the nops before a loop's head, as the Intel manual lists the recommended nop of each
	// length (vol. 2B, NOP).
	{"Int3", nil, []byte{0xCC}},
	{"Nop1", nil, []byte{0x90}},
	{"Nop2", nil, []byte{0x66, 0x90}},
	{"Nop3", nil, []byte{0x0F, 0x1F, 0x00}},
	{"Nop4", nil, []byte{0x0F, 0x1F, 0x40, 0x00}},
	{"Nop5", nil, []byte{0x0F, 0x1F, 0x44, 0x00, 0x00}},
	{"Nop6", nil, []byte{0x66, 0x0F, 0x1F, 0x44, 0x00, 0x00}},
	{"Nop7", nil, []byte{0x0F, 0x1F, 0x80, 0x00, 0x00, 0x00, 0x00}},
	{"Nop8", nil, []byte{0x0F, 0x1F, 0x84, 0x00, 0x00, 0x00, 0x00, 0x00}},
	{"Nop9", nil, []byte{0x66, 0x0F, 0x1F, 0x84, 0x00, 0x00, 0x00, 0x00, 0x00}},
}

func immediateSpread(k kind) []int64 {
	switch k {
	case kindImm8:
		return imm8Spread
	case kindImm32:
		return immSpread
	case kindImm32U:
		return imm32USpread
	case kindImm64:
		return append(append([]int64{}, imm64Spread...), immSpread...)
	default:
		panic(fmt.Sprintf("kind %d has no spread", k))
	}
}

// goldenFile holds the bytes that the Go compiler's assembler wrote for every encoding these tests compare the table
// with, captured from it before it was removed: a line is a key, " = " and the bytes in hex. The table was proved
// against that assembler, and stays proved against what it wrote.
const goldenFile = "../../../self/backend/testdata/x64.golden"

// branchPads are the bytes put between a label and a branch back to it.
var branchPads = []int{0, 1, 5, 127, 128, 1000, 70000}

func formKey(name string, vals []int64) string     { return fmt.Sprintf("form %s %v", name, vals) }
func choiceKey(name string, vals []int64) string   { return fmt.Sprintf("choice %s %v", name, vals) }
func sequenceKey(name string, vals []int64) string { return fmt.Sprintf("sequence %s %v", name, vals) }
func branchKey(name string, pad int, cc int64) string {
	return fmt.Sprintf("branch %s pad %d cc %d", name, pad, cc)
}
func selfKey(call string) string { return "self " + call }

// readGolden is the golden file, by key.
func readGolden(t *testing.T) map[string][]byte {
	t.Helper()
	data, err := os.ReadFile(goldenFile)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for line := range strings.SplitSeq(strings.TrimRight(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n"), "\n") {
		key, text, ok := strings.Cut(line, " = ")
		if !ok {
			t.Fatalf("%s: %q is not a key, \" = \" and bytes", goldenFile, line)
		}
		b, err := hex.DecodeString(text)
		if err != nil {
			t.Fatalf("%s: %q: %v", goldenFile, line, err)
		}
		out[key] = b
	}
	return out
}

// against compares what the table encodes with what the assembler wrote, and counts the keys it used.
type against struct {
	t      *testing.T
	golden map[string][]byte
	used   map[string]bool
}

func (c *against) compare(key string, got []byte) {
	c.t.Helper()
	want, ok := c.golden[key]
	if !ok {
		c.t.Fatalf("%s holds nothing for %s: the assembler never wrote it, so the table cannot be proved there", goldenFile, key)
	}
	c.used[key] = true
	if !bytes.Equal(got, want) {
		c.t.Fatalf("%s: the table gives %x, the assembler wrote %x", key, got, want)
	}
}

func TestFormsEncodeAsTheAssemblerDid(t *testing.T) {
	check()
	c := &against{t: t, golden: readGolden(t), used: map[string]bool{}}
	tested := map[string]bool{}
	for _, f := range forms {
		if !assembled[f.name] {
			continue
		}
		tested[f.name] = true
		n := 0
		product(spreads(f.operands), func(vals []int64) {
			n++
			c.compare(formKey(f.name, vals), refEncode(f, vals))
		})
		if n == 0 {
			t.Errorf("%s was tried with no values", f.name)
		}
	}
	for _, l := range literal {
		tested[l.form] = true
		if got := refEncode(formByName(l.form), l.vals); !bytes.Equal(got, l.want) {
			t.Errorf("%s: the table gives %x, the backend writes %x", l.form, got, l.want)
		}
	}
	// The twins are compared with LLVM's assembler (twinLiteral) and, all of them, with their legacy forms
	// (TestTwinsEncodeAsTheirLegacyForms).
	for _, f := range forms {
		if isTwin(f) {
			tested[f.name] = true
		}
	}
	// The 256-bit forms are compared with LLVM's assembler (wideLiteral) and, the twins' counterparts, with the twins
	// (TestWideTwinsEncodeAsTheirTwinsWithTheLengthBit).
	for _, l := range wideLiteral {
		tested[l.form] = true
	}
	for _, ch := range choices {
		picked := map[string]bool{}
		first := formByName(ch.alternatives[0])
		product(spreads(withoutImmediate(first.operands)), func(base []int64) {
			product([][]int64{immediateSpread(ch.immediateKind())}, func(imm []int64) {
				vals := append(append([]int64{}, base...), imm[0])
				f := refChoose(ch, vals)
				picked[f.name] = true
				c.compare(choiceKey(ch.name, vals), refEncode(f, vals))
			})
		})
		for _, name := range ch.alternatives {
			tested[name] = true
			if !picked[name] {
				t.Errorf("no value picked %s in choice %s", name, ch.name)
			}
		}
	}
	for _, s := range sequences {
		for _, st := range s.steps {
			tested[st.form] = true
		}
		product(spreads(s.operands), func(vals []int64) {
			c.compare(sequenceKey(s.name, vals), refSequence(s, vals))
		})
	}
	for _, f := range forms {
		if !tested[f.name] && !isBranch(f) && !neverWritten(f) {
			t.Errorf("form %s is compared with nothing", f.name)
		}
	}
	// A branch to a label that is bound is written relative to the end of its own field, whatever came before it.
	for _, pad := range branchPads {
		for _, f := range forms {
			if !isBranch(f) || neverWritten(f) {
				continue
			}
			ccs := []int64{0}
			if hasKind(f, kindCond) {
				ccs = condSpread
			}
			for _, cc := range ccs {
				var vals []int64
				if hasKind(f, kindCond) {
					vals = append(vals, cc)
				}
				vals = append(vals, int64(-(pad + len(f.opcode) + rel32Bytes)))
				c.compare(branchKey(f.name, pad, cc), refEncode(f, vals))
			}
		}
	}
	for _, call := range selfChecks {
		c.used[selfKey(call)] = true
	}
	for key := range c.golden {
		if !c.used[key] {
			t.Errorf("%s holds %s, which no test compares with: a form, a spread or a check changed since the assembler wrote it", goldenFile, key)
		}
	}
}

// assembled are the forms that the assembler made with a method of their own, and were compared with every value of
// their spreads.
var assembled = map[string]bool{
	"MovRegReg": true, "AddRegReg": true, "SubRegReg": true, "AndRegReg": true, "OrRegReg": true, "XorRegReg": true,
	"CmpRegReg": true, "TestRegReg": true, "ImulRegReg": true, "LoadRegBaseDisp": true, "StoreBaseDispReg": true,
	"LeaRegBaseDisp": true, "MovzxRegByteBaseDisp": true, "StoreBaseDispReg8": true, "MovzxRegWordBaseDisp": true,
	"LoadReg32BaseDisp": true, "StoreBaseDispReg16": true, "StoreBaseDispReg32": true, "NotReg": true, "NegReg": true,
	"MulReg": true, "DivReg": true, "IdivReg": true, "Cqo": true, "ShlRegCl": true, "ShrRegCl": true, "SarRegCl": true,
	"SarRegImm8": true, "PushReg": true, "PopReg": true, "Ret": true, "RepMovsb": true, "RepStosq": true,
	"LeaRegRip": true, "LoadRegRip": true, "StoreRipReg": true, "CallRip": true,
}

// selfChecks are encodings that self/backend/pe.maxtest checks the generated Maxon against, so that the Maxon is proved through
// these bytes against what the assembler wrote.
var selfChecks = []string{
	"movRegReg rax, rcx",
	"movRegReg r9, r12",
	"addRegReg rbx, r15",
	"loadRegBaseDisp rax, rsp, 8",
	"loadRegBaseDisp rax, rbp, 0",
	"loadRegBaseDisp r13, r13, -129",
	"storeBaseDispReg r12, 256, rax",
	"storeBaseDispReg8 rax, 0, rcx",
	"storeBaseDispReg8 rax, 0, rsi",
	"storeBaseDispReg8 r8, 0, r12",
	"movRegImm rax, 5",
	"movRegImm rax, -1",
	"movRegImm r10, 1 shl 40",
	"movRegImm rax, i64.min",
	"addRegImm rsp, -16",
	"subRegImm rsp, 4096",
	"cmpRegImm r8, 127",
	"pushReg r14",
	"popReg rbx",
	"setccRax less",
	"cqo",
	"repStosq",
	"leaRegRip r11, 0",
	"callRip 0",
	"jmpRel32 patched back to its own start",
	"jmpRel32 patched past ten bytes",
}

// The golden encodings in self/backend/pe.maxtest are these, written as the expected hex of each call.
func TestGoldenBytesAreInTheSelfTest(t *testing.T) {
	source, err := os.ReadFile("../../../self/backend/pe.maxtest")
	if err != nil {
		t.Fatal(err)
	}
	golden := readGolden(t)
	for _, call := range selfChecks {
		want, ok := golden[selfKey(call)]
		if !ok {
			t.Fatalf("%s holds nothing for %s", goldenFile, selfKey(call))
		}
		if !strings.Contains(string(source), `"`+hex.EncodeToString(want)+`"`) {
			t.Errorf("self/backend/pe.maxtest has no check for %s, %x", call, want)
		}
	}
}

// selfLiterals are rows of literal whose bytes self/backend/pe.maxtest checks the generated Maxon against, the VEX prefix's
// three-byte and two-byte forms among them: the generated Maxon chooses between them at run time, as it does a REX prefix.
var selfLiterals = []struct {
	form string
	vals []int64
}{
	{"PcmpeqbRegReg", []int64{1, 9}},
	{"PmovmskbRegXmm", []int64{12, 1}},
	{"Xgetbv", nil},
	{"RorxRegRegImm8", []int64{9, 12, 63}},
	{"Rorx32RegRegImm8", []int64{10, 2, 5}},
	{"ShlxRegRegReg", []int64{0, 8, 2}},
	{"SarxRegRegReg", []int64{9, 12, 10}},
	{"AndnRegRegReg", []int64{15, 3, 6}},
	{"Vzeroupper", nil},
	{"VpxorRegRegReg", []int64{1, 9, 2}},
	{"VpxorRegRegReg", []int64{9, 10, 11}},
	{"VmovupsRegBaseIndex1Disp", []int64{1, 13, 12, 0x10}},
	{"VmovupsRegBaseDisp", []int64{9, 5, -32}},
	{"VaddsdRegRegReg", []int64{10, 3, 9}},
	{"VsqrtsdRegReg", []int64{9, 10}},
	{"VroundsdRegRegImm8", []int64{9, 10, 9}},
	{"Vcvtsi2sdRegReg", []int64{9, 12}},
	{"VpsrldRegRegImm8", []int64{0, 9, 25}},
	{"VpinsrqXmmRegRegImm8", []int64{1, 2, 9, 0}},
	{"VpalignrRegRegRegImm8", []int64{1, 2, 9, 12}},
	{"VpclmulqdqRegRegRegImm8", []int64{1, 9, 2, 0x10}},
	{"VmovapsRegReg", []int64{9, 0}},
	{"VpxorYmmRegRegReg", []int64{8, 9, 10}},
	{"VmovupsYmmRegBaseDisp", []int64{9, 5, -32}},
	{"Vperm2i128YmmRegRegRegImm8", []int64{9, 10, 11, 0x31}},
	{"VpblenddYmmRegRegRegImm8", []int64{1, 9, 2, 0x0F}},
	{"Vinserti128YmmRegRegRegImm8", []int64{1, 9, 2, 0}},
}

func TestLiteralBytesAreInTheSelfTest(t *testing.T) {
	source, err := os.ReadFile("../../../self/backend/pe.maxtest")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range selfLiterals {
		found := false
		for _, l := range append(append(slices.Clone(literal), twinLiteral...), wideLiteral...) {
			if l.form == c.form && fmt.Sprint(l.vals) == fmt.Sprint(c.vals) {
				found = true
				if !strings.Contains(string(source), `"`+hex.EncodeToString(l.want)+`"`) {
					t.Errorf("self/backend/pe.maxtest has no check for %s %v, %x", c.form, c.vals, l.want)
				}
			}
		}
		if !found {
			t.Errorf("literal has no row for %s %v", c.form, c.vals)
		}
	}
}

func isBranch(f form) bool { return hasKind(f, kindRel32) }

// neverWritten is whether the encoder writes nothing for a form: TableEntry names a successor of an indexed jump, whose
// table the encoder writes after the jump as doublewords of its own (self/backend/unit.maxon, writeTable).
func neverWritten(f form) bool { return f.name == "TableEntry" }
