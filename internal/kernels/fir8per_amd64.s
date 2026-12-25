//go:build amd64 && !purego

#include "textflag.h"

// When the interpolation index advances by a whole number of samples every P
// outputs, output i uses the same taps as output i+P. The outputs of one
// phase then form a stream whose positions in buf are 1 or 2 apart, and eight
// of them can be computed at once: with the taps paired as for PMADDWD, pair
// j of an output is the 32-bit word at its position plus 2j. For positions 2
// apart these words are adjacent; for positions 1 apart the even and the odd
// positions are taken from two loads.

DATA fir8One<>+0(SB)/4, $1
GLOBL fir8One<>(SB), RODATA|NOPTR, $4

// The word shuffles that put a stream's outputs in their places among the
// three (or two) streams; see fir8Periodic in fir8_amd64.go for the order.
DATA fir8Mix3Step1<>+0(SB)/8, $0x090807060b0a0100
DATA fir8Mix3Step1<>+8(SB)/8, $0x0d0c03020f0e0504
DATA fir8Mix3Step1<>+16(SB)/8, $0x07060b0a01000d0c
DATA fir8Mix3Step1<>+24(SB)/8, $0x03020f0e05040908
DATA fir8Mix3Step1<>+32(SB)/8, $0x0b0a01000d0c0302
DATA fir8Mix3Step1<>+40(SB)/8, $0x0f0e050409080706
GLOBL fir8Mix3Step1<>(SB), RODATA|NOPTR, $48
DATA fir8Mix3Step2<>+0(SB)/8, $0x03020d0c07060100
DATA fir8Mix3Step2<>+8(SB)/8, $0x0b0a05040f0e0908
DATA fir8Mix3Step2<>+16(SB)/8, $0x0d0c070601000b0a
DATA fir8Mix3Step2<>+24(SB)/8, $0x05040f0e09080302
DATA fir8Mix3Step2<>+32(SB)/8, $0x070601000b0a0504
DATA fir8Mix3Step2<>+40(SB)/8, $0x0f0e090803020d0c
GLOBL fir8Mix3Step2<>(SB), RODATA|NOPTR, $48
DATA fir8Mix2Step1<>+0(SB)/8, $0x0b0a030209080100
DATA fir8Mix2Step1<>+8(SB)/8, $0x0f0e07060d0c0504
GLOBL fir8Mix2Step1<>(SB), RODATA|NOPTR, $16

// LOAD1 and LOAD2 fetch pair j of eight outputs, for positions 1 and 2 apart.
#define LOAD1(p, j) \
	VMOVDQU     (4*j)(p), X3             \
	VINSERTI128 $1, (4*j+2)(p), Y3, Y3
#define LOAD2(p, j) \
	VMOVDQU (4*j)(p), Y3

// STREAM leaves eight outputs of the phase at p with tap pairs c0..c3 in the
// words of xacc, saturated and rounded like silk_RSHIFT_ROUND(v, 15).
#define STREAM(LOAD, p, c0, c1, c2, c3, acc, xacc) \
	LOAD(p, 0)                    \
	VPMADDWD     Y3, c0, acc      \
	LOAD(p, 1)                    \
	VPMADDWD     Y3, c1, Y3       \
	VPADDD       Y3, acc, acc     \
	LOAD(p, 2)                    \
	VPMADDWD     Y3, c2, Y3       \
	VPADDD       Y3, acc, acc     \
	LOAD(p, 3)                    \
	VPMADDWD     Y3, c3, Y3       \
	VPADDD       Y3, acc, acc     \
	VPBROADCASTD fir8One<>(SB), Y3 \
	VPSRAD       $14, acc, acc    \
	VPADDD       Y3, acc, acc     \
	VPSRAD       $1, acc, acc     \
	VEXTRACTI128 $1, acc, X3      \
	VPACKSSDW    X3, xacc, xacc

#define TAPS(row, c0, c1, c2, c3) \
	VPBROADCASTD 0(row), c0  \
	VPBROADCASTD 4(row), c1  \
	VPBROADCASTD 8(row), c2  \
	VPBROADCASTD 12(row), c3

// func fir8Periodic3Step1AVX2(dst *int16, buf, taps *[3]*int16, n int)
TEXT ·fir8Periodic3Step1AVX2(SB), NOSPLIT, $0-32
	MOVQ dst+0(FP), DI
	MOVQ buf+8(FP), AX
	MOVQ taps+16(FP), BX
	MOVQ n+24(FP), CX
	MOVQ 0(BX), DX
	TAPS(DX, Y4, Y5, Y6, Y7)
	MOVQ 8(BX), DX
	TAPS(DX, Y8, Y9, Y10, Y11)
	MOVQ 16(BX), DX
	TAPS(DX, Y12, Y13, Y14, Y15)
	MOVQ 0(AX), R9
	MOVQ 8(AX), R10
	MOVQ 16(AX), R11

