//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// func pitchScoresNEON(scores, peaks, xcorr, leaving, entering *float32, blocks int, energy, slack float32) float32
TEXT ·pitchScoresNEON(SB), NOSPLIT, $0-60
	MOVD  scores+0(FP), R0
	MOVD  peaks+8(FP), R1
	MOVD  xcorr+16(FP), R2
	MOVD  leaving+24(FP), R3
	MOVD  entering+32(FP), R4
	MOVD  blocks+40(FP), R5
	FMOVS energy+48(FP), F20
	VDUP  V20.S[0], V20.S4
	FMOVS slack+52(FP), F21
	VDUP  V21.S[0], V21.S4
	MOVW  $0x2B8CBCCC, R6 // 1e-12
	VDUP  R6, V22.S4
	MOVW  $0x3F7FBE77, R6 // 0.999
	VDUP  R6, V23.S4
	VEOR  V31.B16, V31.B16, V31.B16

loop:
	VLD1.P 16(R4), [V0.S4]
	VLD1.P 16(R3), [V1.S4]
	VFMUL  V0.S4, V0.S4, V0.S4
	VFMUL  V1.S4, V1.S4, V1.S4
	VFSUB  V1.S4, V0.S4, V0.S4       // change of the energy after each lag
	VEXT   $12, V0.B16, V31.B16, V1.B16
	VFADD  V1.S4, V0.S4, V1.S4
	VEXT   $8, V1.B16, V31.B16, V2.B16
	VFADD  V2.S4, V1.S4, V1.S4       // running sums of V0
	VFSUB  V0.S4, V1.S4, V0.S4
	VFADD  V0.S4, V20.S4, V0.S4
	VFSUB  V21.S4, V0.S4, V0.S4
	VFMAX  V23.S4, V0.S4, V0.S4      // denominators
	VDUP   V1.S[3], V1.S4
	VFADD  V1.S4, V20.S4, V20.S4
	VLD1.P 16(R2), [V4.S4]
	VFCMGT V31.S4, V4.S4, V3.S4
	VAND   V3.B16, V4.B16, V4.B16   // zero for a NaN
	VFMUL  V22.S4, V4.S4, V4.S4
	VFMUL  V4.S4, V4.S4, V4.S4
	VFDIV  V0.S4, V4.S4, V4.S4
	VST1.P [V4.S4], 16(R0)

	VLD1.P 16(R4), [V0.S4]
	VLD1.P 16(R3), [V1.S4]
	VFMUL  V0.S4, V0.S4, V0.S4
	VFMUL  V1.S4, V1.S4, V1.S4
	VFSUB  V1.S4, V0.S4, V0.S4       // change of the energy after each lag
	VEXT   $12, V0.B16, V31.B16, V1.B16
	VFADD  V1.S4, V0.S4, V1.S4
	VEXT   $8, V1.B16, V31.B16, V2.B16
	VFADD  V2.S4, V1.S4, V1.S4       // running sums of V0
	VFSUB  V0.S4, V1.S4, V0.S4
	VFADD  V0.S4, V20.S4, V0.S4
	VFSUB  V21.S4, V0.S4, V0.S4
	VFMAX  V23.S4, V0.S4, V0.S4      // denominators
	VDUP   V1.S[3], V1.S4
	VFADD  V1.S4, V20.S4, V20.S4
	VLD1.P 16(R2), [V5.S4]
	VFCMGT V31.S4, V5.S4, V3.S4
	VAND   V3.B16, V5.B16, V5.B16   // zero for a NaN
	VFMUL  V22.S4, V5.S4, V5.S4
	VFMUL  V5.S4, V5.S4, V5.S4
	VFDIV  V0.S4, V5.S4, V5.S4
	VST1.P [V5.S4], 16(R0)

	VFMAX  V5.S4, V4.S4, V4.S4
	VFMAXP V4.S4, V4.S4, V4.S4
	VFMAXP V4.S4, V4.S4, V4.S4
	FMOVS  F4, (R1)
	ADD    $4, R1
	SUBS   $1, R5
	BNE    loop

	FMOVS F20, ret+56(FP)
	RET
