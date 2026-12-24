//go:build arm64 && go1.27 && !purego

#include "textflag.h"
#include "go_asm.h"

DATA nlsfUp<>+0(SB)/8, $0x0000000000000000
DATA nlsfUp<>+8(SB)/8, $0x0001000100010001
GLOBL nlsfUp<>(SB), RODATA|NOPTR, $16

DATA nlsfCand<>+0(SB)/8, $0x0003000200010000
DATA nlsfCand<>+8(SB)/8, $0x0007000600050004
GLOBL nlsfCand<>(SB), RODATA|NOPTR, $16

DATA nlsfLane<>+0(SB)/8, $0x00000000ffffffff
DATA nlsfLane<>+8(SB)/8, $0x0000000000000000
DATA nlsfLane<>+16(SB)/8, $0xffffffff00000000
DATA nlsfLane<>+24(SB)/8, $0x0000000000000000
DATA nlsfLane<>+32(SB)/8, $0x0000000000000000
DATA nlsfLane<>+40(SB)/8, $0x00000000ffffffff
DATA nlsfLane<>+48(SB)/8, $0x0000000000000000
DATA nlsfLane<>+56(SB)/8, $0xffffffff00000000
GLOBL nlsfLane<>(SB), RODATA|NOPTR, $64

DATA nlsfDup<>+0(SB)/8, $0x0302010003020100
DATA nlsfDup<>+8(SB)/8, $0x0302010003020100
DATA nlsfDup<>+16(SB)/8, $0x0706050407060504
DATA nlsfDup<>+24(SB)/8, $0x0706050407060504
DATA nlsfDup<>+32(SB)/8, $0x0b0a09080b0a0908
DATA nlsfDup<>+40(SB)/8, $0x0b0a09080b0a0908
DATA nlsfDup<>+48(SB)/8, $0x0f0e0d0c0f0e0d0c
DATA nlsfDup<>+56(SB)/8, $0x0f0e0d0c0f0e0d0c
GLOBL nlsfDup<>(SB), RODATA|NOPTR, $64

// func nlsfSearchNEON(s *NLSFSearch, shape *NLSFShape, order int) (rd int32, best int)
//
// V0 holds the states, V1 their costs, V12 the OR of all costs. V20 to V31
// are constants.
TEXT ·nlsfSearchNEON(SB), NOSPLIT, $0-40
	MOVD  s+0(FP), R0
	MOVD  shape+8(FP), R1
	MOVD  order+16(FP), R2
	MOVW  NLSFSearch_MuQ20(R0), R3
	MOVD  NLSFSearch_Limit(R0), R4
	MOVD  $nlsfLane<>(SB), R5
	MOVD  $nlsfDup<>(SB), R6
	ADD   $NLSFSearch_sel, R0, R7
	ADD   $NLSFSearch_ind, R0, R8
	ADD   $NLSFSearch_XQ10, R0, R9
	ADD   $NLSFSearch_WQ5, R0, R10
	ADD   $NLSFShape_rates, R1, R11
	ADD   $NLSFShape_rest, R1, R12
	ADD   $NLSFShape_pred, R1, R13
	SUB   $1, R2, R14
	SUB   $2, R2, R15
	VDUP  R3, V20.H8
	MOVH  NLSFSearch_StepQ16(R0), R16
	VDUP  R16, V21.H8
	MOVH  NLSFSearch_InvStepQ6(R0), R16
	VDUP  R16, V22.H8
	MOVD  $nlsfUp<>(SB), R16
	VLD1  (R16), [V23.H8]
	MOVD  $nlsfCand<>(SB), R16
	VLD1  (R16), [V24.H8]
	MOVW  $-10, R16
	VDUP  R16, V25.S4
	MOVW  $9, R16
	VDUP  R16, V26.S4
	MOVW  $102, R16
	VDUP  R16, V27.H8
	MOVW  $3, R16
	VDUP  R16, V28.H8
	MOVW  $43, R16
	VDUP  R16, V29.H8
	MOVW  $108, R16
	VDUP  R16, V30.H8
	MOVW  $0xff04, R16
	VDUP  R16, V31.H8
	MOVW  $1, R16
	VDUP  R16, V18.H8
	MOVW  $-1, R16
	VDUP  R16, V19.H8
	VEOR  V0.B16, V0.B16, V0.B16
	VEOR  V1.B16, V1.B16, V1.B16
	VEOR  V12.B16, V12.B16, V12.B16
	SUB   $1, R2

