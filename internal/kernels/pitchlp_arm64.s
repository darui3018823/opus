//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// The kernels of pitchlp_amd64.s. Multiplications and additions stay
// separate instructions: every product is rounded before it is added.

// func halfBand2NEON(dst, src *float32, blocks int, addMask uint32)
TEXT ·halfBand2NEON(SB), NOSPLIT, $0-28
	MOVD  dst+0(FP), R0
	MOVD  src+8(FP), R1
	MOVD  blocks+16(FP), R2
	MOVWU addMask+24(FP), R3
	VDUP  R3, V7.S4
	ADD   $8, R1, R4
	FMOVS $0.25, F5
	VDUP  V5.S[0], V5.S4
	FMOVS $0.5, F6
	VDUP  V6.S[0], V6.S4

half:
	VLD2.P 32(R1), [V0.S4, V1.S4] // src[2i-1] | src[2i]
	VLD2.P 32(R4), [V2.S4, V3.S4] // src[2i+1]
	VFMUL  V5.S4, V0.S4, V0.S4
	VFMUL  V5.S4, V2.S4, V2.S4
	VFADD  V2.S4, V0.S4, V0.S4
	VFMUL  V6.S4, V1.S4, V1.S4
	VFADD  V1.S4, V0.S4, V0.S4
	VLD1   (R0), [V1.S4]
	VFADD  V0.S4, V1.S4, V1.S4
	VBIT   V7.B16, V1.B16, V0.B16
	VST1.P [V0.S4], 16(R0)
	SUBS   $1, R2
	BNE    half
	RET

// func firInPlace16NEON(x, coef *float32, order, blocks int)
TEXT ·firInPlace16NEON(SB), NOSPLIT, $0-32
	MOVD x+0(FP), R0
	MOVD coef+8(FP), R1
	MOVD order+16(FP), R2
	MOVD blocks+24(FP), R3

firblock:
	VLD1 (R0), [V0.S4, V1.S4, V2.S4, V3.S4]
	SUB  $4, R0, R5
	MOVD R1, R6
	MOVD R2, R7

firtap:
	VLD1R.P 4(R6), [V4.S4]
	VLD1    (R5), [V16.S4, V17.S4, V18.S4, V19.S4]
	SUB     $4, R5
	VFMUL   V4.S4, V16.S4, V16.S4
	VFMUL   V4.S4, V17.S4, V17.S4
	VFMUL   V4.S4, V18.S4, V18.S4
	VFMUL   V4.S4, V19.S4, V19.S4
	VFADD   V16.S4, V0.S4, V0.S4
	VFADD   V17.S4, V1.S4, V1.S4
	VFADD   V18.S4, V2.S4, V2.S4
	VFADD   V19.S4, V3.S4, V3.S4
	SUBS    $1, R7
	BNE     firtap

	VST1 [V0.S4, V1.S4, V2.S4, V3.S4], (R0)
	SUB  $64, R0
	SUBS $1, R3
	BNE  firblock
	RET
