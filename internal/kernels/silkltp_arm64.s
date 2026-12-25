//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// SMULWB_ADD computes pred += (x * c) >> 16 across 4 lanes into V0.S4.
#define SMULWB_ADD(x, c) \
	VSMULL  c.S2, x.S2, V16.D2  \
	VSMULL2 c.S4, x.S4, V17.D2  \
	VSHRN   $16, V16.D2, V16.S2 \
	VSHRN2  $16, V17.D2, V16.S4 \
	VADD    V16.S4, V0.S4, V0.S4

// func ltpSynthNEON(s, exc, res *int32, out *int32, b *[5]int16, n int)
// Processes 4 outputs per iteration (lag >= 10 ensures inputs do not alias out).
TEXT ·ltpSynthNEON(SB), NOSPLIT, $0-48
	MOVD s+0(FP), R0
	MOVD exc+8(FP), R1
	MOVD res+16(FP), R2
	MOVD out+24(FP), R3
	MOVD b+32(FP), R4
	MOVD n+40(FP), R5

	MOVH 0(R4), R6
	VDUP R6, V10.S4 // b[0]
	MOVH 2(R4), R6
	VDUP R6, V11.S4 // b[1]
	MOVH 4(R4), R6
	VDUP R6, V12.S4 // b[2]
	MOVH 6(R4), R6
	VDUP R6, V13.S4 // b[3]
	MOVH 8(R4), R6
	VDUP R6, V14.S4 // b[4]
	MOVW $2, R6
	VDUP R6, V15.S4

ltploop:
	// Load s[i..i+7]: V1 = s[i..i+3], V2 = s[i+4..i+7].
	VLD1.P 16(R0), [V1.S4]
	VLD1   (R0), [V2.S4]

	VMOV V15.B16, V0.B16
	// k=0: s[i+4..i+7] * b[0]
	SMULWB_ADD(V2, V10)
	// k=1: s[i+3..i+6] * b[1]
	VEXT $12, V2.B16, V1.B16, V3.B16
	SMULWB_ADD(V3, V11)
	// k=2: s[i+2..i+5] * b[2]
	VEXT $8, V2.B16, V1.B16, V3.B16
	SMULWB_ADD(V3, V12)
	// k=3: s[i+1..i+4] * b[3]
	VEXT $4, V2.B16, V1.B16, V3.B16
	SMULWB_ADD(V3, V13)
	// k=4: s[i+0..i+3] * b[4]
	SMULWB_ADD(V1, V14)

	VLD1.P 16(R1), [V4.S4]
	VSHL   $1, V0.S4, V0.S4
	VADD   V0.S4, V4.S4, V4.S4
	VST1.P [V4.S4], 16(R2)
	VSHL   $1, V4.S4, V4.S4
	VST1.P [V4.S4], 16(R3)

	SUBS $4, R5
	BNE  ltploop
	RET

// func gainToInt16NEON(dst *int16, src *int32, gainQ10 int32, n int)
// dst[i] = SAT16(((SMULWW(src[i], gainQ10) >> 7) + 1) >> 1)
TEXT ·gainToInt16NEON(SB), NOSPLIT, $0-32
	MOVD dst+0(FP), R0
	MOVD src+8(FP), R1
	MOVW gainQ10+16(FP), R2
	MOVD n+24(FP), R3
	VDUP R2, V10.S4

gainloop:
	VLD1.P  32(R1), [V0.S4, V1.S4]
	VSMULL  V10.S2, V0.S2, V2.D2
	VSMULL2 V10.S4, V0.S4, V3.D2
	VSMULL  V10.S2, V1.S2, V4.D2
	VSMULL2 V10.S4, V1.S4, V5.D2
	VSHRN   $16, V2.D2, V0.S2
	VSHRN2  $16, V3.D2, V0.S4
	VSHRN   $16, V4.D2, V1.S2
	VSHRN2  $16, V5.D2, V1.S4
	VSRSHR  $8, V0.S4, V0.S4
	VSRSHR  $8, V1.S4, V1.S4
	VSQXTN  V0.S4, V6.H4
	VSQXTN2 V1.S4, V6.H8
	VST1.P  [V6.H8], 16(R0)

	SUBS $8, R3
	BNE  gainloop
	RET
