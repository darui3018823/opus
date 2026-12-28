//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// SQDMULH Vd.4S, Vn.4S, Vm.4S
#define VQW_SQDMULH(vd, vn, vm) WORD $(0x4ea0b400 | ((vm)<<16) | ((vn)<<5) | (vd))
// MLA Vd.4S, Vn.4S, Vm.4S (integer multiply-add, exact)
#define VQW_MLA(vd, vn, vm)     WORD $(0x4ea09400 | ((vm)<<16) | ((vn)<<5) | (vd))

// VQW_HALF evaluates 4 codebook entries at byte offset off (0 or 16) within the
// current [5][8]int32 group pointed to by R3, storing 4 scores to dstOff(R0).
#define VQW_HALF(off, dstOff) \
	FMOVQ (0+off)(R3), F0;     \
	FMOVQ (32+off)(R3), F1;    \
	FMOVQ (64+off)(R3), F2;    \
	FMOVQ (96+off)(R3), F3;    \
	FMOVQ (128+off)(R3), F4;   \
	VORR  V11.B16, V11.B16, V5.B16; \
	VORR  V27.B16, V27.B16, V6.B16; \
	VQW_MLA(6, 13, 1);         \
	VQW_MLA(6, 14, 2);         \
	VQW_MLA(6, 15, 3);         \
	VQW_MLA(6, 16, 4);         \
	VSHL  $1, V6.S4, V6.S4;    \
	VQW_MLA(6, 12, 0);         \
	VSHL  $15, V0.S4, V7.S4;   \
	VQW_SQDMULH(7, 6, 7);      \
	VADD  V7.S4, V5.S4, V5.S4; \
	VORR  V28.B16, V28.B16, V6.B16; \
	VQW_MLA(6, 18, 2);         \
	VQW_MLA(6, 19, 3);         \
	VQW_MLA(6, 20, 4);         \
	VSHL  $1, V6.S4, V6.S4;    \
	VQW_MLA(6, 17, 1);         \
	VSHL  $15, V1.S4, V7.S4;   \
	VQW_SQDMULH(7, 6, 7);      \
	VADD  V7.S4, V5.S4, V5.S4; \
	VORR  V29.B16, V29.B16, V6.B16; \
	VQW_MLA(6, 22, 3);         \
	VQW_MLA(6, 23, 4);         \
	VSHL  $1, V6.S4, V6.S4;    \
	VQW_MLA(6, 21, 2);         \
	VSHL  $15, V2.S4, V7.S4;   \
	VQW_SQDMULH(7, 6, 7);      \
	VADD  V7.S4, V5.S4, V5.S4; \
	VORR  V30.B16, V30.B16, V6.B16; \
	VQW_MLA(6, 25, 4);         \
	VSHL  $1, V6.S4, V6.S4;    \
	VQW_MLA(6, 24, 3);         \
	VSHL  $15, V3.S4, V7.S4;   \
	VQW_SQDMULH(7, 6, 7);      \
	VADD  V7.S4, V5.S4, V5.S4; \
	VSHL  $1, V31.S4, V6.S4;   \
	VQW_MLA(6, 26, 4);         \
	VSHL  $15, V4.S4, V7.S4;   \
	VQW_SQDMULH(7, 6, 7);      \
	VADD  V7.S4, V5.S4, V5.S4; \
	FMOVQ F5, dstOff(R0)

// func vqwmatScoresNEON(out *int32, xxQ17 *[25]int32, negxXQ24 *[5]int32, cbCols *[5][8]int32, groups int)
TEXT ·vqwmatScoresNEON(SB), NOSPLIT, $0-40
	MOVD out+0(FP), R0
	MOVD xxQ17+8(FP), R1
	MOVD negxXQ24+16(FP), R2
	MOVD cbCols+24(FP), R3
	MOVD groups+32(FP), R4

	MOVW $32801, R5
	VDUP R5, V11.S4

	// Broadcast the 15 used entries of xxQ17 into V12..V26.
	MOVW 0(R1), R5;  VDUP R5, V12.S4
	MOVW 4(R1), R5;  VDUP R5, V13.S4
	MOVW 8(R1), R5;  VDUP R5, V14.S4
	MOVW 12(R1), R5; VDUP R5, V15.S4
	MOVW 16(R1), R5; VDUP R5, V16.S4
	MOVW 24(R1), R5; VDUP R5, V17.S4
	MOVW 28(R1), R5; VDUP R5, V18.S4
	MOVW 32(R1), R5; VDUP R5, V19.S4
	MOVW 36(R1), R5; VDUP R5, V20.S4
	MOVW 48(R1), R5; VDUP R5, V21.S4
	MOVW 52(R1), R5; VDUP R5, V22.S4
	MOVW 56(R1), R5; VDUP R5, V23.S4
	MOVW 72(R1), R5; VDUP R5, V24.S4
	MOVW 76(R1), R5; VDUP R5, V25.S4
	MOVW 96(R1), R5; VDUP R5, V26.S4

	// Broadcast negxXQ24[0..4] into V27..V31.
	MOVW 0(R2), R5;  VDUP R5, V27.S4
	MOVW 4(R2), R5;  VDUP R5, V28.S4
	MOVW 8(R2), R5;  VDUP R5, V29.S4
	MOVW 12(R2), R5; VDUP R5, V30.S4
	MOVW 16(R2), R5; VDUP R5, V31.S4

grouploop:
	VQW_HALF(0, 0)
	VQW_HALF(16, 16)
	ADD  $160, R3
	ADD  $32, R0
	SUBS $1, R4
	BNE  grouploop
	RET
