//go:build amd64 && !purego

#include "textflag.h"

// SMLAWB_AVX2 adds silk_SMULWB(sum2, r) to sum1 across 8 int32 lanes.
// sum2 is Y6, r is rReg (int8 sign-extended to int32), uses Y7, Y8 as scratch.
#define SMLAWB_AVX2(rReg) \
	VPSRLQ   $32, Y6, Y7;      \
	VPSRLQ   $32, rReg, Y8;    \
	VPMULDQ  rReg, Y6, Y6;     \
	VPMULDQ  Y8, Y7, Y7;       \
	VPSRLQ   $16, Y6, Y6;      \
	VPSLLQ   $16, Y7, Y7;      \
	VPBLENDD $0xAA, Y7, Y6, Y6; \
	VPADDD   Y6, Y5, Y5

// MLA_M broadcasts the int32 at off(SI), multiplies by rReg, and adds to Y6.
#define MLA_M(off, rReg) \
	VPBROADCASTD off(SI), Y7; \
	VPMULLD      rReg, Y7, Y7; \
	VPADDD       Y7, Y6, Y6

// func vqwmatScoresAVX2(out *int32, xxQ17 *[25]int32, negxXQ24 *[5]int32, cbCols *[5][8]int32, groups int)
TEXT ·vqwmatScoresAVX2(SB), NOSPLIT, $0-40
	MOVQ out+0(FP), DI
	MOVQ xxQ17+8(FP), SI
	MOVQ negxXQ24+16(FP), DX
	MOVQ cbCols+24(FP), R8
	MOVQ groups+32(FP), CX

	MOVL         $32801, AX
	VMOVD        AX, X9
	VPBROADCASTD X9, Y9
	VPBROADCASTD 0(DX), Y10
	VPBROADCASTD 4(DX), Y11
	VPBROADCASTD 8(DX), Y12
	VPBROADCASTD 12(DX), Y13
	VPBROADCASTD 16(DX), Y14
	VPSLLD       $1, Y14, Y14 // negxXQ24[4] << 1

grouploop:
	VMOVDQU 0(R8), Y0
	VMOVDQU 32(R8), Y1
	VMOVDQU 64(R8), Y2
	VMOVDQU 96(R8), Y3
	VMOVDQU 128(R8), Y4
	VMOVDQA Y9, Y5

	// Row 0
	VMOVDQA Y10, Y6
	MLA_M(4, Y1)
	MLA_M(8, Y2)
	MLA_M(12, Y3)
	MLA_M(16, Y4)
	VPSLLD  $1, Y6, Y6
	MLA_M(0, Y0)
	SMLAWB_AVX2(Y0)

	// Row 1
	VMOVDQA Y11, Y6
	MLA_M(28, Y2)
	MLA_M(32, Y3)
	MLA_M(36, Y4)
	VPSLLD  $1, Y6, Y6
	MLA_M(24, Y1)
	SMLAWB_AVX2(Y1)

	// Row 2
	VMOVDQA Y12, Y6
	MLA_M(52, Y3)
	MLA_M(56, Y4)
	VPSLLD  $1, Y6, Y6
	MLA_M(48, Y2)
	SMLAWB_AVX2(Y2)

	// Row 3
	VMOVDQA Y13, Y6
	MLA_M(76, Y4)
	VPSLLD  $1, Y6, Y6
	MLA_M(72, Y3)
	SMLAWB_AVX2(Y3)

	// Row 4
	VMOVDQA Y14, Y6
	MLA_M(96, Y4)
	SMLAWB_AVX2(Y4)

	VMOVDQU Y5, (DI)
	ADDQ    $160, R8
	ADDQ    $32, DI
	DECQ    CX
	JNE     grouploop
	VZEROUPPER
	RET
