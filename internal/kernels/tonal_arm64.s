//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// The kernels of tonal_amd64.s on four lanes. Multiplications and additions
// stay separate instructions: every product is rounded before it is added.

// REV4 reverses the four lanes of v.
#define REV4(v) \
	VREV64 v.S4, v.S4 \
	VEXT   $8, v.B16, v.B16, v.B16

// ATAN2 sets out to fast_atan2f(y, x); see tonal_amd64.s. V20 to V26 hold
// A, B, C, pi/2, 1e-18, the sign bit and zero.
#define ATAN2(y, x, out) \
	VFMUL  x.S4, x.S4, V4.S4 \
	VFMUL  y.S4, y.S4, V5.S4 \
	VFCMGT V4.S4, V5.S4, V6.S4 \
	VORR   V6.B16, V6.B16, V7.B16 \
	VBSL   V4.B16, V5.B16, V7.B16 \
	VORR   V6.B16, V6.B16, V8.B16 \
	VBSL   V5.B16, V4.B16, V8.B16 \
	VFADD  V5.S4, V4.S4, V9.S4 \
	VFCMGT V9.S4, V24.S4, V9.S4 \
	VFMUL  y.S4, x.S4, V10.S4 \
	VFMUL  V20.S4, V8.S4, V4.S4 \
	VFADD  V4.S4, V7.S4, V4.S4 \
	VAND   V25.B16, V6.B16, V5.B16 \
	VEOR   V5.B16, V10.B16, V5.B16 \
	VFMUL  V4.S4, V5.S4, V4.S4 \
	VFMUL  V21.S4, V8.S4, V5.S4 \
	VFADD  V5.S4, V7.S4, V5.S4 \
	VFMUL  V22.S4, V8.S4, V11.S4 \
	VFADD  V11.S4, V7.S4, V11.S4 \
	VFMUL  V11.S4, V5.S4, V5.S4 \
	VFDIV  V5.S4, V4.S4, V4.S4 \
	VFCMGT y.S4, V26.S4, V11.S4 \
	VAND   V25.B16, V11.B16, V11.B16 \
	VORR   V23.B16, V11.B16, V11.B16 \
	VFADD  V11.S4, V4.S4, V4.S4 \
	VFCMGT V10.S4, V26.S4, V11.S4 \
	VAND   V25.B16, V11.B16, V11.B16 \
	VORR   V23.B16, V11.B16, V11.B16 \
	VBIC   V6.B16, V11.B16, V11.B16 \
	VFSUB  V11.S4, V4.S4, V4.S4 \
	VBIC   V9.B16, V4.B16, out.B16

// func tonalPhaseNEON(b *TonalBins, re, im *[480]float32)
TEXT ·tonalPhaseNEON(SB), NOSPLIT, $0-24
	MOVD   b+0(FP), R0
	MOVD   re+8(FP), R1
	MOVD   im+16(FP), R2
	ADD    $1904, R1, R3 // re[476:], bins 480-i in reverse
	ADD    $1904, R2, R4
	ADD    $4, R1
	ADD    $4, R2
	ADD    $4, R0, R5    // Angle
	ADD    $996, R0, R6  // DAngle
	ADD    $1988, R0, R7 // D2Angle
	ADD    $2980, R0, R8 // Noisiness
	ADD    $3972, R0, R9 // Tonality
	ADD    $4964, R0, R10 // Tonality2
	MOVD   $·tonalConst(SB), R11
	VLD1R.P 4(R11), [V20.S4]
	VLD1R.P 4(R11), [V21.S4]
	VLD1R.P 4(R11), [V22.S4]
	VLD1R.P 4(R11), [V23.S4]
	VLD1R.P 4(R11), [V24.S4]
	VLD1R.P 4(R11), [V27.S4] // 0.5/pi
	VLD1R.P 4(R11), [V28.S4] // sharpness
	VLD1R.P 4(R11), [V29.S4] // offset
	VLD1R.P 4(R11), [V30.S4] // 0.25
	VLD1R   (R11), [V31.S4]  // 1
	MOVW   $0x80000000, R12
	VDUP   R12, V25.S4
	VEOR   V26.B16, V26.B16, V26.B16
	MOVD   $60, R12

