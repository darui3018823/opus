//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// func haar1NEON(dst, src *float32, blocks int)
// A block is four adjacent pairs.
TEXT ·haar1NEON(SB), NOSPLIT, $0-24
	MOVD dst+0(FP), R0
	MOVD src+8(FP), R1
	MOVD blocks+16(FP), R2
	MOVD $0x3f3504f3, R3
	VDUP R3, V7.S4

loop:
	VLD1.P 32(R1), [V0.S4, V1.S4]
	VFMUL  V7.S4, V0.S4, V0.S4
	VFMUL  V7.S4, V1.S4, V1.S4
	VUZP1  V1.S4, V0.S4, V2.S4 // first of each pair
	VUZP2  V1.S4, V0.S4, V3.S4 // second
	VFADD  V3.S4, V2.S4, V4.S4
	VFSUB  V3.S4, V2.S4, V5.S4
	VZIP1  V5.S4, V4.S4, V0.S4
	VZIP2  V5.S4, V4.S4, V1.S4
	VST1.P [V0.S4, V1.S4], 32(R0)
	SUBS   $1, R2
	BNE    loop
	RET

// func haar2NEON(dst, src *float32, blocks int)
// A block is two pairs of two-element rows.
TEXT ·haar2NEON(SB), NOSPLIT, $0-24
	MOVD dst+0(FP), R0
	MOVD src+8(FP), R1
	MOVD blocks+16(FP), R2
	MOVD $0x3f3504f3, R3
	VDUP R3, V7.S4

loop:
	VLD1.P 32(R1), [V0.S4, V1.S4]
	VFMUL  V7.S4, V0.S4, V0.S4
	VFMUL  V7.S4, V1.S4, V1.S4
	VZIP1  V1.D2, V0.D2, V2.D2 // first rows
	VZIP2  V1.D2, V0.D2, V3.D2 // second rows
	VFADD  V3.S4, V2.S4, V4.S4
	VFSUB  V3.S4, V2.S4, V5.S4
	VZIP1  V5.D2, V4.D2, V0.D2
	VZIP2  V5.D2, V4.D2, V1.D2
	VST1.P [V0.S4, V1.S4], 32(R0)
	SUBS   $1, R2
	BNE    loop
	RET

// func haarRowsNEON(dst, src *float32, stride, pairs int)
// stride is a multiple of 4.
TEXT ·haarRowsNEON(SB), NOSPLIT, $0-32
	MOVD dst+0(FP), R0
	MOVD src+8(FP), R1
	MOVD stride+16(FP), R2
	MOVD pairs+24(FP), R3
	MOVD $0x3f3504f3, R4
	VDUP R4, V7.S4

pair:
	ADD R2<<2, R1, R5 // second row
	ADD R2<<2, R0, R6
	MOVD R2, R7

row:
	VLD1.P 16(R1), [V0.S4]
	VLD1.P 16(R5), [V1.S4]
	VFMUL  V7.S4, V0.S4, V0.S4
	VFMUL  V7.S4, V1.S4, V1.S4
	VFADD  V1.S4, V0.S4, V2.S4
	VFSUB  V1.S4, V0.S4, V3.S4
	VST1.P [V2.S4], 16(R0)
	VST1.P [V3.S4], 16(R6)
	SUBS   $4, R7
	BNE    row
	MOVD   R5, R1
	MOVD   R6, R0
	SUBS   $1, R3
	BNE    pair
	RET

// func stereoMergeNEON(x, y *float32, mid, lgain, rgain float32, blocks int)
TEXT ·stereoMergeNEON(SB), NOSPLIT, $0-40
	MOVD  x+0(FP), R0
	MOVD  y+8(FP), R1
	MOVWU mid+16(FP), R3
	VDUP  R3, V5.S4
	MOVWU lgain+20(FP), R3
	VDUP  R3, V6.S4
	MOVWU rgain+24(FP), R3
	VDUP  R3, V7.S4
	MOVD  blocks+32(FP), R2

loop:
	VLD1   (R0), [V0.S4]
	VLD1   (R1), [V1.S4]
	VFMUL  V5.S4, V0.S4, V0.S4
	VFSUB  V1.S4, V0.S4, V2.S4
	VFADD  V1.S4, V0.S4, V3.S4
	VFMUL  V6.S4, V2.S4, V2.S4
	VFMUL  V7.S4, V3.S4, V3.S4
	VST1.P [V2.S4], 16(R0)
	VST1.P [V3.S4], 16(R1)
	SUBS   $1, R2
	BNE    loop
	RET
