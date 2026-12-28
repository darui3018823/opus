//go:build arm64 && go1.27 && !purego

#include "textflag.h"
#include "go_asm.h"

// The kernels of silkana_amd64.s. Multiplications and additions stay
// separate instructions: every product is rounded before it is added.

// func ltpResidual32NEON(dst, x, past, b *float32, gain float32, blocks int)
TEXT ·ltpResidual32NEON(SB), NOSPLIT, $0-48
	MOVD    dst+0(FP), R0
	MOVD    x+8(FP), R1
	MOVD    past+16(FP), R2
	MOVD    b+24(FP), R3
	FMOVS   gain+32(FP), F21
	MOVD    blocks+40(FP), R4
	VLD1R.P 4(R3), [V16.S4]
	VLD1R.P 4(R3), [V17.S4]
	VLD1R.P 4(R3), [V18.S4]
	VLD1R.P 4(R3), [V19.S4]
	VLD1R.P 4(R3), [V20.S4]
	VDUP    V21.S[0], V21.S4

ltpblock:
	VLD1.P 16(R1), [V0.S4]
	FMOVQ  16(R2), F1
	FMOVQ  12(R2), F2
	FMOVQ  8(R2), F3
	FMOVQ  4(R2), F4
	FMOVQ  0(R2), F5
	ADD    $16, R2
	VFMUL  V16.S4, V1.S4, V1.S4
	VFMUL  V17.S4, V2.S4, V2.S4
	VFMUL  V18.S4, V3.S4, V3.S4
	VFMUL  V19.S4, V4.S4, V4.S4
	VFMUL  V20.S4, V5.S4, V5.S4
	VFSUB  V1.S4, V0.S4, V0.S4
	VFSUB  V2.S4, V0.S4, V0.S4
	VFSUB  V3.S4, V0.S4, V0.S4
	VFSUB  V4.S4, V0.S4, V0.S4
	VFSUB  V5.S4, V0.S4, V0.S4
	VFMUL  V21.S4, V0.S4, V0.S4
	VST1.P [V0.S4], 16(R0)
	SUBS   $1, R4
	BNE    ltpblock
	RET

DATA foldRev<>+0(SB)/8, $0x0b0a09080f0e0d0c
DATA foldRev<>+8(SB)/8, $0x0302010007060504
GLOBL foldRev<>(SB), RODATA|NOPTR, $16

// SQDMULH sets Vd.S4 to 2*Vn*Vm >> 32.
#define SQDMULH(vm, vn, vd) WORD $(0x4ea0b400 | vm<<16 | vn<<5 | vd)

// FOLD adds to V0 the products >> 16 of the four samples in s and their
// mirror images in m with the coefficients in register c, which are shifted
// left by 15. sn is the number of s.
#define FOLD(s, m, sn, c) \
	VTBL V29.B16, [m.B16], m.B16 \
	VADD m.S4, s.S4, s.S4        \
	SQDMULH(c, sn, sn)           \
	VADD s.S4, V0.S4, V0.S4

// func decimateFoldNEON(dst *int16, buf *int32, f *FIRFold, n int, incQ16 int)
TEXT ·decimateFoldNEON(SB), NOSPLIT, $0-40
	MOVD   dst+0(FP), R0
	MOVD   buf+8(FP), R1
	MOVD   f+16(FP), R2
	MOVD   n+24(FP), R3
	MOVD   incQ16+32(FP), R4
	MOVD   FIRFold_order(R2), R5
	ADD    $FIRFold_coef, R2, R6
	VLD1.P 64(R6), [V24.S4, V25.S4, V26.S4, V27.S4]
	VLD1   (R6), [V28.S4]
	MOVD   $foldRev<>(SB), R7
	VLD1   (R7), [V29.S4]
	VSHL   $15, V24.S4, V24.S4
	VSHL   $15, V25.S4, V25.S4
	VSHL   $15, V26.S4, V26.S4
	VSHL   $15, V27.S4, V27.S4
	VSHL   $15, V28.S4, V28.S4
	MOVD   ZR, R7

fold:
	LSR  $16, R7, R8
	ADD  R8<<2, R1, R8
	ADD  R4, R7
	CMP  $36, R5
	BNE  fold24
	ADD  $80, R8, R9
	VLD1 (R8), [V4.S4, V5.S4, V6.S4, V7.S4]
	VLD1 (R9), [V16.S4, V17.S4, V18.S4, V19.S4]
	VEOR V0.B16, V0.B16, V0.B16
	FOLD(V4, V19, 4, 24)
	FOLD(V5, V18, 5, 25)
	FOLD(V6, V17, 6, 26)
	FOLD(V7, V16, 7, 27)

	// Samples 16 and 17 with 19 and 18; the other two coefficients are zero.
	FMOVQ 64(R8), F4
	FMOVQ 64(R8), F5
	FOLD(V4, V5, 4, 28)
	B     round