phase:
	VLD1.P 16(R1), [V4.S4]
	VLD1   (R3), [V5.S4]
	VLD1.P 16(R2), [V6.S4]
	VLD1   (R4), [V7.S4]
	SUB    $16, R3
	SUB    $16, R4
	REV4(V5)
	REV4(V7)
	VFADD  V5.S4, V4.S4, V0.S4 // X1r
	VFSUB  V7.S4, V6.S4, V1.S4 // X1i
	VFADD  V7.S4, V6.S4, V2.S4 // X2r
	VFSUB  V4.S4, V5.S4, V3.S4 // X2i
	ATAN2(V1, V0, V0)
	ATAN2(V3, V2, V1)
	VFMUL  V27.S4, V0.S4, V0.S4 // angle
	VFMUL  V27.S4, V1.S4, V1.S4 // angle2

	VLD1   (R5), [V2.S4]
	VLD1   (R6), [V3.S4]
	VFSUB  V2.S4, V0.S4, V2.S4 // dAngle
	VFSUB  V3.S4, V2.S4, V3.S4 // d2Angle
	VFSUB  V0.S4, V1.S4, V4.S4 // dAngle2
	VFSUB  V2.S4, V4.S4, V5.S4 // d2Angle2
	VST1.P [V1.S4], 16(R5)
	VST1.P [V4.S4], 16(R6)

	VFRINTN V3.S4, V6.S4
	VFRINTN V5.S4, V7.S4
	VFSUB   V6.S4, V3.S4, V3.S4 // mod1
	VFSUB   V7.S4, V5.S4, V5.S4 // mod2
	VFABS   V3.S4, V6.S4
	VFABS   V5.S4, V7.S4
	VFADD   V7.S4, V6.S4, V6.S4
	VST1.P  [V6.S4], 16(R8)
	VFMUL   V3.S4, V3.S4, V3.S4
	VFMUL   V3.S4, V3.S4, V3.S4
	VFMUL   V5.S4, V5.S4, V5.S4
	VFMUL   V5.S4, V5.S4, V5.S4

	VLD1   (R7), [V6.S4]
	VFADD  V6.S4, V3.S4, V3.S4
	VFADD  V5.S4, V5.S4, V6.S4
	VFADD  V6.S4, V3.S4, V3.S4
	VFMUL  V30.S4, V3.S4, V3.S4 // avgMod
	VST1.P [V5.S4], 16(R7)

	VFMUL  V28.S4, V3.S4, V3.S4
	VFMUL  V28.S4, V5.S4, V5.S4
	VFADD  V31.S4, V3.S4, V3.S4
	VFADD  V31.S4, V5.S4, V5.S4
	VFDIV  V3.S4, V31.S4, V3.S4
	VFDIV  V5.S4, V31.S4, V5.S4
	VFSUB  V29.S4, V3.S4, V3.S4
	VFSUB  V29.S4, V5.S4, V5.S4
	VST1.P [V3.S4], 16(R9)
	VST1.P [V5.S4], 16(R10)

	SUBS $1, R12
	BNE  phase
	RET

// func tonalEnergyNEON(b *TonalBins, re, im *[480]float32)
TEXT ·tonalEnergyNEON(SB), NOSPLIT, $0-24
	MOVD  b+0(FP), R0
	MOVD  re+8(FP), R1
	MOVD  im+16(FP), R2
	ADD   $1904, R1, R3
	ADD   $1904, R2, R4
	ADD   $4, R1
	ADD   $4, R2
	ADD   $2980, R0, R5   // Noisiness
	ADD   $3972, R0, R6   // Tonality
	ADD   $4964, R0, R7   // Tonality2
	ADD   $5956, R0, R8   // Energy
	ADD   $6948, R0, R9   // Scaled
	ADD   $7940, R0, R10  // Tonal
	MOVD  $8932, R11
	ADD   R11, R0, R11    // Noisy
	MOVD  $·tonalConst+40(SB), R12
	VLD1R.P 4(R12), [V20.S4] // scale
	VLD1R.P 4(R12), [V21.S4] // decay
	VLD1R.P 4(R12), [V22.S4] // margin
	VLD1R (R12), [V23.S4]    // 0.5
	VEOR  V24.B16, V24.B16, V24.B16
	MOVD  $60, R12

