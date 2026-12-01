package x64table

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// twinLiteral are twins with the bytes of LLVM's assembler (clang 22) for the same instruction, whose disassembler reads them
// back: each of the maps 0F, 0F38 and 0F3A, each mandatory prefix, a register or a memory operand, a rip-relative one, an
// immediate, VEX.W, the two-byte prefix where the registers allow it and the three-byte one where an r/m, index or base register
// is r8 or above or the map is not 0F, and a register of vvvv above r8. The registers are in the order of the form's parameters.
var twinLiteral = []struct {
	form string
	vals []int64
	want []byte
}{
	// vmovaps xmm1, xmm2; xmm9, xmm0; xmm0, xmm15 (clang writes the store form of this last, 29 /r, which is as long as the
	// load form of the three-byte prefix).
	{"VmovapsRegReg", []int64{1, 2}, []byte{0xC5, 0xF8, 0x28, 0xCA}},
	{"VmovapsRegReg", []int64{9, 0}, []byte{0xC5, 0x78, 0x28, 0xC8}},
	{"VmovapsRegReg", []int64{0, 15}, []byte{0xC4, 0xC1, 0x78, 0x28, 0xC7}},
	// vxorps xmm0, xmm1, xmm2; xmm8, xmm9, xmm10; xmm1, xmm9, xmm2.
	{"VxorpsRegRegReg", []int64{0, 1, 2}, []byte{0xC5, 0xF0, 0x57, 0xC2}},
	{"VxorpsRegRegReg", []int64{8, 9, 10}, []byte{0xC4, 0x41, 0x30, 0x57, 0xC2}},
	{"VxorpsRegRegReg", []int64{1, 9, 2}, []byte{0xC5, 0xB0, 0x57, 0xCA}},
	// vaddsd xmm0, xmm1, xmm2; xmm10, xmm3, xmm9; vsubsd xmm2, xmm9, xmm1; vmulsd xmm4, xmm5, xmm6; xmm12, xmm13, xmm14;
	// vdivsd xmm7, xmm8, xmm1; xmm0, xmm0, xmm9.
	{"VaddsdRegRegReg", []int64{0, 1, 2}, []byte{0xC5, 0xF3, 0x58, 0xC2}},
	{"VaddsdRegRegReg", []int64{10, 3, 9}, []byte{0xC4, 0x41, 0x63, 0x58, 0xD1}},
	{"VsubsdRegRegReg", []int64{2, 9, 1}, []byte{0xC5, 0xB3, 0x5C, 0xD1}},
	{"VmulsdRegRegReg", []int64{4, 5, 6}, []byte{0xC5, 0xD3, 0x59, 0xE6}},
	{"VmulsdRegRegReg", []int64{12, 13, 14}, []byte{0xC4, 0x41, 0x13, 0x59, 0xE6}},
	{"VdivsdRegRegReg", []int64{7, 8, 1}, []byte{0xC5, 0xBB, 0x5E, 0xF9}},
	{"VdivsdRegRegReg", []int64{0, 0, 9}, []byte{0xC4, 0xC1, 0x7B, 0x5E, 0xC1}},
	// The scalar forms that keep the lanes above their result take the destination as vvvv: vsqrtsd xmm1, xmm1, xmm0; xmm9, xmm9,
	// xmm10; xmm0, xmm0, xmm12; vroundsd xmm0, xmm0, xmm1, 1; xmm9, xmm9, xmm10, 9; vcvtsi2sd xmm0, xmm0, rax; xmm9, xmm9, r12;
	// xmm2, xmm2, r9.
	{"VsqrtsdRegReg", []int64{1, 0}, []byte{0xC5, 0xF3, 0x51, 0xC8}},
	{"VsqrtsdRegReg", []int64{9, 10}, []byte{0xC4, 0x41, 0x33, 0x51, 0xCA}},
	{"VsqrtsdRegReg", []int64{0, 12}, []byte{0xC4, 0xC1, 0x7B, 0x51, 0xC4}},
	{"VroundsdRegRegImm8", []int64{0, 1, 1}, []byte{0xC4, 0xE3, 0x79, 0x0B, 0xC1, 0x01}},
	{"VroundsdRegRegImm8", []int64{9, 10, 9}, []byte{0xC4, 0x43, 0x31, 0x0B, 0xCA, 0x09}},
	{"Vcvtsi2sdRegReg", []int64{0, 0}, []byte{0xC4, 0xE1, 0xFB, 0x2A, 0xC0}},
	{"Vcvtsi2sdRegReg", []int64{9, 12}, []byte{0xC4, 0x41, 0xB3, 0x2A, 0xCC}},
	{"Vcvtsi2sdRegReg", []int64{2, 9}, []byte{0xC4, 0xC1, 0xEB, 0x2A, 0xD1}},
	// vucomisd xmm0, xmm1; xmm12, xmm3; xmm2, xmm13; vcvttsd2si rax, xmm0; r10, xmm11; rcx, xmm9.
	{"VucomisdRegReg", []int64{0, 1}, []byte{0xC5, 0xF9, 0x2E, 0xC1}},
	{"VucomisdRegReg", []int64{12, 3}, []byte{0xC5, 0x79, 0x2E, 0xE3}},
	{"VucomisdRegReg", []int64{2, 13}, []byte{0xC4, 0xC1, 0x79, 0x2E, 0xD5}},
	{"Vcvttsd2siRegReg", []int64{0, 0}, []byte{0xC4, 0xE1, 0xFB, 0x2C, 0xC0}},
	{"Vcvttsd2siRegReg", []int64{10, 11}, []byte{0xC4, 0x41, 0xFB, 0x2C, 0xD3}},
	{"Vcvttsd2siRegReg", []int64{1, 9}, []byte{0xC4, 0xC1, 0xFB, 0x2C, 0xC9}},
	// vmovq xmm0, rax; xmm9, rcx; xmm1, r12; vmovq rcx, xmm1; r8, xmm15; rax, xmm9.
	{"VmovqXmmReg", []int64{0, 0}, []byte{0xC4, 0xE1, 0xF9, 0x6E, 0xC0}},
	{"VmovqXmmReg", []int64{9, 1}, []byte{0xC4, 0x61, 0xF9, 0x6E, 0xC9}},
	{"VmovqXmmReg", []int64{1, 12}, []byte{0xC4, 0xC1, 0xF9, 0x6E, 0xCC}},
	{"VmovqRegXmm", []int64{1, 1}, []byte{0xC4, 0xE1, 0xF9, 0x7E, 0xC9}},
	{"VmovqRegXmm", []int64{8, 15}, []byte{0xC4, 0x41, 0xF9, 0x7E, 0xF8}},
	{"VmovqRegXmm", []int64{0, 9}, []byte{0xC4, 0x61, 0xF9, 0x7E, 0xC8}},
	// vmovsd xmm0, [rcx]; xmm1, [rbp-8]; xmm8, [r12+16]; xmm2, [r9+0x1000]; vmovsd [rbp-16], xmm2; [r13], xmm9; [rsp+8], xmm0.
	{"VmovsdRegBaseDisp", []int64{0, 1, 0}, []byte{0xC5, 0xFB, 0x10, 0x01}},
	{"VmovsdRegBaseDisp", []int64{1, 5, -8}, []byte{0xC5, 0xFB, 0x10, 0x4D, 0xF8}},
	{"VmovsdRegBaseDisp", []int64{8, 12, 16}, []byte{0xC4, 0x41, 0x7B, 0x10, 0x44, 0x24, 0x10}},
	{"VmovsdRegBaseDisp", []int64{2, 9, 0x1000}, []byte{0xC4, 0xC1, 0x7B, 0x10, 0x91, 0x00, 0x10, 0x00, 0x00}},
	{"VmovsdBaseDispReg", []int64{5, -16, 2}, []byte{0xC5, 0xFB, 0x11, 0x55, 0xF0}},
	{"VmovsdBaseDispReg", []int64{13, 0, 9}, []byte{0xC4, 0x41, 0x7B, 0x11, 0x4D, 0x00}},
	{"VmovsdBaseDispReg", []int64{4, 8, 0}, []byte{0xC5, 0xFB, 0x11, 0x44, 0x24, 0x08}},
	// vmovsd xmm0, [rcx+rdx*8]; xmm9, [r13+r12*8]; xmm3, [rbp+rax*8+16]; vmovsd [rcx+rax*8+8], xmm1; [r9+r10*8], xmm12;
	// vmovsd xmm3, [rip]; xmm12, [rip].
	{"VmovsdRegBaseIndex8Disp", []int64{0, 1, 2, 0}, []byte{0xC5, 0xFB, 0x10, 0x04, 0xD1}},
	{"VmovsdRegBaseIndex8Disp", []int64{9, 13, 12, 0}, []byte{0xC4, 0x01, 0x7B, 0x10, 0x4C, 0xE5, 0x00}},
	{"VmovsdRegBaseIndex8Disp", []int64{3, 5, 0, 16}, []byte{0xC5, 0xFB, 0x10, 0x5C, 0xC5, 0x10}},
	{"VmovsdBaseIndex8DispReg", []int64{1, 0, 8, 1}, []byte{0xC5, 0xFB, 0x11, 0x4C, 0xC1, 0x08}},
	{"VmovsdBaseIndex8DispReg", []int64{9, 10, 0, 12}, []byte{0xC4, 0x01, 0x7B, 0x11, 0x24, 0xD1}},
	{"VmovsdRegRip", []int64{3, 0}, []byte{0xC5, 0xFB, 0x10, 0x1D, 0, 0, 0, 0}},
	{"VmovsdRegRip", []int64{12, 0}, []byte{0xC5, 0x7B, 0x10, 0x25, 0, 0, 0, 0}},
	// vmovups xmm6, [rbp-32]; xmm1, [r9+0x1000]; xmm9, [r13]; vmovups [rbp-32], xmm6; [rbp-256], xmm15; [rsp+16], xmm1;
	// vmovups xmm1, [rax+rcx]; xmm1, [r13+r12+16]; xmm9, [rax+r9+0x1000]; vmovups [r10+r11], xmm9; [rbx+rsi+8], xmm2;
	// vmovaps xmm3, [rip]; xmm12, [rip].
	{"VmovupsRegBaseDisp", []int64{6, 5, -32}, []byte{0xC5, 0xF8, 0x10, 0x75, 0xE0}},
	{"VmovupsRegBaseDisp", []int64{1, 9, 0x1000}, []byte{0xC4, 0xC1, 0x78, 0x10, 0x89, 0x00, 0x10, 0x00, 0x00}},
	{"VmovupsRegBaseDisp", []int64{9, 13, 0}, []byte{0xC4, 0x41, 0x78, 0x10, 0x4D, 0x00}},
	{"VmovupsBaseDispReg", []int64{5, -32, 6}, []byte{0xC5, 0xF8, 0x11, 0x75, 0xE0}},
	{"VmovupsBaseDispReg", []int64{5, -256, 15}, []byte{0xC5, 0x78, 0x11, 0xBD, 0x00, 0xFF, 0xFF, 0xFF}},
	{"VmovupsBaseDispReg", []int64{4, 16, 1}, []byte{0xC5, 0xF8, 0x11, 0x4C, 0x24, 0x10}},
	{"VmovupsRegBaseIndex1Disp", []int64{1, 0, 1, 0}, []byte{0xC5, 0xF8, 0x10, 0x0C, 0x08}},
	{"VmovupsRegBaseIndex1Disp", []int64{1, 13, 12, 0x10}, []byte{0xC4, 0x81, 0x78, 0x10, 0x4C, 0x25, 0x10}},
	{"VmovupsRegBaseIndex1Disp", []int64{9, 0, 9, 0x1000}, []byte{0xC4, 0x21, 0x78, 0x10, 0x8C, 0x08, 0x00, 0x10, 0x00, 0x00}},
	{"VmovupsBaseIndex1DispReg", []int64{10, 11, 0, 9}, []byte{0xC4, 0x01, 0x78, 0x11, 0x0C, 0x1A}},
	{"VmovupsBaseIndex1DispReg", []int64{3, 6, 8, 2}, []byte{0xC5, 0xF8, 0x11, 0x54, 0x33, 0x08}},
	{"VmovapsRegRip", []int64{3, 0}, []byte{0xC5, 0xF8, 0x28, 0x1D, 0, 0, 0, 0}},
	{"VmovapsRegRip", []int64{12, 0}, []byte{0xC5, 0x78, 0x28, 0x25, 0, 0, 0, 0}},
	// vpxor xmm1, xmm2, xmm3; xmm9, xmm10, xmm11; xmm1, xmm9, xmm2; vpand xmm1, xmm2, xmm3; xmm9, xmm10, xmm2; vpor xmm4, xmm5,
	// xmm6; xmm0, xmm15, xmm0; vpaddd xmm1, xmm2, xmm3; xmm9, xmm10, xmm1; vpaddq xmm1, xmm2, xmm3; xmm12, xmm13, xmm1.
	{"VpxorRegRegReg", []int64{1, 2, 3}, []byte{0xC5, 0xE9, 0xEF, 0xCB}},
	{"VpxorRegRegReg", []int64{9, 10, 11}, []byte{0xC4, 0x41, 0x29, 0xEF, 0xCB}},
	{"VpxorRegRegReg", []int64{1, 9, 2}, []byte{0xC5, 0xB1, 0xEF, 0xCA}},
	{"VpandRegRegReg", []int64{1, 2, 3}, []byte{0xC5, 0xE9, 0xDB, 0xCB}},
	{"VpandRegRegReg", []int64{9, 10, 2}, []byte{0xC5, 0x29, 0xDB, 0xCA}},
	{"VporRegRegReg", []int64{4, 5, 6}, []byte{0xC5, 0xD1, 0xEB, 0xE6}},
	{"VporRegRegReg", []int64{0, 15, 0}, []byte{0xC5, 0x81, 0xEB, 0xC0}},
	{"VpadddRegRegReg", []int64{1, 2, 3}, []byte{0xC5, 0xE9, 0xFE, 0xCB}},
	{"VpadddRegRegReg", []int64{9, 10, 1}, []byte{0xC5, 0x29, 0xFE, 0xC9}},
	{"VpaddqRegRegReg", []int64{1, 2, 3}, []byte{0xC5, 0xE9, 0xD4, 0xCB}},
	{"VpaddqRegRegReg", []int64{12, 13, 1}, []byte{0xC5, 0x11, 0xD4, 0xE1}},
	// The same with a vector of the read-only data: vpxor xmm1, xmm2, [rip]; xmm9, xmm10, [rip]; vpand xmm1, xmm2, [rip]; vpor
	// xmm1, xmm9, [rip]; vpaddd xmm9, xmm2, [rip]; vpaddq xmm3, xmm4, [rip].
	{"VpxorRegRegRip", []int64{1, 2, 0}, []byte{0xC5, 0xE9, 0xEF, 0x0D, 0, 0, 0, 0}},
	{"VpxorRegRegRip", []int64{9, 10, 0}, []byte{0xC5, 0x29, 0xEF, 0x0D, 0, 0, 0, 0}},
	{"VpandRegRegRip", []int64{1, 2, 0}, []byte{0xC5, 0xE9, 0xDB, 0x0D, 0, 0, 0, 0}},
	{"VporRegRegRip", []int64{1, 9, 0}, []byte{0xC5, 0xB1, 0xEB, 0x0D, 0, 0, 0, 0}},
	{"VpadddRegRegRip", []int64{9, 2, 0}, []byte{0xC5, 0x69, 0xFE, 0x0D, 0, 0, 0, 0}},
	{"VpaddqRegRegRip", []int64{3, 4, 0}, []byte{0xC5, 0xD9, 0xD4, 0x1D, 0, 0, 0, 0}},
	// The map 0F38: vpshufb xmm1, xmm2, xmm3; xmm9, xmm10, xmm11; xmm1, xmm9, xmm2; with [rip]: xmm1, xmm2 and xmm9, xmm10;
	// vaesenc xmm1, xmm2, xmm3; xmm9, xmm10, xmm11; xmm1, xmm2, xmm9; vaesenclast xmm1, xmm2, xmm3; xmm12, xmm1, xmm2; vaesdec xmm1,
	// xmm2, xmm3; xmm9, xmm2, xmm11; vaesdeclast xmm1, xmm2, xmm3; xmm4, xmm13, xmm6; vaesimc xmm1, xmm2; xmm9, xmm10; xmm1, xmm9.
	{"VpshufbRegRegReg", []int64{1, 2, 3}, []byte{0xC4, 0xE2, 0x69, 0x00, 0xCB}},
	{"VpshufbRegRegReg", []int64{9, 10, 11}, []byte{0xC4, 0x42, 0x29, 0x00, 0xCB}},
	{"VpshufbRegRegReg", []int64{1, 9, 2}, []byte{0xC4, 0xE2, 0x31, 0x00, 0xCA}},
	{"VpshufbRegRegRip", []int64{1, 2, 0}, []byte{0xC4, 0xE2, 0x69, 0x00, 0x0D, 0, 0, 0, 0}},
	{"VpshufbRegRegRip", []int64{9, 10, 0}, []byte{0xC4, 0x62, 0x29, 0x00, 0x0D, 0, 0, 0, 0}},
	{"VaesencRegRegReg", []int64{1, 2, 3}, []byte{0xC4, 0xE2, 0x69, 0xDC, 0xCB}},
	{"VaesencRegRegReg", []int64{9, 10, 11}, []byte{0xC4, 0x42, 0x29, 0xDC, 0xCB}},
	{"VaesencRegRegReg", []int64{1, 2, 9}, []byte{0xC4, 0xC2, 0x69, 0xDC, 0xC9}},
	{"VaesenclastRegRegReg", []int64{1, 2, 3}, []byte{0xC4, 0xE2, 0x69, 0xDD, 0xCB}},
	{"VaesenclastRegRegReg", []int64{12, 1, 2}, []byte{0xC4, 0x62, 0x71, 0xDD, 0xE2}},
	{"VaesdecRegRegReg", []int64{1, 2, 3}, []byte{0xC4, 0xE2, 0x69, 0xDE, 0xCB}},
	{"VaesdecRegRegReg", []int64{9, 2, 11}, []byte{0xC4, 0x42, 0x69, 0xDE, 0xCB}},
	{"VaesdeclastRegRegReg", []int64{1, 2, 3}, []byte{0xC4, 0xE2, 0x69, 0xDF, 0xCB}},
	{"VaesdeclastRegRegReg", []int64{4, 13, 6}, []byte{0xC4, 0xE2, 0x11, 0xDF, 0xE6}},
	{"VaesimcRegReg", []int64{1, 2}, []byte{0xC4, 0xE2, 0x79, 0xDB, 0xCA}},
	{"VaesimcRegReg", []int64{9, 10}, []byte{0xC4, 0x42, 0x79, 0xDB, 0xCA}},
	{"VaesimcRegReg", []int64{1, 9}, []byte{0xC4, 0xC2, 0x79, 0xDB, 0xC9}},
	// The shifts by an immediate, whose result is in vvvv: vpsrlq xmm1, xmm2, 8; xmm9, xmm10, 63; vpsrldq xmm1, xmm2, 8; xmm1,
	// xmm9, 4; vpsllq xmm1, xmm2, 8; xmm9, xmm2, 3; vpslldq xmm1, xmm2, 8; xmm9, xmm10, 12; vpsrld xmm1, xmm2, 7; xmm9, xmm10, 17;
	// xmm0, xmm9, 25; vpslld xmm1, xmm2, 12; xmm9, xmm10, 30; xmm9, xmm1, 3.
	{"VpsrlqRegRegImm8", []int64{1, 2, 8}, []byte{0xC5, 0xF1, 0x73, 0xD2, 0x08}},
	{"VpsrlqRegRegImm8", []int64{9, 10, 63}, []byte{0xC4, 0xC1, 0x31, 0x73, 0xD2, 0x3F}},
	{"VpsrldqRegRegImm8", []int64{1, 2, 8}, []byte{0xC5, 0xF1, 0x73, 0xDA, 0x08}},
	{"VpsrldqRegRegImm8", []int64{1, 9, 4}, []byte{0xC4, 0xC1, 0x71, 0x73, 0xD9, 0x04}},
	{"VpsllqRegRegImm8", []int64{1, 2, 8}, []byte{0xC5, 0xF1, 0x73, 0xF2, 0x08}},
	{"VpsllqRegRegImm8", []int64{9, 2, 3}, []byte{0xC5, 0xB1, 0x73, 0xF2, 0x03}},
	{"VpslldqRegRegImm8", []int64{1, 2, 8}, []byte{0xC5, 0xF1, 0x73, 0xFA, 0x08}},
	{"VpslldqRegRegImm8", []int64{9, 10, 12}, []byte{0xC4, 0xC1, 0x31, 0x73, 0xFA, 0x0C}},
	{"VpsrldRegRegImm8", []int64{1, 2, 7}, []byte{0xC5, 0xF1, 0x72, 0xD2, 0x07}},
	{"VpsrldRegRegImm8", []int64{9, 10, 17}, []byte{0xC4, 0xC1, 0x31, 0x72, 0xD2, 0x11}},
	{"VpsrldRegRegImm8", []int64{0, 9, 25}, []byte{0xC4, 0xC1, 0x79, 0x72, 0xD1, 0x19}},
	{"VpslldRegRegImm8", []int64{1, 2, 12}, []byte{0xC5, 0xF1, 0x72, 0xF2, 0x0C}},
	{"VpslldRegRegImm8", []int64{9, 10, 30}, []byte{0xC4, 0xC1, 0x31, 0x72, 0xF2, 0x1E}},
	{"VpslldRegRegImm8", []int64{9, 1, 3}, []byte{0xC5, 0xB1, 0x72, 0xF1, 0x03}},
	// The map 0F3A, with VEX.W for the quadword forms: vpinsrq xmm1, xmm1, rax, 1; xmm9, xmm9, r10, 1; xmm1, xmm2, r9, 0; vpextrq
	// rax, xmm1, 1; r10, xmm9, 1; rcx, xmm9, 0.
	{"VpinsrqXmmRegRegImm8", []int64{1, 1, 0, 1}, []byte{0xC4, 0xE3, 0xF1, 0x22, 0xC8, 0x01}},
	{"VpinsrqXmmRegRegImm8", []int64{9, 9, 10, 1}, []byte{0xC4, 0x43, 0xB1, 0x22, 0xCA, 0x01}},
	{"VpinsrqXmmRegRegImm8", []int64{1, 2, 9, 0}, []byte{0xC4, 0xC3, 0xE9, 0x22, 0xC9, 0x00}},
	{"VpextrqRegXmmImm8", []int64{0, 1, 1}, []byte{0xC4, 0xE3, 0xF9, 0x16, 0xC8, 0x01}},
	{"VpextrqRegXmmImm8", []int64{10, 9, 1}, []byte{0xC4, 0x43, 0xF9, 0x16, 0xCA, 0x01}},
	{"VpextrqRegXmmImm8", []int64{1, 9, 0}, []byte{0xC4, 0x63, 0xF9, 0x16, 0xC9, 0x00}},
	// vpshufd xmm1, xmm2, 0x1b; xmm9, xmm10, 0x1b; xmm1, xmm9, 0xe4; vpalignr xmm1, xmm2, xmm3, 8; xmm9, xmm10, xmm11, 4; xmm1, xmm2,
	// xmm9, 12; vpblendw xmm1, xmm2, xmm3, 0xf0; xmm9, xmm10, xmm11, 0x0f; xmm1, xmm9, xmm2, 0x55; vpclmulqdq xmm1, xmm2, xmm3, 0x11;
	// xmm9, xmm10, xmm11, 0; xmm1, xmm9, xmm2, 0x10; vroundsd's two rows are above.
	{"VpshufdRegRegImm8", []int64{1, 2, 0x1B}, []byte{0xC5, 0xF9, 0x70, 0xCA, 0x1B}},
	{"VpshufdRegRegImm8", []int64{9, 10, 0x1B}, []byte{0xC4, 0x41, 0x79, 0x70, 0xCA, 0x1B}},
	{"VpshufdRegRegImm8", []int64{1, 9, -28}, []byte{0xC4, 0xC1, 0x79, 0x70, 0xC9, 0xE4}},
	{"VpalignrRegRegRegImm8", []int64{1, 2, 3, 8}, []byte{0xC4, 0xE3, 0x69, 0x0F, 0xCB, 0x08}},
	{"VpalignrRegRegRegImm8", []int64{9, 10, 11, 4}, []byte{0xC4, 0x43, 0x29, 0x0F, 0xCB, 0x04}},
	{"VpalignrRegRegRegImm8", []int64{1, 2, 9, 12}, []byte{0xC4, 0xC3, 0x69, 0x0F, 0xC9, 0x0C}},
	{"VpblendwRegRegRegImm8", []int64{1, 2, 3, -16}, []byte{0xC4, 0xE3, 0x69, 0x0E, 0xCB, 0xF0}},
	{"VpblendwRegRegRegImm8", []int64{9, 10, 11, 15}, []byte{0xC4, 0x43, 0x29, 0x0E, 0xCB, 0x0F}},
	{"VpblendwRegRegRegImm8", []int64{1, 9, 2, 0x55}, []byte{0xC4, 0xE3, 0x31, 0x0E, 0xCA, 0x55}},
	{"VpclmulqdqRegRegRegImm8", []int64{1, 2, 3, 0x11}, []byte{0xC4, 0xE3, 0x69, 0x44, 0xCB, 0x11}},
	{"VpclmulqdqRegRegRegImm8", []int64{9, 10, 11, 0}, []byte{0xC4, 0x43, 0x29, 0x44, 0xCB, 0x00}},
	{"VpclmulqdqRegRegRegImm8", []int64{1, 9, 2, 0x10}, []byte{0xC4, 0xE3, 0x31, 0x44, 0xCA, 0x10}},
	// vpcmpeqb xmm1, xmm2, xmm3; xmm9, xmm10, xmm11; xmm1, xmm9, xmm2; vpmovmskb eax, xmm1; r9d, xmm10; eax, xmm9; r12d, xmm1.
	{"VpcmpeqbRegRegReg", []int64{1, 2, 3}, []byte{0xC5, 0xE9, 0x74, 0xCB}},
	{"VpcmpeqbRegRegReg", []int64{9, 10, 11}, []byte{0xC4, 0x41, 0x29, 0x74, 0xCB}},
	{"VpcmpeqbRegRegReg", []int64{1, 9, 2}, []byte{0xC5, 0xB1, 0x74, 0xCA}},
	{"VpmovmskbRegXmm", []int64{0, 1}, []byte{0xC5, 0xF9, 0xD7, 0xC1}},
	{"VpmovmskbRegXmm", []int64{9, 10}, []byte{0xC4, 0x41, 0x79, 0xD7, 0xCA}},
	{"VpmovmskbRegXmm", []int64{0, 9}, []byte{0xC4, 0xC1, 0x79, 0xD7, 0xC1}},
	{"VpmovmskbRegXmm", []int64{12, 1}, []byte{0xC5, 0x79, 0xD7, 0xE1}},
}