fold24:
	ADD  $48, R8, R9
	VLD1 (R8), [V4.S4, V5.S4, V6.S4]
	VLD1 (R9), [V16.S4, V17.S4, V18.S4]
	VEOR V0.B16, V0.B16, V0.B16
	FOLD(V4, V18, 4, 24)
	FOLD(V5, V17, 5, 25)
	FOLD(V6, V16, 6, 26)

round:
	VADDV  V0.S4, V0
	VSRSHR $6, V0.S4, V0.S4
	VSQXTN V0.S4, V0.H4
	VST1.P V0.H[0], 2(R0)
	SUBS   $1, R3
	BNE    fold
	RET

// func polyQ16NEON(y *[8]int32, p, q *[9]int32, x *[8]int32, dd int)
TEXT ·polyQ16NEON(SB), NOSPLIT, $0-40
	MOVD  y+0(FP), R0
	MOVD  p+8(FP), R1
	MOVD  q+16(FP), R2
	MOVD  x+24(FP), R3
	MOVD  dd+32(FP), R4
	VLD1  (R3), [V0.S4, V1.S4]
	ADD   R4<<2, R1, R1
	ADD   R4<<2, R2, R2
	VLD1R (R1), [V2.S4]
	VLD1R (R2), [V3.S4]
	CBZ   R4, polydone

polystep:
	SUB     $4, R1
	SUB     $4, R2
	VLD1R   (R1), [V4.S4]
	VLD1R   (R2), [V5.S4]
	VSMULL  V0.S2, V2.S2, V6.D2
	VSMULL2 V0.S4, V2.S4, V7.D2
	VSMULL  V1.S2, V3.S2, V16.D2
	VSMULL2 V1.S4, V3.S4, V17.D2
	VSHRN   $16, V6.D2, V2.S2
	VSHRN2  $16, V7.D2, V2.S4
	VSHRN   $16, V16.D2, V3.S2
	VSHRN2  $16, V17.D2, V3.S4
	VADD    V4.S4, V2.S4, V2.S4
	VADD    V5.S4, V3.S4, V3.S4
	SUBS    $1, R4
	BNE     polystep

polydone:
	VST1 [V2.S4, V3.S4], (R0)
	RET

// BURGROW_NEON subtracts the products of one subframe from the four float64
// entries in (V0,V1)=CFirst, (V2,V3)=CLast, (V4,V5)=CAf, (V6,V7)=CAb.
// off is the subframe's byte offset in head/tail (0, 128, 256, 384).
// t1 and t2 are its broadcast prediction errors (V.D2).
// Multiplication and subtraction stay separate instructions (no FMA).
#define BURGROW_NEON(off, t1, t2) \
	ADD     $off, R8, R12;          \
	VLD1R   (R12), [V24.S4];        \
	ADD     $off, R9, R13;          \
	VLD1R   (R13), [V25.S4];        \
	ADD     $(off+4), R10, R12;     \
	FMOVQ   (R12), F26;             \
	ADD     $(off+4), R11, R13;     \
	FMOVQ   (R13), F27;             \
	VFMUL   V26.S4, V24.S4, V24.S4; \
	VFMUL   V27.S4, V25.S4, V25.S4; \
	VFCVTL  V24.S2, V28.D2;         \
	VFCVTL2 V24.S4, V29.D2;         \
	VFSUB   V28.D2, V0.D2, V0.D2;   \
	VFSUB   V29.D2, V1.D2, V1.D2;   \
	VFCVTL  V25.S2, V28.D2;         \
	VFCVTL2 V25.S4, V29.D2;         \
	VFSUB   V28.D2, V2.D2, V2.D2;   \
	VFSUB   V29.D2, V3.D2, V3.D2;   \
	ADD     $off, R10, R12;         \
	FMOVQ   (R12), F26;             \
	ADD     $off, R11, R13;         \
	FMOVQ   (R13), F27;             \
	VFCVTL  V26.S2, V28.D2;         \
	VFCVTL2 V26.S4, V29.D2;         \
	VFMUL   t1.D2, V28.D2, V28.D2;  \
	VFMUL   t1.D2, V29.D2, V29.D2;  \
	VFSUB   V28.D2, V4.D2, V4.D2;   \
	VFSUB   V29.D2, V5.D2, V5.D2;   \
	VFCVTL  V27.S2, V28.D2;         \
	VFCVTL2 V27.S4, V29.D2;         \
	VFMUL   t2.D2, V28.D2, V28.D2;  \
	VFMUL   t2.D2, V29.D2, V29.D2;  \
	VFSUB   V28.D2, V6.D2, V6.D2;   \
	VFSUB   V29.D2, V7.D2, V7.D2

