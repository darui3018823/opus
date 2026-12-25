//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// func deinterleave2NEON(dst0, dst1, src *float32, blocks int)
TEXT ·deinterleave2NEON(SB), NOSPLIT, $0-32
	MOVD dst0+0(FP), R0
	MOVD dst1+8(FP), R1
	MOVD src+16(FP), R2
	MOVD blocks+24(FP), R3

loop2:
	VLD2.P 32(R2), [V0.S4, V1.S4]
	VST1.P [V0.S4], 16(R0)
	VST1.P [V1.S4], 16(R1)
	SUBS   $1, R3
	BNE    loop2
	RET

// func deinterleave3NEON(dst0, dst1, dst2, src *float32, blocks int)
TEXT ·deinterleave3NEON(SB), NOSPLIT, $0-40
	MOVD dst0+0(FP), R0
	MOVD dst1+8(FP), R1
	MOVD dst2+16(FP), R2
	MOVD src+24(FP), R3
	MOVD blocks+32(FP), R4

loop3:
	VLD3.P 48(R3), [V0.S4, V1.S4, V2.S4]
	VST1.P [V0.S4], 16(R0)
	VST1.P [V1.S4], 16(R1)
	VST1.P [V2.S4], 16(R2)
	SUBS   $1, R4
	BNE    loop3
	RET

// func deinterleave4NEON(dst0, dst1, dst2, dst3, src *float32, blocks int)
TEXT ·deinterleave4NEON(SB), NOSPLIT, $0-48
	MOVD dst0+0(FP), R0
	MOVD dst1+8(FP), R1
	MOVD dst2+16(FP), R2
	MOVD dst3+24(FP), R3
	MOVD src+32(FP), R4
	MOVD blocks+40(FP), R5

loop4:
	VLD4.P 64(R4), [V0.S4, V1.S4, V2.S4, V3.S4]
	VST1.P [V0.S4], 16(R0)
	VST1.P [V1.S4], 16(R1)
	VST1.P [V2.S4], 16(R2)
	VST1.P [V3.S4], 16(R3)
	SUBS   $1, R5
	BNE    loop4
	RET

// func transpose4NEON(dst0, dst1, dst2, dst3, src *float32, stride, blocks int)
// Reads 4 rows of 4 float32s separated by stride*4 bytes, transposes 4x4, stores to dst0..dst3.
TEXT ·transpose4NEON(SB), NOSPLIT, $0-56
	MOVD dst0+0(FP), R0
	MOVD dst1+8(FP), R1
	MOVD dst2+16(FP), R2
	MOVD dst3+24(FP), R3
	MOVD src+32(FP), R4
	MOVD stride+40(FP), R5
	MOVD blocks+48(FP), R6
	LSL  $2, R5, R5 // stride in bytes

loopt4:
	VLD1   (R4), [V0.S4]
	ADD    R5, R4, R4
	VLD1   (R4), [V1.S4]
	ADD    R5, R4, R4
	VLD1   (R4), [V2.S4]
	ADD    R5, R4, R4
	VLD1   (R4), [V3.S4]
	ADD    R5, R4, R4
	VTRN1  V1.S4, V0.S4, V4.S4 // [a0, b0, a2, b2]
	VTRN2  V1.S4, V0.S4, V5.S4 // [a1, b1, a3, b3]
	VTRN1  V3.S4, V2.S4, V6.S4 // [c0, d0, c2, d2]
	VTRN2  V3.S4, V2.S4, V7.S4 // [c1, d1, c3, d3]
	VTRN1  V6.D2, V4.D2, V0.D2 // [a0, b0, c0, d0]
	VTRN1  V7.D2, V5.D2, V1.D2 // [a1, b1, c1, d1]
	VTRN2  V6.D2, V4.D2, V2.D2 // [a2, b2, c2, d2]
	VTRN2  V7.D2, V5.D2, V3.D2 // [a3, b3, c3, d3]
	VST1.P [V0.S4], 16(R0)
	VST1.P [V1.S4], 16(R1)
	VST1.P [V2.S4], 16(R2)
	VST1.P [V3.S4], 16(R3)
	SUBS   $1, R6
	BNE    loopt4
	RET
