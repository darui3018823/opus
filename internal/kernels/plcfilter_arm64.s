//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// TAP4_STEP adds 4 taps using window [w0, w1] and coefficients in c (reversed: lane 3 down to lane 0).
#define TAP4_STEP(w0, w1, c) \
	VDUP  c.S[3], V2.S4       \
	VFMUL V2.S4, w0.S4, V3.S4 \
	VFADD V3.S4, V0.S4, V0.S4 \
	VEXT  $4, w1.B16, w0.B16, V4.B16 \
	VDUP  c.S[2], V2.S4       \
	VFMUL V2.S4, V4.S4, V3.S4 \
	VFADD V3.S4, V0.S4, V0.S4 \
	VEXT  $8, w1.B16, w0.B16, V4.B16 \
	VDUP  c.S[1], V2.S4       \
	VFMUL V2.S4, V4.S4, V3.S4 \
	VFADD V3.S4, V0.S4, V0.S4 \
	VEXT  $12, w1.B16, w0.B16, V4.B16 \
	VDUP  c.S[0], V2.S4       \
	VFMUL V2.S4, V4.S4, V3.S4 \
	VFADD V3.S4, V0.S4, V0.S4

// func fir24NEON(y, x *float32, num *[24]float32, blocks int)
// Computes 4 outputs per iteration with exact tap order j=0..23 (num[23-j]*x[i+j]).
TEXT ·fir24NEON(SB), NOSPLIT, $0-32
	MOVD y+0(FP), R0
	MOVD x+8(FP), R1
	MOVD num+16(FP), R2
	MOVD blocks+24(FP), R3

	// Load num[0..23] into V16..V21 (V16=num[0..3] .. V21=num[20..23]).
	VLD1.P 64(R2), [V16.S4, V17.S4, V18.S4, V19.S4]
	VLD1   (R2), [V20.S4, V21.S4]

	// Preload x[0..23] into V8..V13.
	VLD1.P 64(R1), [V8.S4, V9.S4, V10.S4, V11.S4]
	VLD1.P 32(R1), [V12.S4, V13.S4]

firloop:
	VLD1.P 16(R1), [V14.S4] // x[i+24..i+27]
	VMOV   V14.B16, V0.B16

	TAP4_STEP(V8, V9, V21)
	TAP4_STEP(V9, V10, V20)
	TAP4_STEP(V10, V11, V19)
	TAP4_STEP(V11, V12, V18)
	TAP4_STEP(V12, V13, V17)
	TAP4_STEP(V13, V14, V16)

	VST1.P [V0.S4], 16(R0)

	// Shift sliding window by 4 floats.
	VMOV V9.B16, V8.B16
	VMOV V10.B16, V9.B16
	VMOV V11.B16, V10.B16
	VMOV V12.B16, V11.B16
	VMOV V13.B16, V12.B16
	VMOV V14.B16, V13.B16

	SUBS $1, R3
	BNE  firloop
	RET

// func iir24NEON(x, z *float32, den *[24]float32, blocks int)
// Computes 4 outputs per iteration in place on x, storing -output in z[24+i..27+i].
TEXT ·iir24NEON(SB), NOSPLIT, $0-32
	MOVD x+0(FP), R0
	MOVD z+8(FP), R1
	MOVD den+16(FP), R2
	MOVD blocks+24(FP), R3

	FMOVS 0(R2), F22
	FMOVS 4(R2), F23
	FMOVS 8(R2), F24
	VLD1.P 64(R2), [V16.S4, V17.S4, V18.S4, V19.S4]
	VLD1   (R2), [V20.S4, V21.S4]

	// Preload z[0..23] into V8..V13; R1 advances to &z[24].
	VLD1.P 64(R1), [V8.S4, V9.S4, V10.S4, V11.S4]
	VLD1.P 32(R1), [V12.S4, V13.S4]
	VEOR   V15.B16, V15.B16, V15.B16 // zero for z[24..26] during tap sum

iirloop:
	VLD1 (R0), [V0.S4] // [s0, s1, s2, s3]

	TAP4_STEP(V8, V9, V21)
	TAP4_STEP(V9, V10, V20)
	TAP4_STEP(V10, V11, V19)
	TAP4_STEP(V11, V12, V18)
	TAP4_STEP(V12, V13, V17)
	TAP4_STEP(V13, V15, V16)

	// Scalar intra-block feedback (strictly matching plcfilter.go:64-74).
	VMOV   V0.S[0], R4
	VMOV   V0.S[1], R5
	VMOV   V0.S[2], R6
	VMOV   V0.S[3], R7
	FMOVS  R4, F0  // s0
	FMOVS  R5, F1  // s1
	FMOVS  R6, F2  // s2
	FMOVS  R7, F3  // s3

	FNEGS  F0, F4           // z0 = -s0
	FMULS  F22, F4, F7      // z0 * den[0]
	FADDS  F7, F1, F1       // s1 += z0 * den[0]

	FNEGS  F1, F5           // z1 = -s1
	FMULS  F22, F5, F7      // z1 * den[0]
	FADDS  F7, F2, F2       // s2 += z1 * den[0]
	FMULS  F23, F4, F7      // z0 * den[1]
	FADDS  F7, F2, F2       // s2 += z0 * den[1]

	FNEGS  F2, F6           // z2 = -s2
	FMULS  F22, F6, F7      // z2 * den[0]
	FADDS  F7, F3, F3       // s3 += z2 * den[0]
	FMULS  F23, F5, F7      // z1 * den[1]
	FADDS  F7, F3, F3       // s3 += z1 * den[1]
	FMULS  F24, F4, F7      // z0 * den[2]
	FADDS  F7, F3, F3       // s3 += z0 * den[2]

	FNEGS  F3, F7           // z3 = -s3

	FMOVS  F0, 0(R0)
	FMOVS  F1, 4(R0)
	FMOVS  F2, 8(R0)
	FMOVS  F3, 12(R0)
	ADD    $16, R0

	FMOVS  F4, 0(R1)
	FMOVS  F5, 4(R1)
	FMOVS  F6, 8(R1)
	FMOVS  F7, 12(R1)
	VLD1.P 16(R1), [V14.S4] // V14 = [z0, z1, z2, z3]

	VMOV V9.B16, V8.B16
	VMOV V10.B16, V9.B16
	VMOV V11.B16, V10.B16
	VMOV V12.B16, V11.B16
	VMOV V13.B16, V12.B16
	VMOV V14.B16, V13.B16

	SUBS $1, R3
	BNE  iirloop
	RET