func TestTwinsEncodeAsLLVMDoes(t *testing.T) {
	check()
	for _, l := range twinLiteral {
		f := formByName(l.form)
		if !isTwin(f) {
			t.Errorf("%s is no twin", l.form)
		}
		if got := refEncode(f, l.vals); !bytes.Equal(got, l.want) {
			t.Errorf("%s %v: the table gives %x, LLVM's assembler writes %x", l.form, l.vals, got, l.want)
		}
	}
	for _, f := range forms {
		if !isTwin(f) {
			continue
		}
		found := false
		for _, l := range twinLiteral {
			found = found || l.form == f.name
		}
		if !found {
			t.Errorf("twin %s has no bytes of LLVM's assembler", f.name)
		}
	}
}

// isTwin is whether a form is the VEX twin of a legacy xmm form.
func isTwin(f form) bool {
	for _, l := range forms {
		if name, ok := vexTwinName(l); ok && name == f.name {
			return true
		}
	}
	return false
}

// vexFields are the fields of an encoding's prefix, which the legacy and the VEX encodings of a form say alike.
type vexFields struct {
	pp, escape      int
	w               bool
	r, x, b         int
	vvvv            int
	long            bool
	opcode, tailing []byte
}

// legacyFields reads a legacy encoding of f: its mandatory prefix, the bits of a REX prefix, the opcode and what follows it.
func legacyFields(f form, code []byte) vexFields {
	var out vexFields
	at := len(f.prefix)
	switch {
	case len(f.prefix) == 0:
		out.pp = vexPrefixNone
	case f.prefix[0] == operandSizePrefix:
		out.pp = vexPrefix66
	case f.prefix[0] == repPrefix:
		out.pp = vexPrefixF3
	default:
		out.pp = vexPrefixF2
	}
	if code[at]&0xF0 == rexBase {
		rex := code[at]
		out.w, out.r, out.x, out.b = rex&rexWide != 0, int(rex>>2)&1, int(rex>>1)&1, int(rex)&1
		at++
	}
	out.escape = vexMap0F
	if len(f.opcode) == 3 {
		out.escape = vexMap0F38
		if f.opcode[1] == escape0F3A {
			out.escape = vexMap0F3A
		}
	}
	at += len(f.opcode) - 1
	out.opcode = []byte{code[at]}
	out.tailing = code[at+1:]
	return out
}