energy:
	VLD1.P 16(R1), [V0.S4]
	VLD1   (R3), [V1.S4]
	VLD1.P 16(R2), [V2.S4]
	VLD1   (R4), [V3.S4]
	SUB    $16, R3
	SUB    $16, R4
	REV4(V1)
	REV4(V3)
	VFMUL  V0.S4, V0.S4, V0.S4
	VFMUL  V1.S4, V1.S4, V1.S4
	VFADD  V1.S4, V0.S4, V0.S4
	VFMUL  V2.S4, V2.S4, V2.S4
	VFADD  V2.S4, V0.S4, V0.S4
	VFMUL  V3.S4, V3.S4, V3.S4
	VFADD  V3.S4, V0.S4, V0.S4
	VST1.P [V0.S4], 16(R8)
	VFMUL  V20.S4, V0.S4, V0.S4
	VST1.P [V0.S4], 16(R9)

	// Selections by comparison, not FMAX and FMIN: those treat NaN and
	// signed zeros differently.
	SUB    $4, R7, R13
	VLD1   (R13), [V1.S4]
	ADD    $4, R7, R13
	VLD1   (R13), [V2.S4]
	VLD1.P 16(R7), [V3.S4]
	VFCMGT V2.S4, V1.S4, V4.S4
	VBSL   V2.B16, V1.B16, V4.B16 // m = max(lo, hi)
	VFCMGT V4.S4, V3.S4, V5.S4
	VBSL   V3.B16, V4.B16, V5.B16 // min(m, t2)
	VFSUB  V22.S4, V5.S4, V5.S4
	VLD1.P 16(R6), [V1.S4]
	VFCMGT V5.S4, V1.S4, V2.S4
	VBSL   V5.B16, V1.B16, V2.B16
	VFMUL  V21.S4, V2.S4, V2.S4
	VFCMGT V2.S4, V24.S4, V3.S4
	VBIC   V3.B16, V2.B16, V2.B16
	VFMUL  V2.S4, V0.S4, V2.S4
	VST1.P [V2.S4], 16(R10)

	VLD1.P 16(R5), [V1.S4]
	VFSUB  V1.S4, V23.S4, V1.S4
	VFADD  V0.S4, V0.S4, V0.S4
	VFMUL  V1.S4, V0.S4, V0.S4
	VST1.P [V0.S4], 16(R11)

	SUBS $1, R12
	BNE  energy
	RET

// func gemm24NEON(out *float32, w *int8, stride int, x *float32, cols int)
TEXT ·gemm24NEON(SB), NOSPLIT, $0-40
	MOVD out+0(FP), R0
	MOVD w+8(FP), R1
	MOVD stride+16(FP), R2
	MOVD x+24(FP), R3
	MOVD cols+32(FP), R4
	ADD  $64, R0, R5
	VLD1 (R0), [V0.S4, V1.S4, V2.S4, V3.S4]
	VLD1 (R5), [V4.S4, V5.S4]

col24:
	VLD1R.P 4(R3), [V6.S4]
	VLD1    (R1), [V16.B8, V17.B8, V18.B8]
	ADD     R2, R1
	VSXTL   V16.B8, V16.H8
	VSXTL   V17.B8, V17.H8
	VSXTL   V18.B8, V18.H8
	VSXTL2  V16.H8, V20.S4
	VSXTL   V16.H4, V19.S4
	VSXTL2  V17.H8, V22.S4
	VSXTL   V17.H4, V21.S4
	VSXTL2  V18.H8, V24.S4
	VSXTL   V18.H4, V23.S4
	VSCVTF  V19.S4, V19.S4
	VSCVTF  V20.S4, V20.S4
	VSCVTF  V21.S4, V21.S4
	VSCVTF  V22.S4, V22.S4
	VSCVTF  V23.S4, V23.S4
	VSCVTF  V24.S4, V24.S4
	VFMUL   V6.S4, V19.S4, V19.S4
	VFMUL   V6.S4, V20.S4, V20.S4
	VFMUL   V6.S4, V21.S4, V21.S4
	VFMUL   V6.S4, V22.S4, V22.S4
	VFMUL   V6.S4, V23.S4, V23.S4
	VFMUL   V6.S4, V24.S4, V24.S4
	VFADD   V19.S4, V0.S4, V0.S4
	VFADD   V20.S4, V1.S4, V1.S4
	VFADD   V21.S4, V2.S4, V2.S4
	VFADD   V22.S4, V3.S4, V3.S4
	VFADD   V23.S4, V4.S4, V4.S4
	VFADD   V24.S4, V5.S4, V5.S4
	SUBS    $1, R4
	BNE     col24
	VST1    [V0.S4, V1.S4, V2.S4, V3.S4], (R0)
	VST1    [V4.S4, V5.S4], (R5)
	RET

// func gemm8NEON(out *float32, w *int8, stride int, x *float32, cols int)
TEXT ·gemm8NEON(SB), NOSPLIT, $0-40
	MOVD out+0(FP), R0
	MOVD w+8(FP), R1
	MOVD stride+16(FP), R2
	MOVD x+24(FP), R3
	MOVD cols+32(FP), R4
	VLD1 (R0), [V0.S4, V1.S4]

col8:
	VLD1R.P 4(R3), [V6.S4]
	VLD1    (R1), [V16.B8]
	ADD     R2, R1
	VSXTL   V16.B8, V16.H8
	VSXTL2  V16.H8, V20.S4
	VSXTL   V16.H4, V19.S4
	VSCVTF  V19.S4, V19.S4
	VSCVTF  V20.S4, V20.S4
	VFMUL   V6.S4, V19.S4, V19.S4
	VFMUL   V6.S4, V20.S4, V20.S4
	VFADD   V19.S4, V0.S4, V0.S4
	VFADD   V20.S4, V1.S4, V1.S4
	SUBS    $1, R4
	BNE     col8
	VST1    [V0.S4, V1.S4], (R0)
	RET