step:
	MOVW   (R13)(R2<<2), R16
	LSR    $16, R16
	VDUP   R16, V2.S4
	MOVH   (R9)(R2<<1), R16
	VDUP   R16, V3.S4
	VSSHR  $16, V0.S4, V4.S4
	VMUL   V2.S4, V4.S4, V2.S4
	VSSHR  $8, V2.S4, V2.S4 // prediction
	VSUB   V2.S4, V3.S4, V4.S4
	VSQXTN V4.S4, V4.H4
	VSMULL V22.H4, V4.H4, V4.S4
	VSSHR  $16, V4.S4, V4.S4
	VSMAX  V25.S4, V4.S4, V4.S4
	VSMIN  V26.S4, V4.S4, V4.S4
	VXTN   V4.S4, V4.H4
	FMOVD  F4, (R8)(R2<<3)
	VDUP   V4.D[0], V4.D2
	VADD   V23.H8, V4.H8, V4.H8 // indices of the eight candidates

	// Quantised values V6 and errors V3
	VSMAX  V19.H8, V4.H8, V5.H8
	VSMIN  V18.H8, V5.H8, V5.H8
	VMUL   V27.H8, V5.H8, V5.H8
	VSHL   $10, V4.H8, V6.H8
	VSUB   V5.H8, V6.H8, V6.H8
	VSMULL V21.H4, V6.H4, V7.S4
	VSMULL2 V21.H8, V6.H8, V8.S4
	VSHRN  $16, V7.S4, V6.H4
	VSHRN2 $16, V8.S4, V6.H8
	VUZP1  V2.H8, V2.H8, V2.H8
	VADD   V2.H8, V6.H8, V6.H8
	VDUP   R16, V3.H8
	VSUB   V6.H8, V3.H8, V3.H8

	// Rates V8
	VABS   V4.H8, V5.H8
	VMUL   V29.H8, V5.H8, V7.H8
	VADD   V30.H8, V7.H8, V7.H8
	VCMGT  V28.H8, V5.H8, V5.H8
	VADD   V31.H8, V4.H8, V4.H8
	FMOVD  (R11)(R2<<3), F8
	VTBL   V4.B16, [V8.B16], V8.B16
	VBIT   V5.B16, V7.B16, V8.B16

	// Costs V4 (rounded down) and V5 (up), states V2 and V3
	MOVW    (R10)(R2<<2), R16
	VDUP    R16, V7.S4
	VSMULL  V3.H4, V3.H4, V4.S4
	VSMULL2 V3.H8, V3.H8, V5.S4
	VMUL    V7.S4, V4.S4, V4.S4
	VMUL    V7.S4, V5.S4, V5.S4
	VSMULL  V20.H4, V8.H4, V9.S4
	VSMULL2 V20.H8, V8.H8, V10.S4
	VADD    V9.S4, V1.S4, V9.S4
	VADD    V10.S4, V1.S4, V10.S4
	VADD    V9.S4, V4.S4, V4.S4
	VADD    V10.S4, V5.S4, V5.S4
	VORR    V4.B16, V12.B16, V12.B16
	VORR    V5.B16, V12.B16, V12.B16
	VZIP1   V6.H8, V24.H8, V2.H8
	VZIP2   V6.H8, V24.H8, V3.H8
	CMP     R15, R2
	BGE     first

	// Better candidates V0, V1; the others V6, V7
	VCMGT V5.S4, V4.S4, V8.S4
	VSMIN V5.S4, V4.S4, V1.S4
	VSMAX V5.S4, V4.S4, V7.S4
	VMOV  V2.B16, V0.B16
	VMOV  V3.B16, V6.B16
	VBIT  V8.B16, V3.B16, V0.B16
	VBIT  V8.B16, V2.B16, V6.B16
	VMOV  V1.B16, V8.B16 // costs of the kept candidates still replaceable

replace:
	VSMINV V7.S4, V2 // least dropped cost
	VSMAXV V8.S4, V3 // greatest kept cost
	FMOVS  F2, R16
	FMOVS  F3, R17
	CMPW   R17, R16
	BGE    replaced

	VDUP  V2.S[0], V2.S4
	VDUP  V3.S[0], V3.S4
	VCMEQ V2.S4, V7.S4, V4.S4
	VCMEQ V3.S4, V8.S4, V5.S4
	VXTN  V4.S4, V4.H4
	VXTN  V5.S4, V5.H4
	FMOVD F4, R16
	FMOVD F5, R17
	RBIT  R16, R16
	RBIT  R17, R17
	CLZ   R16, R16 // 16 times the lane
	CLZ   R17, R17
	ADD   R5, R17, R17
	VLD1  (R17), [V5.B16]
	ADD   R6, R16, R17
	VLD1  (R17), [V9.B16]
	VTBL  V9.B16, [V6.B16], V9.B16
	VBIT  V5.B16, V2.B16, V1.B16
	VBIT  V5.B16, V9.B16, V0.B16
	VBIC  V5.B16, V8.B16, V8.B16
	ADD   R5, R16, R17
	VLD1  (R17), [V4.B16]
	VUSHR $1, V4.S4, V5.S4
	VBIT  V4.B16, V5.B16, V7.B16 // the largest int32: used up
	B     replace

replaced:
	LSL    $4, R2, R16
	ADD    R7, R16, R16
	VST1   [V0.B16], (R16)

	// Give up once the limit is out of reach.
	VSMINV V1.S4, V2
	FMOVS  F2, R16
	SXTW   R16, R16
	MOVW   (R12)(R2<<2), R17
	MADD   R3, R16, R17, R17
	CMP    R4, R17
	BGE    abandon
	SUBS   $1, R2
	BGE    step

	VSMINV V12.S4, V3
	FMOVS  F3, R17
	TBNZ   $31, R17, overflow
	VDUP   V2.S[0], V2.S4
	VCMEQ  V2.S4, V1.S4, V3.S4
	VXTN   V3.S4, V3.H4
	FMOVD  F3, R17
	RBIT   R17, R17
	CLZ    R17, R17
	LSR    $4, R17, R17
	MOVW   R16, rd+24(FP)
	MOVD   R17, best+32(FP)
	RET

first:
	// The first two steps start from one and two states.
	CMP   R14, R2
	BNE   second
	VZIP1 V3.S4, V2.S4, V0.S4
	VZIP1 V5.S4, V4.S4, V1.S4
	B     stored

second:
	VZIP1 V3.D2, V2.D2, V0.D2
	VZIP1 V5.D2, V4.D2, V1.D2

stored:
	LSL  $4, R2, R16
	ADD  R7, R16, R16
	VST1 [V0.B16], (R16)
	SUB  $1, R2
	B    step

abandon:
	MOVW ZR, rd+24(FP)
	MOVD $-1, R16
	MOVD R16, best+32(FP)
	RET

overflow:
	MOVW ZR, rd+24(FP)
	MOVD $-2, R16
	MOVD R16, best+32(FP)
	RET