// vexPrefixFields reads a VEX encoding: the prefix of two or three bytes, the opcode and what follows it.
func vexPrefixFields(code []byte) vexFields {
	var out vexFields
	var last byte
	at := 0
	if code[0] == vexTwoByte {
		out.escape, out.r = vexMap0F, int(^code[1]>>7)&1
		last, at = code[1], 2
	} else {
		out.escape = int(code[1]) & 0x1F
		out.r, out.x, out.b = int(^code[1]>>7)&1, int(^code[1]>>6)&1, int(^code[1]>>5)&1
		out.w = code[2]&vexWideBit != 0
		last, at = code[2], 3
	}
	out.vvvv = int(^last>>3) & 0xF
	out.long = last&vexLengthBit != 0
	out.pp = int(last) & 3
	out.opcode = []byte{code[at]}
	out.tailing = code[at+1:]
	return out
}

// twinValues are the values of a twin's parameters for the values of its legacy form's, and the register that the twin's
// vvvv field is to name: a two-address form's old destination is the register that the legacy form read and wrote, the
// result of a shift by an immediate is another register than its source, and a scalar form that keeps the lanes above its
// result names its destination.
func twinValues(f form, vals []int64, other int64) ([]int64, int64) {
	d, ok := f.defOperand()
	switch {
	case ok && d.access == readWrite && d.field == fieldReg:
		return append([]int64{vals[0], vals[0]}, vals[1:]...), vals[0]
	case ok && d.access == readWrite:
		return append([]int64{other, vals[0]}, vals[1:]...), other
	case f.merges:
		return vals, vals[0]
	}
	return vals, 0
}

