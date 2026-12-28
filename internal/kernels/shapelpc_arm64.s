//go:build arm64 && go1.27 && !purego

#include "textflag.h"
#include "funcdata.h"
#include "go_asm.h"

// func shapeLPC4NEON(s *ShapeLPC4, c *[MaxShapeOrder + 1][4]float64, order int, warping, chirp float32)
//
// The first rows of the Schur recursion stay in c, the second ones are in the
// frame. Multiplications and additions stay separate instructions.
TEXT ·shapeLPC4NEON(SB), 0, $800-32
	NO_LOCAL_POINTERS
	MOVD  s+0(FP), R0
	MOVD  c+8(FP), R1
	MOVD  order+16(FP), R2
	FMOVS warping+24(FP), F30
	FMOVS chirp+28(FP), F31
	VDUP  V30.S[0], V30.S4
	VDUP  V31.S[0], V31.S4
	MOVD  $second-800(SP), R3
	MOVD  R1, R4
	MOVD  R3, R5
	ADD   $1, R2, R6

copyrow:
	VLD1.P 32(R4), [V0.D2, V1.D2]
	VST1.P [V0.D2, V1.D2], 32(R5)
	SUBS   $1, R6
	BNE    copyrow

	MOVW   $0x3089705f, R6 // 1e-9
	FMOVS  R6, F29
	FCVTSD F29, F29
	VDUP   V29.D[0], V29.D2
	ADD    $32, R1
	MOVD   R2, R6                 // order-k
	MOVD   $ShapeLPC4_AR(R0), R7
	MOVD   R7, R8                 // a[k]

order1:
	VLD1  (R3), [V2.D2, V3.D2]
	VLD1  (R1), [V0.D2, V1.D2]
	VFMAX V29.D2, V2.D2, V4.D2
	VFMAX V29.D2, V3.D2, V5.D2
	VFNEG V0.D2, V6.D2
	VFNEG V1.D2, V7.D2
	VFDIV V4.D2, V6.D2, V4.D2 // the reflection coefficients
	VFDIV V5.D2, V7.D2, V5.D2
	MOVD  R1, R9
	MOVD  R3, R10
	MOVD  R6, R11

schur:
	VLD1   (R9), [V0.D2, V1.D2]
	VLD1   (R10), [V2.D2, V3.D2]
	SUBS   $1, R11
	VFMUL  V4.D2, V2.D2, V16.D2
	VFMUL  V5.D2, V3.D2, V17.D2
	VFMUL  V4.D2, V0.D2, V18.D2
	VFMUL  V5.D2, V1.D2, V19.D2
	VFADD  V16.D2, V0.D2, V0.D2
	VFADD  V17.D2, V1.D2, V1.D2
	VFADD  V18.D2, V2.D2, V2.D2
	VFADD  V19.D2, V3.D2, V3.D2
	VST1.P [V0.D2, V1.D2], 32(R9)
	VST1.P [V2.D2, V3.D2], 32(R10)
	BNE    schur

	// Reflection to prediction coefficients, from both ends. The middle one
	// of an odd number is computed twice from the same values.
	VFCVTN  V4.D2, V4.S2
	VFCVTN2 V5.D2, V4.S4
	MOVD    R7, R9
	SUB     $16, R8, R10
	CMP     R10, R9
	BGT     k2adone

k2a:
	FMOVQ (R9), F0
	FMOVQ (R10), F1
	VFMUL V4.S4, V1.S4, V2.S4
	VFMUL V4.S4, V0.S4, V3.S4
	VFADD V2.S4, V0.S4, V0.S4
	VFADD V3.S4, V1.S4, V1.S4
	FMOVQ F1, (R10)
	FMOVQ F0, (R9)
	ADD   $16, R9
	SUB   $16, R10
	CMP   R10, R9
	BLE   k2a

k2adone:
	VFNEG   V4.S4, V4.S4
	FMOVQ.P F4, 16(R8)
	ADD     $32, R1
	SUBS    $1, R6
	BNE     order1

	// The gain of the warped filter. R8 is past the last coefficient.
	FMOVS   $1.0, F28
	VDUP    V28.S[0], V28.S4
	VFNEG   V30.S4, V27.S4
	SUB     $16, R8, R9
	FMOVQ   (R9), F0
	SUB     $1, R2, R6

