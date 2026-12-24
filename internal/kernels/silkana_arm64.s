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

// FOLD adds to V0 the products of the four samples in s and their mirror
// images in m with the coefficients c.
#define FOLD(s, m, c) \
	VREV64  m.S4, m.S4;            \
	VEXT    $8, m.B16, m.B16, m.B16; \
	VADD    m.S4, s.S4, s.S4;      \
	VSMULL  c.S2, s.S2, V1.D2;     \
	VSMULL2 c.S4, s.S4, V2.D2;     \
	VSHRN   $16, V1.D2, V1.S2;     \
	VSHRN2  $16, V2.D2, V1.S4;     \
	VADD    V1.S4, V0.S4, V0.S4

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
	FOLD(V4, V19, V24)
	FOLD(V5, V18, V25)
	FOLD(V6, V17, V26)
	FOLD(V7, V16, V27)

	// Samples 16 and 17 with 19 and 18; the other two coefficients are zero.
	FMOVQ 64(R8), F4
	FMOVQ 64(R8), F5
	FOLD(V4, V5, V28)
	B     round

fold24:
	ADD  $48, R8, R9
	VLD1 (R8), [V4.S4, V5.S4, V6.S4]
	VLD1 (R9), [V16.S4, V17.S4, V18.S4]
	VEOR V0.B16, V0.B16, V0.B16
	FOLD(V4, V18, V24)
	FOLD(V5, V17, V25)
	FOLD(V6, V16, V26)

round:
	VADDV  V0.S4, V0
	VSRSHR $6, V0.S4, V0.S4
	VSQXTN V0.S4, V0.H4
	VMOV   V0.H[0], R9
	MOVH.P R9, 2(R0)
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
