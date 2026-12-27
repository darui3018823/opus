//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// SCALE4 sets v[i] = int32((int64(v[i]) * int64(V20)) >> 16) for all four
// lanes of v using t0, t1 as 64-bit scratch.
#define SCALE4(v, t0, t1) \
	VSMULL  V20.S2, v.S2, t0.D2  \
	VSMULL2 V20.S4, v.S4, t1.D2  \
	VSHRN   $16, t0.D2, v.S2     \
	VSHRN2  $16, t1.D2, v.S4

// func scaleQ16NEON(x *int32, gain int32, blocks int)
// Each block is 4 int32 elements.
TEXT ·scaleQ16NEON(SB), NOSPLIT, $0-24
	MOVD x+0(FP), R0
	MOVW gain+8(FP), R1
	MOVD blocks+16(FP), R2
	VDUP R1, V20.S4

	CMP  $2, R2
	BLT  tail4

loop8:
	FLDPQ   (R0), (F0, F1)
	SCALE4(V0, V2, V3)
	SCALE4(V1, V4, V5)
	FSTPQ.P (F0, F1), 32(R0)
	SUB     $2, R2
	CMP     $2, R2
	BGE     loop8

tail4:
	CBZ   R2, done
	FMOVQ (R0), F0
	SCALE4(V0, V2, V3)
	FMOVQ F0, (R0)

done:
	RET

// func scaleInt16Q16NEON(dst *int32, src *int16, gain int32, blocks int)
// Each block is 8 int16 -> 8 int32 elements.
TEXT ·scaleInt16Q16NEON(SB), NOSPLIT, $0-32
	MOVD dst+0(FP), R0
	MOVD src+8(FP), R1
	MOVW gain+16(FP), R2
	MOVD blocks+24(FP), R3
	VDUP R2, V20.S4

loopi16:
	VLD1.P  16(R1), [V0.H8]
	VSXTL   V0.H4, V1.S4
	VSXTL2  V0.H8, V2.S4
	SCALE4(V1, V3, V4)
	SCALE4(V2, V5, V6)
	FSTPQ.P (F1, F2), 32(R0)
	SUBS    $1, R3
	BNE     loopi16
	RET