loop3step1:
	STREAM(LOAD1, R9, Y4, Y5, Y6, Y7, Y0, X0)
	STREAM(LOAD1, R10, Y8, Y9, Y10, Y11, Y1, X1)
	STREAM(LOAD1, R11, Y12, Y13, Y14, Y15, Y2, X2)
	VPSHUFB  fir8Mix3Step1<>+0(SB), X0, X0
	VPSHUFB  fir8Mix3Step1<>+16(SB), X1, X1
	VPSHUFB  fir8Mix3Step1<>+32(SB), X2, X2
	VPBLENDW $0x92, X1, X0, X3
	VPBLENDW $0x24, X2, X3, X3
	VMOVDQU  X3, 0(DI)
	VPBLENDW $0x24, X1, X0, X3
	VPBLENDW $0x49, X2, X3, X3
	VMOVDQU  X3, 16(DI)
	VPBLENDW $0x49, X1, X0, X3
	VPBLENDW $0x92, X2, X3, X3
	VMOVDQU  X3, 32(DI)
	ADDQ     $16, R9
	ADDQ     $16, R10
	ADDQ     $16, R11
	ADDQ     $48, DI
	SUBQ     $24, CX
	JNE      loop3step1
	VZEROUPPER
	RET

// func fir8Periodic3Step2AVX2(dst *int16, buf, taps *[3]*int16, n int)
TEXT ·fir8Periodic3Step2AVX2(SB), NOSPLIT, $0-32
	MOVQ dst+0(FP), DI
	MOVQ buf+8(FP), AX
	MOVQ taps+16(FP), BX
	MOVQ n+24(FP), CX
	MOVQ 0(BX), DX
	TAPS(DX, Y4, Y5, Y6, Y7)
	MOVQ 8(BX), DX
	TAPS(DX, Y8, Y9, Y10, Y11)
	MOVQ 16(BX), DX
	TAPS(DX, Y12, Y13, Y14, Y15)
	MOVQ 0(AX), R9
	MOVQ 8(AX), R10
	MOVQ 16(AX), R11

loop3step2:
	STREAM(LOAD2, R9, Y4, Y5, Y6, Y7, Y0, X0)
	STREAM(LOAD2, R10, Y8, Y9, Y10, Y11, Y1, X1)
	STREAM(LOAD2, R11, Y12, Y13, Y14, Y15, Y2, X2)
	VPSHUFB  fir8Mix3Step2<>+0(SB), X0, X0
	VPSHUFB  fir8Mix3Step2<>+16(SB), X1, X1
	VPSHUFB  fir8Mix3Step2<>+32(SB), X2, X2
	VPBLENDW $0x92, X1, X0, X3
	VPBLENDW $0x24, X2, X3, X3
	VMOVDQU  X3, 0(DI)
	VPBLENDW $0x24, X1, X0, X3
	VPBLENDW $0x49, X2, X3, X3
	VMOVDQU  X3, 16(DI)
	VPBLENDW $0x49, X1, X0, X3
	VPBLENDW $0x92, X2, X3, X3
	VMOVDQU  X3, 32(DI)
	ADDQ     $32, R9
	ADDQ     $32, R10
	ADDQ     $32, R11
	ADDQ     $48, DI
	SUBQ     $24, CX
	JNE      loop3step2
	VZEROUPPER
	RET

// func fir8Periodic2Step1AVX2(dst *int16, buf, taps *[3]*int16, n int)
TEXT ·fir8Periodic2Step1AVX2(SB), NOSPLIT, $0-32
	MOVQ    dst+0(FP), DI
	MOVQ    buf+8(FP), AX
	MOVQ    taps+16(FP), BX
	MOVQ    n+24(FP), CX
	MOVQ    0(BX), DX
	TAPS(DX, Y4, Y5, Y6, Y7)
	MOVQ    8(BX), DX
	TAPS(DX, Y8, Y9, Y10, Y11)
	MOVQ    0(AX), R9
	MOVQ    8(AX), R10
	VMOVDQU fir8Mix2Step1<>(SB), X12

loop2step1:
	STREAM(LOAD1, R9, Y4, Y5, Y6, Y7, Y0, X0)
	STREAM(LOAD1, R10, Y8, Y9, Y10, Y11, Y1, X1)
	VPSHUFB    X12, X0, X0
	VPSHUFB    X12, X1, X1
	VPUNPCKLWD X1, X0, X2
	VPUNPCKHWD X1, X0, X3
	VMOVDQU    X2, 0(DI)
	VMOVDQU    X3, 16(DI)
	ADDQ       $16, R9
	ADDQ       $16, R10
	ADDQ       $32, DI
	SUBQ       $16, CX
	JNE        loop2step1
	VZEROUPPER
	RET
