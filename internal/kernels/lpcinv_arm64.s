//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// SQRDMULH Vd.4S, Vn.4S, Vm.4S
#define SQRDMULH4S(vd, vn, vm) WORD $(0x6ea0b400 | ((vm)<<16) | ((vn)<<5) | (vd))
// SRSHL Vd.2D, Vn.2D, Vm.2D (signed rounding shift; negative Vm = right shift)
#define SRSHL2D(vd, vn, vm)    WORD $(0x4ee05400 | ((vm)<<16) | ((vn)<<5) | (vd))

// func lpcInvPredGainQ12NEON(aQ12 *int16, order int) int32
// Mirrors libopus silk_LPC_inverse_pred_gain_neon for even order <= 24.
// Stack holds aQA [24]int32 (96 bytes at RSP).
TEXT ·lpcInvPredGainQ12NEON(SB), NOSPLIT, $96-20
	MOVD aQ12+0(FP), R0
	MOVD order+8(FP), R1

	// Widen aQ12[0..order-1] << 12 into aQA at 0(RSP) and compute DC_resp.
	MOVD ZR, R2        // dcResp
	MOVD RSP, R3       // &aQA[0]
	MOVD R1, R4        // remaining
	MOVD R0, R5        // src ptr

loadloop:
	MOVH.P 2(R5), R6
	ADDW   R6, R2, R2
	LSLW   $12, R6
	MOVW.P R6, 4(R3)
	SUBS   $1, R4
	BNE    loadloop

	CMPW $4096, R2
	BGE  retzero

	// V20 = max_s32x4 (init MinInt32), V21 = min_s32x4 (init MaxInt32)
	MOVW $0x80000000, R6
	VDUP R6, V20.S4
	MOVW $0x7fffffff, R6
	VDUP R6, V21.S4

	MOVW $0x40000000, R2 // invGainQ30 = 1 << 30
	MOVW $16773022, R19  // aLimitQ24
	MOVW $107374, R20    // minInvGainQ30
	MOVW $0x1fffffff, R21 // math.MaxInt32 >> 2
	SUB  $1, R1, R3      // k = order - 1
	CBZ  R3, laststep

kloop:
	// Check |aQA[k]| <= aLimitQ24
	MOVW (RSP)(R3<<2), R4
	CMPW R19, R4
	BGT  retzero
	CMNW R19, R4
	BLT  retzero

	// rcQ31 = -(aQA[k] << 7)
	LSLW $7, R4, R4
	NEGW R4, R4          // R4 = rcQ31 (signed 32-bit)
	SXTW R4, R5          // R5 = int64(rcQ31)

	// rcMult1Q30 = (1<<30) - SMMUL(rcQ31, rcQ31)
	SMULL R4, R4, R6
	ASR   $32, R6
	MOVW  $0x40000000, R7
	SUBW  R6, R7, R7     // R7 = rcMult1Q30

	// invGainQ30 = SMMUL(invGainQ30, rcMult1Q30) << 2
	SMULL R2, R7, R6
	ASR   $32, R6
	LSLW  $2, R6, R2
	CMPW  R20, R2
	BLT   retzero

	// mult2Q = 32 - CLZ32(rcMult1Q30); bHeadrm = CLZ32 - 1
	CLZW  R7, R8         // R8 = clz (1..16)
	MOVD  $32, R9
	SUB   R8, R9, R9     // R9 = mult2Q (16..31)
	SUB   $1, R8, R10    // R10 = bHeadrm
	LSLW  R10, R7, R10   // R10 = b32Nrm
	ASRW  $16, R10, R11
	SDIVW R11, R21, R11  // R11 = b32Inv
	LSLW  $16, R11, R12  // result = b32Inv << 16
	SXTH  R11, R13
	SMULL R10, R13, R13
	ASR   $16, R13
	MOVW  $0x20000000, R14
	SUBW  R13, R14, R13
	LSLW  $3, R13, R13   // errQ32
	SMULL R13, R11, R13
	ASR   $16, R13
	ADDW  R13, R12, R12  // R12 = rcMult2 (32-bit)
	SXTW  R12, R13       // R13 = int64(rcMult2)

	// Vector inner loop: n = 0; n+4 <= (k+1)>>1; n += 4
	ADD  $1, R3, R14
	LSR  $1, R14         // R14 = limit = (k+1)>>1
	MOVD ZR, R15         // n = 0
	CMP  $4, R14
	BLT  scalartail

	VDUP R4, V16.S4      // rcQ31
	VDUP R12, V17.S4     // rcMult2
	NEG  R9, R10
	VDUP R10, V18.D2     // -mult2Q

