//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// func innerProductF32NEON(x, y *float32, blocks int) float64
// Each block is 4 float32 samples; accumulates result += (((p0+p1)+p2)+p3)
// with separate float64 multiplies and adds (no FMA).
TEXT ·innerProductF32NEON(SB), NOSPLIT, $0-32
	MOVD x+0(FP), R0
	MOVD y+8(FP), R1
	MOVD blocks+16(FP), R2
	VEOR V0.B16, V0.B16, V0.B16 // F0 = result = 0.0

iploop:
	VLD1.P  16(R0), [V1.S4]
	VLD1.P  16(R1), [V2.S4]
	VFCVTL  V1.S2, V3.D2
	VFCVTL2 V1.S4, V4.D2
	VFCVTL  V2.S2, V5.D2
	VFCVTL2 V2.S4, V6.D2
	VFMUL   V5.D2, V3.D2, V3.D2 // [p0, p1]
	VFMUL   V6.D2, V4.D2, V4.D2 // [p2, p3]
	VEXT    $8, V3.B16, V3.B16, V5.B16
	FADDD   F5, F3, F3          // p0 + p1
	FADDD   F4, F3, F3          // (p0 + p1) + p2
	VEXT    $8, V4.B16, V4.B16, V6.B16
	FADDD   F6, F3, F3          // ((p0 + p1) + p2) + p3
	FADDD   F3, F0, F0          // result += sum
	SUBS    $1, R2
	BNE     iploop

	FMOVD F0, ret+24(FP)
	RET

// func energyF32NEON(x *float32, blocks int) float64
TEXT ·energyF32NEON(SB), NOSPLIT, $0-24
	MOVD x+0(FP), R0
	MOVD blocks+8(FP), R1
	VEOR V0.B16, V0.B16, V0.B16 // F0 = result = 0.0

enloop:
	VLD1.P  16(R0), [V1.S4]
	VFCVTL  V1.S2, V3.D2
	VFCVTL2 V1.S4, V4.D2
	VFMUL   V3.D2, V3.D2, V3.D2 // [p0, p1]
	VFMUL   V4.D2, V4.D2, V4.D2 // [p2, p3]
	VEXT    $8, V3.B16, V3.B16, V5.B16
	FADDD   F5, F3, F3          // p0 + p1
	FADDD   F4, F3, F3          // (p0 + p1) + p2
	VEXT    $8, V4.B16, V4.B16, V6.B16
	FADDD   F6, F3, F3          // ((p0 + p1) + p2) + p3
	FADDD   F3, F0, F0          // result += sum
	SUBS    $1, R1
	BNE     enloop

	FMOVD F0, ret+16(FP)
	RET
