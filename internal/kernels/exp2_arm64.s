//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// func exp2NEON(dst, src *float32, pairs int, frac *[64]float64, consts *[10]float64) int
// Evaluates 2 float32 inputs per iteration in float64 NEON (V.D2), matching Exp2 bit-for-bit.
TEXT ·exp2NEON(SB), NOSPLIT, $0-48
	MOVD dst+0(FP), R0
	MOVD src+8(FP), R1
	MOVD pairs+16(FP), R2
	MOVD frac+24(FP), R3
	MOVD consts+32(FP), R4

	// Load scalar float64 constants duplicated into V.D2.
	MOVD 0(R4), R5
	VDUP R5, V20.D2 // -120
	MOVD 8(R4), R5
	VDUP R5, V21.D2 // 120
	MOVD 16(R4), R5
	VDUP R5, V22.D2 // 128
	MOVD 24(R4), R5
	VDUP R5, V23.D2 // 64
	MOVD 32(R4), R5
	VDUP R5, V24.D2 // 1/64
	MOVD 40(R4), R5
	VDUP R5, V25.D2 // c1
	MOVD 48(R4), R5
	VDUP R5, V26.D2 // c2
	MOVD 56(R4), R5
	VDUP R5, V27.D2 // c3
	MOVD 64(R4), R5
	VDUP R5, V28.D2 // c4
	MOVD 72(R4), R5
	VDUP R5, V29.D2 // c5

	MOVD $0, R6                // done pairs
	MOVD $((1<<29) - 1), R14   // low 29-bit mask
	MOVD $((1<<28) - 64), R15  // tie window start
	MOVD $(128 << 52), R16     // exponent bias 128

exp2loop:
	VLD1    (R1), [V0.S2]
	VFCVTL  V0.S2, V1.D2        // x64
	VFCMGT  V20.D2, V1.D2, V2.D2 // x > -120
	VFCMGT  V1.D2, V21.D2, V3.D2 // 120 > x
	VAND    V2.B16, V3.B16, V2.B16
	VMOV    V2.D[0], R7
	VMOV    V2.D[1], R8
	AND     R8, R7, R7
	CMN     $1, R7
	BNE     exp2done

	VFADD   V22.D2, V1.D2, V1.D2 // x64 + 128
	VFMUL   V23.D2, V1.D2, V2.D2 // (x64 + 128) * 64
	VFCVTZU V2.D2, V3.D2         // k (uint64)
	VUCVTF  V3.D2, V4.D2         // float64(k)
	VFMUL   V24.D2, V4.D2, V4.D2 // float64(k) * (1/64)
	VFSUB   V4.D2, V1.D2, V4.D2  // r

	// Horner polynomial in float64 without fused ops:
	// p = c1 + r*(c2 + r*(c3 + r*(c4 + r*c5)))
	VFMUL V29.D2, V4.D2, V5.D2
	VFADD V28.D2, V5.D2, V5.D2
	VFMUL V5.D2, V4.D2, V5.D2
	VFADD V27.D2, V5.D2, V5.D2
	VFMUL V5.D2, V4.D2, V5.D2
	VFADD V26.D2, V5.D2, V5.D2
	VFMUL V5.D2, V4.D2, V5.D2
	VFADD V25.D2, V5.D2, V5.D2

	// Table lookup t = exp2Frac[k & 63].
	VMOV V3.D[0], R7
	VMOV V3.D[1], R8
	AND  $63, R7, R9
	AND  $63, R8, R10
	MOVD (R3)(R9<<3), R11
	MOVD (R3)(R10<<3), R12
	VMOV R11, V6.D[0]
	VMOV R12, V6.D[1]

	// y = t + t*(r*p)
	VFMUL V5.D2, V4.D2, V5.D2
	VFMUL V5.D2, V6.D2, V5.D2
	VFADD V5.D2, V6.D2, V6.D2

	// Tie-window check on both float64 bit patterns.
	VMOV V6.D[0], R11
	VMOV V6.D[1], R12
	AND  R14, R11, R9
	SUB  R15, R9, R9
	CMP  $128, R9
	BLS  exp2done
	AND  R14, R12, R10
	SUB  R15, R10, R10
	CMP  $128, R10
	BLS  exp2done

	// Exponent adjust: bits + (k>>6)<<52 - 128<<52.
	LSR  $6, R7, R7
	LSR  $6, R8, R8
	LSL  $52, R7, R7
	LSL  $52, R8, R8
	ADD  R7, R11, R11
	ADD  R8, R12, R12
	SUB  R16, R11, R11
	SUB  R16, R12, R12
	VMOV R11, V6.D[0]
	VMOV R12, V6.D[1]

	VFCVTN V6.D2, V0.S2
	VST1.P [V0.S2], 8(R0)
	ADD    $8, R1
	ADD    $1, R6
	CMP    R2, R6
	BLT    exp2loop

exp2done:
	MOVD R6, ret+40(FP)
	RET
