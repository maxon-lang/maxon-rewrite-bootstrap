package x64table

import (
	"bytes"
	"testing"
)

// wideLiteral are the 256-bit forms (VEX.L = 1) with the bytes of LLVM's assembler (clang 22) for the same instruction, whose
// disassembler reads them back: the counterparts of the twins and the forms that AVX2 alone has (vperm2i128, vinserti128,
// vbroadcasti128, vpblendd). Each has the two-byte prefix where its registers and its
// map allow it and the three-byte one where an r/m, index or base register is r8 or above or the map is not 0F, a register of
// vvvv above r8, a memory operand with a SIB byte, an index and a rip-relative one. The registers are in the order of the form's
// parameters. The bytes of vpcmpeqb and vpmovmskb are those of `clang -cc1as -triple x86_64-pc-linux-gnu -show-encoding` for the
// instruction in Intel syntax.
var wideLiteral = []struct {
	form string
	vals []int64
	want []byte
}{
	{"VmovapsYmmRegReg", []int64{1, 2}, []byte{0xC5, 0xFC, 0x28, 0xCA}},
	{"VmovapsYmmRegReg", []int64{9, 0}, []byte{0xC5, 0x7C, 0x28, 0xC8}},
	{"VmovapsYmmRegReg", []int64{10, 11}, []byte{0xC4, 0x41, 0x7C, 0x28, 0xD3}},
	{"VmovupsYmmRegBaseDisp", []int64{1, 0, 16}, []byte{0xC5, 0xFC, 0x10, 0x48, 0x10}},
	{"VmovupsYmmRegBaseDisp", []int64{9, 5, -32}, []byte{0xC5, 0x7C, 0x10, 0x4D, 0xE0}},
	{"VmovupsYmmRegBaseDisp", []int64{2, 12, 0}, []byte{0xC4, 0xC1, 0x7C, 0x10, 0x14, 0x24}},
	{"VmovupsYmmBaseDispReg", []int64{0, 16, 1}, []byte{0xC5, 0xFC, 0x11, 0x48, 0x10}},
	{"VmovupsYmmBaseDispReg", []int64{5, -32, 9}, []byte{0xC5, 0x7C, 0x11, 0x4D, 0xE0}},
	{"VmovupsYmmRegBaseIndex1Disp", []int64{1, 13, 12, 0x10}, []byte{0xC4, 0x81, 0x7C, 0x10, 0x4C, 0x25, 0x10}},
	{"VmovupsYmmBaseIndex1DispReg", []int64{0, 1, 0x20, 9}, []byte{0xC5, 0x7C, 0x11, 0x4C, 0x08, 0x20}},
	{"VxorpsYmmRegRegReg", []int64{0, 1, 2}, []byte{0xC5, 0xF4, 0x57, 0xC2}},
	{"VxorpsYmmRegRegReg", []int64{8, 9, 10}, []byte{0xC4, 0x41, 0x34, 0x57, 0xC2}},
	{"VxorpsYmmRegRegReg", []int64{1, 9, 2}, []byte{0xC5, 0xB4, 0x57, 0xCA}},
	{"VpxorYmmRegRegReg", []int64{0, 1, 2}, []byte{0xC5, 0xF5, 0xEF, 0xC2}},
	{"VpxorYmmRegRegReg", []int64{8, 9, 10}, []byte{0xC4, 0x41, 0x35, 0xEF, 0xC2}},
	{"VpxorYmmRegRegReg", []int64{1, 9, 2}, []byte{0xC5, 0xB5, 0xEF, 0xCA}},
	{"VpandYmmRegRegReg", []int64{1, 2, 3}, []byte{0xC5, 0xED, 0xDB, 0xCB}},
	{"VpandYmmRegRegReg", []int64{9, 10, 11}, []byte{0xC4, 0x41, 0x2D, 0xDB, 0xCB}},
	{"VporYmmRegRegReg", []int64{1, 2, 3}, []byte{0xC5, 0xED, 0xEB, 0xCB}},
	{"VporYmmRegRegReg", []int64{1, 9, 2}, []byte{0xC5, 0xB5, 0xEB, 0xCA}},
	{"VpcmpeqbYmmRegRegReg", []int64{1, 2, 3}, []byte{0xC5, 0xED, 0x74, 0xCB}},
	{"VpcmpeqbYmmRegRegReg", []int64{9, 10, 11}, []byte{0xC4, 0x41, 0x2D, 0x74, 0xCB}},
	{"VpcmpeqbYmmRegRegReg", []int64{1, 9, 2}, []byte{0xC5, 0xB5, 0x74, 0xCA}},
	{"VpmovmskbYmmRegXmm", []int64{0, 1}, []byte{0xC5, 0xFD, 0xD7, 0xC1}},
	{"VpmovmskbYmmRegXmm", []int64{9, 10}, []byte{0xC4, 0x41, 0x7D, 0xD7, 0xCA}},
	{"VpmovmskbYmmRegXmm", []int64{0, 9}, []byte{0xC4, 0xC1, 0x7D, 0xD7, 0xC1}},
	{"VpmovmskbYmmRegXmm", []int64{12, 1}, []byte{0xC5, 0x7D, 0xD7, 0xE1}},
	{"VpmovmskbYmmRegXmm", []int64{3, 0}, []byte{0xC5, 0xFD, 0xD7, 0xD8}},
	{"VpadddYmmRegRegReg", []int64{1, 2, 3}, []byte{0xC5, 0xED, 0xFE, 0xCB}},
	{"VpadddYmmRegRegReg", []int64{9, 10, 11}, []byte{0xC4, 0x41, 0x2D, 0xFE, 0xCB}},
	{"VpaddqYmmRegRegReg", []int64{1, 2, 3}, []byte{0xC5, 0xED, 0xD4, 0xCB}},
	{"VpaddqYmmRegRegReg", []int64{1, 9, 2}, []byte{0xC5, 0xB5, 0xD4, 0xCA}},
	{"VpshufbYmmRegRegReg", []int64{1, 2, 3}, []byte{0xC4, 0xE2, 0x6D, 0x00, 0xCB}},
	{"VpshufbYmmRegRegReg", []int64{9, 10, 11}, []byte{0xC4, 0x42, 0x2D, 0x00, 0xCB}},
	{"VpshufbYmmRegRegReg", []int64{1, 2, 9}, []byte{0xC4, 0xC2, 0x6D, 0x00, 0xC9}},
	{"VpsrlqYmmRegRegImm8", []int64{1, 2, 5}, []byte{0xC5, 0xF5, 0x73, 0xD2, 0x05}},
	{"VpsrlqYmmRegRegImm8", []int64{9, 10, 63}, []byte{0xC4, 0xC1, 0x35, 0x73, 0xD2, 0x3F}},
	{"VpsllqYmmRegRegImm8", []int64{1, 2, 5}, []byte{0xC5, 0xF5, 0x73, 0xF2, 0x05}},
	{"VpsllqYmmRegRegImm8", []int64{9, 1, 1}, []byte{0xC5, 0xB5, 0x73, 0xF1, 0x01}},
	{"VpsrldYmmRegRegImm8", []int64{1, 2, 25}, []byte{0xC5, 0xF5, 0x72, 0xD2, 0x19}},
	{"VpsrldYmmRegRegImm8", []int64{0, 9, 7}, []byte{0xC4, 0xC1, 0x7D, 0x72, 0xD1, 0x07}},
	{"VpslldYmmRegRegImm8", []int64{1, 2, 25}, []byte{0xC5, 0xF5, 0x72, 0xF2, 0x19}},
	{"VpslldYmmRegRegImm8", []int64{9, 10, 3}, []byte{0xC4, 0xC1, 0x35, 0x72, 0xF2, 0x03}},
	{"VpshufdYmmRegRegImm8", []int64{1, 2, 0x1B}, []byte{0xC5, 0xFD, 0x70, 0xCA, 0x1B}},
	{"VpshufdYmmRegRegImm8", []int64{9, 10, 0xE4}, []byte{0xC4, 0x41, 0x7D, 0x70, 0xCA, 0xE4}},
	{"VpshufdYmmRegRegImm8", []int64{0, 12, 0x4E}, []byte{0xC4, 0xC1, 0x7D, 0x70, 0xC4, 0x4E}},
	{"VpalignrYmmRegRegRegImm8", []int64{1, 2, 3, 4}, []byte{0xC4, 0xE3, 0x6D, 0x0F, 0xCB, 0x04}},
	{"VpalignrYmmRegRegRegImm8", []int64{9, 10, 11, 15}, []byte{0xC4, 0x43, 0x2D, 0x0F, 0xCB, 0x0F}},
	{"Vperm2i128YmmRegRegRegImm8", []int64{1, 2, 3, 0x20}, []byte{0xC4, 0xE3, 0x6D, 0x46, 0xCB, 0x20}},
	{"Vperm2i128YmmRegRegRegImm8", []int64{9, 10, 11, 0x31}, []byte{0xC4, 0x43, 0x2D, 0x46, 0xCB, 0x31}},
	{"Vperm2i128YmmRegRegRegImm8", []int64{1, 9, 2, 1}, []byte{0xC4, 0xE3, 0x35, 0x46, 0xCA, 0x01}},
	{"Vinserti128YmmRegRegRegImm8", []int64{1, 2, 3, 1}, []byte{0xC4, 0xE3, 0x6D, 0x38, 0xCB, 0x01}},
	{"Vinserti128YmmRegRegRegImm8", []int64{9, 10, 11, 1}, []byte{0xC4, 0x43, 0x2D, 0x38, 0xCB, 0x01}},
	{"Vinserti128YmmRegRegRegImm8", []int64{1, 9, 2, 0}, []byte{0xC4, 0xE3, 0x35, 0x38, 0xCA, 0x00}},
	{"VpblenddYmmRegRegRegImm8", []int64{1, 2, 3, 0xF0}, []byte{0xC4, 0xE3, 0x6D, 0x02, 0xCB, 0xF0}},
	{"VpblenddYmmRegRegRegImm8", []int64{9, 10, 11, 0x5A}, []byte{0xC4, 0x43, 0x2D, 0x02, 0xCB, 0x5A}},
	{"VpblenddYmmRegRegRegImm8", []int64{1, 9, 2, 0x0F}, []byte{0xC4, 0xE3, 0x35, 0x02, 0xCA, 0x0F}},
	{"Vbroadcasti128YmmRegRip", []int64{1, 0}, []byte{0xC4, 0xE2, 0x7D, 0x5A, 0x0D, 0, 0, 0, 0}},
	{"Vbroadcasti128YmmRegRip", []int64{9, 0}, []byte{0xC4, 0x62, 0x7D, 0x5A, 0x0D, 0, 0, 0, 0}},
}

