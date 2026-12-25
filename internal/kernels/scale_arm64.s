//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// func scaleNEON(dst, src *float32, gain float32, blocks int)
TEXT ·scaleNEON(SB), NOSPLIT, $0-32
	MOVD  dst+0(FP), R0
	MOVD  src+8(FP), R1
	MOVWU gain+16(FP), R3
	VDUP  R3, V2.S4
	MOVD  blocks+24(FP), R2

floop:
	VLD1.P 16(R1), [V0.S4]
	VFMUL  V2.S4, V0.S4, V0.S4
	VST1.P [V0.S4], 16(R0)
	SUBS   $1, R2
	BNE    floop
	RET

// func scaleInt32NEON(dst *float32, src *int32, gain float32, blocks int)
TEXT ·scaleInt32NEON(SB), NOSPLIT, $0-32
	MOVD  dst+0(FP), R0
	MOVD  src+8(FP), R1
	MOVWU gain+16(FP), R3
	VDUP  R3, V2.S4
	MOVD  blocks+24(FP), R2

iloop:
	VLD1.P 16(R1), [V0.S4]
	VSCVTF V0.S4, V0.S4
	VFMUL  V2.S4, V0.S4, V0.S4
	VST1.P [V0.S4], 16(R0)
	SUBS   $1, R2
	BNE    iloop
	RET

// func sum32NEON(dst, a, b *float32, blocks int)
TEXT ·sum32NEON(SB), NOSPLIT, $0-32
	MOVD dst+0(FP), R0
	MOVD a+8(FP), R1
	MOVD b+16(FP), R2
	MOVD blocks+24(FP), R3

sumloop:
	VLD1.P 32(R1), [V0.S4, V1.S4]
	VLD1.P 32(R2), [V2.S4, V3.S4]
	VFADD  V2.S4, V0.S4, V0.S4
	VFADD  V3.S4, V1.S4, V1.S4
	VST1.P [V0.S4, V1.S4], 32(R0)
	SUBS   $1, R3
	BNE    sumloop
	RET

// func mul32NEON(dst, a, b *float32, blocks int)
TEXT ·mul32NEON(SB), NOSPLIT, $0-32
	MOVD dst+0(FP), R0
	MOVD a+8(FP), R1
	MOVD b+16(FP), R2
	MOVD blocks+24(FP), R3

mulloop:
	VLD1.P 32(R1), [V0.S4, V1.S4]
	VLD1.P 32(R2), [V2.S4, V3.S4]
	VFMUL  V2.S4, V0.S4, V0.S4
	VFMUL  V3.S4, V1.S4, V1.S4
	VST1.P [V0.S4, V1.S4], 32(R0)
	SUBS   $1, R3
	BNE    mulloop
	RET