vecloop:
	// tmp1 = aQA[n..n+3]; tmp2 = rev(aQA[k-n-4..k-n-1])
	ADD    R15<<2, RSP, R10
	FMOVQ  (R10), F0
	SUB    R15, R3, R11
	SUB    $4, R11
	ADD    R11<<2, RSP, R11
	FMOVQ  (R11), F1
	VREV64 V1.S4, V1.S4
	VEXT   $8, V1.B16, V1.B16, V1.B16

	SQRDMULH4S(2, 1, 16) // round(tmp2 * rcQ31 >> 31)
	SQRDMULH4S(3, 0, 16) // round(tmp1 * rcQ31 >> 31)
	VSQSUB  V2.S4, V0.S4, V4.S4
	VSQSUB  V3.S4, V1.S4, V5.S4

	VSMULL  V17.S2, V4.S2, V6.D2
	VSMULL2 V17.S4, V4.S4, V7.D2
	VSMULL  V17.S2, V5.S2, V8.D2
	VSMULL2 V17.S4, V5.S4, V9.D2
	SRSHL2D(6, 6, 18)
	SRSHL2D(7, 7, 18)
	SRSHL2D(8, 8, 18)
	SRSHL2D(9, 9, 18)

	// Narrow low 32 bits -> V0, V1; check bits [62:31] via VSHRN $31 -> V2, V3.
	VXTN    V6.D2, V0.S2
	VXTN2   V7.D2, V0.S4
	VXTN    V8.D2, V1.S2
	VXTN2   V9.D2, V1.S4
	VSHRN   $31, V6.D2, V2.S2
	VSHRN2  $31, V7.D2, V2.S4
	VSHRN   $31, V8.D2, V3.S2
	VSHRN2  $31, V9.D2, V3.S4
	VSMAX   V2.S4, V20.S4, V20.S4
	VSMIN   V2.S4, V21.S4, V21.S4
	VSMAX   V3.S4, V20.S4, V20.S4
	VSMIN   V3.S4, V21.S4, V21.S4

	VREV64  V1.S4, V1.S4
	VEXT    $8, V1.B16, V1.B16, V1.B16
	FMOVQ   F0, (R10)
	FMOVQ   F1, (R11)

	ADD  $4, R15
	SUB  R15, R14, R10
	CMP  $4, R10
	BGE  vecloop

scalartail:
	CMP  R14, R15
	BGE  knext
	SUB  $1, R9, R10     // sh = mult2Q - 1

scalarloop:
	MOVW (RSP)(R15<<2), R6  // tmp1 (sign-ext in 64-bit)
	SUB  R15, R3, R11
	SUB  $1, R11            // m = k - 1 - n
	MOVW (RSP)(R11<<2), R7  // tmp2

	// p1 = int32((int64(tmp2)*rc >> 30 + 1) >> 1)
	MUL  R5, R7, R16
	ASR  $30, R16
	ADD  $1, R16
	ASR  $1, R16
	SXTW R16, R16
	// d1 = subSat32(tmp1, p1)
	SUB  R16, R6, R16
	SXTW R16, R17
	CMP  R16, R17
	BEQ  nosat1
	ASR  $63, R16, R17
	EOR  $0x7fffffff, R17
nosat1:
	MUL  R13, R17, R16
	ASR  R10, R16
	ADD  $1, R16
	ASR  $1, R16
	SXTW R16, R17
	CMP  R16, R17
	BNE  retzero

	// p2 = int32((int64(tmp1)*rc >> 30 + 1) >> 1)
	MUL  R5, R6, R8
	ASR  $30, R8
	ADD  $1, R8
	ASR  $1, R8
	SXTW R8, R8
	SUB  R8, R7, R8
	SXTW R8, R17
	CMP  R8, R17
	BEQ  nosat2
	ASR  $63, R8, R17
	EOR  $0x7fffffff, R17
nosat2:
	MUL  R13, R17, R8
	ASR  R10, R8
	ADD  $1, R8
	ASR  $1, R8
	SXTW R8, R17
	CMP  R8, R17
	BNE  retzero

	MOVW R16, (RSP)(R15<<2)
	MOVW R8, (RSP)(R11<<2)
	ADD  $1, R15
	CMP  R14, R15
	BLT  scalarloop

knext:
	SUBS $1, R3
	BNE  kloop

laststep:
	// Check |aQA[0]| <= aLimitQ24
	MOVW 0(RSP), R4
	CMPW R19, R4
	BGT  retzero
	CMNW R19, R4
	BLT  retzero

	// Check vector overflow accumulators: max > 0 || min < -1 -> return 0.
	VSMAXV V20.S4, V0
	VSMINV V21.S4, V1
	VMOV   V0.S[0], R6
	VMOV   V1.S[0], R7
	CMPW   $0, R6
	BGT    retzero
	CMNW   $1, R7
	BLT    retzero

	// Final rcQ31, rcMult1Q30, invGainQ30
	LSLW  $7, R4, R4
	NEGW  R4, R4
	SMULL R4, R4, R6
	ASR   $32, R6
	MOVW  $0x40000000, R7
	SUBW  R6, R7, R7
	SMULL R2, R7, R6
	ASR   $32, R6
	LSLW  $2, R6, R2
	CMPW  R20, R2
	BLT   retzero
	MOVW  R2, ret+16(FP)
	RET

retzero:
	MOVW ZR, ret+16(FP)
	RET
