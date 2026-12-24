//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// func countBelowNEON(x *float32, scale float32, blocks int, n *[3]int)
TEXT ·countBelowNEON(SB), NOSPLIT, $0-32
	MOVD  x+0(FP), R0
	FMOVS scale+8(FP), F16
	MOVD  blocks+16(FP), R1
	MOVD  n+24(FP), R2
	VDUP  V16.S[0], V16.S4
	FMOVS $0.25, F17
	VDUP  V17.S[0], V17.S4
	MOVD  $0x3d800000, R3    // 1/16
	VDUP  R3, V18.S4
	MOVD  $0x3c800000, R3    // 1/64
	VDUP  R3, V19.S4
	VEOR  V0.B16, V0.B16, V0.B16
	VEOR  V1.B16, V1.B16, V1.B16
	VEOR  V2.B16, V2.B16, V2.B16

count:
	VLD1.P 16(R0), [V3.S4]
	VFMUL  V3.S4, V3.S4, V3.S4
	VFMUL  V16.S4, V3.S4, V3.S4
	VFCMGT V3.S4, V17.S4, V4.S4
	VFCMGT V3.S4, V18.S4, V5.S4
	VFCMGT V3.S4, V19.S4, V6.S4
	VSUB   V4.S4, V0.S4, V0.S4
	VSUB   V5.S4, V1.S4, V1.S4
	VSUB   V6.S4, V2.S4, V2.S4
	SUBS   $1, R1
	BNE    count
	VADDV  V0.S4, V0
	VADDV  V1.S4, V1
	VADDV  V2.S4, V2
	FMOVS  F0, R3
	FMOVS  F1, R4
	FMOVS  F2, R5
	MOVD   R3, (R2)
	MOVD   R4, 8(R2)
	MOVD   R5, 16(R2)
	RET
