//go:build arm64 && go1.27 && !purego

#include "textflag.h"

DATA stereoSteps4NEON<>+0(SB)/4, $1
DATA stereoSteps4NEON<>+4(SB)/4, $2
DATA stereoSteps4NEON<>+8(SB)/4, $3
DATA stereoSteps4NEON<>+12(SB)/4, $4
GLOBL stereoSteps4NEON<>(SB), RODATA|NOPTR, $16

// func silkExcitationNEON(exc *int32, pulses *int16, offsetQ14 int32, seed *int32, lcg *[3][4]uint32, n int)
TEXT ·silkExcitationNEON(SB), NOSPLIT, $0-48
	MOVD exc+0(FP), R0
	MOVD pulses+8(FP), R1
	MOVW offsetQ14+16(FP), R2
	MOVD seed+24(FP), R3
	MOVD lcg+32(FP), R4
	MOVD n+40(FP), R5

	VDUP R2, V14.S4        // offsetQ14
	MOVW $1280, R6
	VDUP R6, V15.S4        // QUANT_LEVEL_ADJUST_Q14
	VEOR V31.B16, V31.B16, V31.B16

	VLD1 (R4), [V12.S4, V13.S4] // V12=a^(k+1), V13=increments
	MOVW 32(R4), R6
	VDUP R6, V11.S4        // a
	MOVW 36(R4), R6
	VDUP R6, V10.S4        // a^2
	MOVW (R3), R6
	VDUP R6, V7.S4         // u

excloop:
	VLD1.P 8(R1), [V0.H4]
	VSXTL  V0.H4, V0.S4

	// Doubling prefix sum q[k] = sum_{j<=k} a^(k-j)*p[j].
	VEXT $12, V0.B16, V31.B16, V1.B16
	VMUL V11.S4, V1.S4, V1.S4
	VADD V1.S4, V0.S4, V1.S4

	VEXT $8, V1.B16, V31.B16, V2.B16
	VMUL V10.S4, V2.S4, V2.S4
	VADD V2.S4, V1.S4, V2.S4

	// V4 = seeds after adding each pulse.
	VMUL V12.S4, V7.S4, V4.S4
	VADD V13.S4, V4.S4, V4.S4
	VADD V2.S4, V4.S4, V4.S4
	VDUP V4.S[3], V7.S4

	// Seed before adding pulse -> sign mask in V4.
	VSUB  V0.S4, V4.S4, V4.S4
	VSSHR $31, V4.S4, V4.S4

	// sgn(p) = (p < 0 ? -1 : 0) - (p > 0 ? -1 : 0) -> -1, 0, +1.
	VCMGT V31.S4, V0.S4, V5.S4 // p > 0 ? -1 : 0
	VCMGT V0.S4, V31.S4, V6.S4 // p < 0 ? -1 : 0
	VSUB  V5.S4, V6.S4, V5.S4
	VMUL  V15.S4, V5.S4, V5.S4

	VSHL   $14, V0.S4, V1.S4
	VSUB   V5.S4, V1.S4, V1.S4
	VADD   V14.S4, V1.S4, V1.S4
	VEOR   V4.B16, V1.B16, V1.B16
	VSUB   V4.S4, V1.S4, V1.S4
	VST1.P [V1.S4], 16(R0)

	SUBS $4, R5
	BNE  excloop

	VMOV V7.S[0], R6
	MOVW R6, (R3)
	RET

// func stereoMSToLRNEON(left, right, mid, side *int16, predQ13, deltaQ13 *[2]int32, n int)
TEXT ·stereoMSToLRNEON(SB), NOSPLIT, $0-56
	MOVD left+0(FP), R0
	MOVD right+8(FP), R1
	MOVD mid+16(FP), R2
	MOVD side+24(FP), R3
	MOVD predQ13+32(FP), R4
	MOVD deltaQ13+40(FP), R5
	MOVD n+48(FP), R6

	MOVD $stereoSteps4NEON<>(SB), R7
	VLD1 (R7), [V10.S4]

	MOVW 0(R5), R8
	VDUP R8, V14.S4 // delta0
	MOVW 4(R5), R8
	VDUP R8, V15.S4 // delta1
	MOVW 0(R4), R8
	VDUP R8, V12.S4 // pred0
	MOVW 4(R4), R8
	VDUP R8, V13.S4 // pred1

	VMUL V10.S4, V14.S4, V0.S4
	VMUL V10.S4, V15.S4, V1.S4
	VADD V0.S4, V12.S4, V12.S4 // initial pred0[1..4]
	VADD V1.S4, V13.S4, V13.S4 // initial pred1[1..4]
	VSHL $2, V14.S4, V14.S4    // 4 * delta0
	VSHL $2, V15.S4, V15.S4    // 4 * delta1

	ADD $2, R2, R8 // mid + 1
	ADD $4, R2, R9 // mid + 2
	ADD $2, R3, R3 // side + 1

msloop:
	VLD1.P 8(R2), [V0.H4] // mid[i..i+3]
	VLD1.P 8(R8), [V1.H4] // mid[i+1..i+4]
	VLD1.P 8(R9), [V2.H4] // mid[i+2..i+5]
	VLD1.P 8(R3), [V3.H4] // side[i+1..i+4]
	VSXTL  V0.H4, V0.S4
	VSXTL  V1.H4, V1.S4   // m
	VSXTL  V2.H4, V2.S4
	VSXTL  V3.H4, V3.S4   // side

	VADD    V2.S4, V0.S4, V0.S4
	VADD    V1.S4, V0.S4, V0.S4
	VADD    V1.S4, V0.S4, V0.S4
	VSHL    $9, V0.S4, V0.S4
	VSHL    $8, V3.S4, V3.S4

	// smulww(V0, V12)
	VSMULL  V12.S2, V0.S2, V4.D2
	VSMULL2 V12.S4, V0.S4, V5.D2
	VSHRN   $16, V4.D2, V4.S2
	VSHRN2  $16, V5.D2, V4.S4
	VADD    V4.S4, V3.S4, V3.S4

	// smulww(m<<11, V13)
	VSHL    $11, V1.S4, V6.S4
	VSMULL  V13.S2, V6.S2, V4.D2
	VSMULL2 V13.S4, V6.S4, V5.D2
	VSHRN   $16, V4.D2, V4.S2
	VSHRN2  $16, V5.D2, V4.S4
	VADD    V4.S4, V3.S4, V3.S4

	// s = sat16(((sum >> 7) + 1) >> 1)
	VSRSHR $8, V3.S4, V3.S4
	VSQXTN V3.S4, V3.H4
	VSXTL  V3.H4, V3.S4

	// left = sat16(m + s), right = sat16(m - s)
	VADD   V3.S4, V1.S4, V4.S4
	VSUB   V3.S4, V1.S4, V5.S4
	VSQXTN V4.S4, V4.H4
	VSQXTN V5.S4, V5.H4
	VST1.P [V4.H4], 8(R0)
	VST1.P [V5.H4], 8(R1)

	VADD V14.S4, V12.S4, V12.S4
	VADD V15.S4, V13.S4, V13.S4

	SUBS $4, R6
	BNE  msloop
	RET