// A twin says what its legacy form says, field by field: the mandatory prefix is its pp, the escape its map, REX.W its W, the
// bits of REX its R, X and B inverted, and the opcode, the ModRM byte, the SIB byte, the displacement and the immediate are
// the same bytes, where the vvvv field names the register that the legacy form took as its destination to read.
func TestTwinsEncodeAsTheirLegacyForms(t *testing.T) {
	check()
	twins := 0
	for _, f := range forms {
		name, ok := vexTwinName(f)
		if !ok {
			continue
		}
		twins++
		twin := formByName(name)
		n := 0
		for _, other := range []int64{1, 6, 9, 15} {
			product(spreads(f.operands), func(vals []int64) {
				n++
				want := legacyFields(f, refEncode(f, vals))
				tv, vvvv := twinValues(f, vals, other)
				got := vexPrefixFields(refEncode(twin, tv))
				// R, X and B are written inverted in the VEX prefix, and refVex reads them back above.
				if got.pp != want.pp || got.escape != want.escape || got.w != want.w || got.r != want.r || got.x != want.x || got.b != want.b ||
					got.long || got.vvvv != int(vvvv) || !bytes.Equal(got.opcode, want.opcode) || !bytes.Equal(got.tailing, want.tailing) {
					t.Fatalf("%s %v and its twin %s %v: %s, %s", f.name, vals, name, tv, describeFields(want), describeFields(got))
				}
			})
		}
		if n == 0 {
			t.Errorf("%s was tried with no values", f.name)
		}
	}
	if twins == 0 {
		t.Fatal("the table has no twins")
	}
	for _, f := range forms {
		_, has := vexTwinName(f)
		if f.vex == nil && !has && slices.ContainsFunc(f.operands, func(o operand) bool { return o.vector }) && !f.legacyOnly {
			t.Errorf("the xmm form %s has no twin", f.name)
		}
		if f.legacyOnly && has {
			t.Errorf("%s is legacy only and has a twin", f.name)
		}
	}
}

func describeFields(v vexFields) string {
	return fmt.Sprintf("pp %d map %d W %t R %d X %d B %d vvvv %d L %t opcode %x then %x", v.pp, v.escape, v.w, v.r, v.x, v.b, v.vvvv, v.long, v.opcode, v.tailing)
}

// The SHA extensions are the xmm forms that have no VEX encoding.
func TestOnlyTheShaFormsHaveNoTwin(t *testing.T) {
	check()
	for _, f := range forms {
		isSha := strings.HasPrefix(f.mnemonic, "sha")
		if f.legacyOnly && !isSha {
			t.Errorf("%s is legacy only and is no SHA form", f.name)
		}
		if isSha && !f.legacyOnly {
			t.Errorf("%s is a SHA form and has a twin", f.name)
		}
	}
}