// func burgStepNEON(b *Burg, n int)
TEXT ·burgStepNEON(SB), NOSPLIT, $0-16
	MOVD b+0(FP), R0
	MOVD n+8(FP), R1

	// Prediction errors of the up to four subframes, side by side.
	LSL   $5, R1, R2
	ADD   $Burg_headT, R0, R8
	ADD   R2, R8
	ADD   $Burg_tailT, R0, R9
	ADD   R2, R9
	FLDPQ (R8), (F0, F1)
	FLDPQ (R9), (F2, F3)
	ADD   $Burg_Af, R0, R3
	MOVD  R1, R4
	CBZ   R4, burgsums

burgpred:
	VLD1R.P 8(R3), [V4.D2]
	SUB     $32, R8
	SUB     $32, R9
	FLDPQ   (R8), (F5, F6)
	FLDPQ   (R9), (F7, F8)
	VFMUL   V4.D2, V5.D2, V5.D2
	VFMUL   V4.D2, V6.D2, V6.D2
	VFMUL   V4.D2, V7.D2, V7.D2
	VFMUL   V4.D2, V8.D2, V8.D2
	VFADD   V5.D2, V0.D2, V0.D2
	VFADD   V6.D2, V1.D2, V1.D2
	VFADD   V7.D2, V2.D2, V2.D2
	VFADD   V8.D2, V3.D2, V3.D2
	SUBS    $1, R4
	BNE     burgpred

burgsums:
	VDUP V0.D[0], V16.D2
	VDUP V0.D[1], V17.D2
	VDUP V1.D[0], V18.D2
	VDUP V1.D[1], V19.D2
	VDUP V2.D[0], V20.D2
	VDUP V2.D[1], V21.D2
	VDUP V3.D[0], V22.D2
	VDUP V3.D[1], V23.D2

	MOVD $(const_BurgOrder-1), R2
	SUB  R1, R2
	ADD  $Burg_head, R0, R8
	ADD  R2<<2, R8
	ADD  $Burg_tail, R0, R9
	ADD  R2<<2, R9
	MOVD R8, R10
	MOVD R9, R11
	MOVD Burg_subframes(R0), R5
	LSR  $2, R1, R4
	ADD  $1, R4

burgblock:
	FLDPQ (Burg_CFirst)(R0), (F0, F1)
	FLDPQ (Burg_CLast)(R0), (F2, F3)
	FLDPQ (Burg_CAf)(R0), (F4, F5)
	FLDPQ (Burg_CAb)(R0), (F6, F7)
	CMP   $1, R5
	BLT   burgstore
	BURGROW_NEON(0, V16, V20)
	CMP   $2, R5
	BLT   burgstore
	BURGROW_NEON(128, V17, V21)
	CMP   $3, R5
	BLT   burgstore
	BURGROW_NEON(256, V18, V22)
	CMP   $4, R5
	BLT   burgstore
	BURGROW_NEON(384, V19, V23)

burgstore:
	FSTPQ (F0, F1), (Burg_CFirst)(R0)
	FSTPQ (F2, F3), (Burg_CLast)(R0)
	FSTPQ (F4, F5), (Burg_CAf)(R0)
	FSTPQ (F6, F7), (Burg_CAb)(R0)
	ADD   $32, R0
	ADD   $16, R10
	ADD   $16, R11
	SUBS  $1, R4
	BNE   burgblock
	RET

// func resamplerAR2ARM64(outQ8 *int32, in *int16, s *[2]int32, a0, a1 int64, n int)
// Exact silk_resampler_private_AR2 using SMADDL on (s1<<16) + x*a0 (5 cycles/sample).
TEXT ·resamplerAR2ARM64(SB), NOSPLIT, $0-48
	MOVD outQ8+0(FP), R0
	MOVD in+8(FP), R1
	MOVD s+16(FP), R2
	MOVD a0+24(FP), R3
	MOVD a1+32(FP), R4
	MOVD n+40(FP), R5
	MOVW 0(R2), R6         // s0
	MOVW 4(R2), R7         // s1
	LSL  $16, R7           // s1 << 16

ar2loop:
	MOVH.P 2(R1), R8
	ADDW   R8<<8, R6, R9   // out32 = s0 + (v << 8)
	MOVW.P R9, 4(R0)
	LSLW   $2, R9, R9      // x = out32 << 2
	SMADDL R3, R7, R9, R6  // (s1<<16) + x*a0
	ASR    $16, R6         // s0 = >> 16
	SMULL  R4, R9, R7      // x*a1
	AND    $~0xffff, R7    // s1<<16 = ((x*a1)>>16)<<16
	SUBS   $1, R5
	BNE    ar2loop

	ASR  $16, R7
	MOVW R6, 0(R2)
	MOVW R7, 4(R2)
	RET