func TestWideFormsEncodeAsLLVMDoes(t *testing.T) {
	check()
	for _, l := range wideLiteral {
		f := formByName(l.form)
		if f.vex == nil || !f.vex.long {
			t.Errorf("%s is no 256-bit form", l.form)
		}
		if got := refEncode(f, l.vals); !bytes.Equal(got, l.want) {
			t.Errorf("%s %v: the table gives %x, LLVM's assembler writes %x", l.form, l.vals, got, l.want)
		}
	}
	for _, f := range forms {
		if !isWide(f) {
			continue
		}
		found := false
		for _, l := range wideLiteral {
			found = found || l.form == f.name
		}
		if !found {
			t.Errorf("the 256-bit form %s has no bytes of LLVM's assembler", f.name)
		}
	}
}

// isWide is whether a form is a 256-bit one.
func isWide(f form) bool { return f.vex != nil && f.vex.long }

// A 256-bit counterpart of a twin is the twin with its length bit set: the same prefix, map, W, registers, opcode, ModRM byte,
// SIB byte, displacement and immediate, over every value of the spreads of its operands.
func TestWideTwinsEncodeAsTheirTwinsWithTheLengthBit(t *testing.T) {
	check()
	n := 0
	for _, f := range forms {
		wideName, ok := wideTwinName(f)
		if !ok {
			continue
		}
		twinName, _ := vexTwinName(f)
		twin, wide := formByName(twinName), formByName(wideName)
		if !isWide(wide) || isWide(twin) {
			t.Errorf("%s and %s are not a twin and its 256-bit counterpart", twinName, wideName)
		}
		if twin.machineOperands() != wide.machineOperands() || twin.vectorMask() != wide.vectorMask() || twin.effects != wide.effects {
			t.Errorf("%s and %s have other operands or effects", twinName, wideName)
		}
		product(spreads(twin.operands), func(vals []int64) {
			n++
			want := vexPrefixFields(refEncode(twin, vals))
			got := vexPrefixFields(refEncode(wide, vals))
			want.long = true
			if got.long != want.long || got.pp != want.pp || got.escape != want.escape || got.w != want.w || got.r != want.r ||
				got.x != want.x || got.b != want.b || got.vvvv != want.vvvv || !bytes.Equal(got.opcode, want.opcode) || !bytes.Equal(got.tailing, want.tailing) {
				t.Fatalf("%s %v and %s: %s, %s", twinName, vals, wideName, describeFields(want), describeFields(got))
			}
		})
	}
	if n == 0 {
		t.Fatal("the table has no 256-bit counterparts of twins")
	}
}

// Only the forms of AVX2 on a whole ymm register are 256-bit: wideLegacy names no form that a ymm register cannot take.
func TestWideLegacyNamesOnlyIntegerForms(t *testing.T) {
	check()
	for _, name := range wideLegacy {
		f := formByName(name)
		if _, ok := vexTwinName(f); !ok {
			t.Errorf("%s has no twin to have a 256-bit counterpart of", name)
		}
		for _, o := range f.operands {
			if o.kind == kindRip {
				t.Errorf("%s reads the read-only data, whose vectors are 16 bytes", name)
			}
		}
	}
}