gain:
	FMOVQ.W -16(R9), F1
	VFMUL   V27.S4, V0.S4, V0.S4
	SUBS    $1, R6
	VFADD   V1.S4, V0.S4, V0.S4
	BNE     gain
	VFMUL   V27.S4, V0.S4, V0.S4
	VFSUB   V0.S4, V28.S4, V0.S4
	VFDIV   V0.S4, V28.S4, V0.S4
	VLD1    (R3), [V2.D2, V3.D2]
	VFCVTN  V2.D2, V2.S2
	VFCVTN2 V3.D2, V2.S4
	VFSQRT  V2.S4, V2.S4
	VFMUL   V0.S4, V2.S4, V0.S4
	FMOVQ   F0, ShapeLPC4_Gain(R0)

	// Bandwidth expansion
	VMOV V31.B16, V1.B16
	MOVD R7, R9
	MOVD R2, R6

expand:
	FMOVQ   (R9), F0
	SUBS    $1, R6
	VFMUL   V1.S4, V0.S4, V0.S4
	VFMUL   V31.S4, V1.S4, V1.S4
	FMOVQ.P F0, 16(R9)
	BNE     expand

	// To monic coefficients: the recursion, the gain, the scaling
	MOVD  $ShapeLPC4_Monic(R0), R10
	ADD   R2<<4, R10, R11
	SUB   $16, R11
	SUB   $16, R9
	FMOVQ (R9), F0
	FMOVQ F0, (R11)
	SUB   $1, R2, R6

monic:
	FMOVQ.W -16(R9), F1
	VFMUL   V30.S4, V0.S4, V0.S4
	SUBS    $1, R6
	VFSUB   V0.S4, V1.S4, V0.S4
	FMOVQ.W F0, -16(R11)
	BNE     monic
	VFMUL   V30.S4, V30.S4, V1.S4
	VFMUL   V30.S4, V0.S4, V0.S4
	VFSUB   V1.S4, V28.S4, V1.S4
	VFADD   V0.S4, V28.S4, V0.S4
	VFDIV   V0.S4, V1.S4, V1.S4
	VEOR    V2.B16, V2.B16, V2.B16

scale:
	FMOVQ   (R10), F0
	SUBS    $1, R2
	VFMUL   V1.S4, V0.S4, V0.S4
	FMOVQ.P F0, 16(R10)
	VFABS   V0.S4, V0.S4
	VFMAX   V0.S4, V2.S4, V2.S4
	BNE     scale
	FMOVQ   F2, ShapeLPC4_MaxAbs(R0)
	RET

// WINDOWED sets lo and hi to the lanes of v, in single precision.
#define WINDOWED(v, lo, hi) \
	VFCVTL  v.S2, lo.D2 \
	VFCVTL2 v.S4, hi.D2

// func shapeWindow4NEON(dst *[4]float64, x *float64, stride int, w *float32, blocks int)
TEXT ·shapeWindow4NEON(SB), NOSPLIT, $0-40
	MOVD dst+0(FP), R0
	MOVD x+8(FP), R1
	MOVD stride+16(FP), R2
	MOVD w+24(FP), R5
	MOVD blocks+32(FP), R6
	ADD  R2<<3, R1, R2
	SUB  R1, R2, R4
	ADD  R4, R2, R3
	ADD  R4, R3, R4

window4:
	VLD1.P  32(R1), [V0.D2, V1.D2]
	VLD1.P  32(R2), [V2.D2, V3.D2]
	VLD1.P  32(R3), [V4.D2, V5.D2]
	VLD1.P  32(R4), [V6.D2, V7.D2]
	VLD1.P  16(R5), [V16.S4]
	VFCVTN  V0.D2, V0.S2
	VFCVTN2 V1.D2, V0.S4
	VFCVTN  V2.D2, V2.S2
	VFCVTN2 V3.D2, V2.S4
	VFCVTN  V4.D2, V4.S2
	VFCVTN2 V5.D2, V4.S4
	VFCVTN  V6.D2, V6.S2
	VFCVTN2 V7.D2, V6.S4
	VFMUL   V16.S4, V0.S4, V0.S4
	VFMUL   V16.S4, V2.S4, V2.S4
	VFMUL   V16.S4, V4.S4, V4.S4
	VFMUL   V16.S4, V6.S4, V6.S4
	VZIP1   V2.S4, V0.S4, V1.S4
	VZIP2   V2.S4, V0.S4, V3.S4
	VZIP1   V6.S4, V4.S4, V5.S4
	VZIP2   V6.S4, V4.S4, V7.S4
	WINDOWED(V1, V16, V18)
	WINDOWED(V5, V17, V19)
	WINDOWED(V3, V20, V22)
	WINDOWED(V7, V21, V23)
	VST1.P  [V16.D2, V17.D2, V18.D2, V19.D2], 64(R0)
	VST1.P  [V20.D2, V21.D2, V22.D2, V23.D2], 64(R0)
	SUBS    $1, R6
	BNE     window4
	RET
