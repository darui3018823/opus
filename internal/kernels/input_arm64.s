//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// func preEmphasisNEON(dst *float32, src *float64, coef float32, mem *float32, blocks int)
TEXT ·preEmphasisNEON(SB), NOSPLIT, $0-40
	MOVD  dst+0(FP), R0
	MOVD  src+8(FP), R1
	MOVWU coef+16(FP), R3
	MOVD  mem+24(FP), R4
	MOVD  blocks+32(FP), R2

	VDUP R3, V10.S4        // coef
	MOVW $0x47000000, R3   // 32768.0
	VDUP R3, V11.S4
	MOVWU (R4), R3
	VDUP R3, V12.S4        // prev mem in lane 3

preloop:
	VLD1.P  32(R1), [V0.D2, V1.D2]
	VFCVTN  V0.D2, V2.S2
	VFCVTN2 V1.D2, V2.S4
	VFMUL   V11.S4, V2.S4, V2.S4 // x = float32(src) * 32768
	VFMUL   V10.S4, V2.S4, V3.S4 // m = coef * x
	// V4 = [prev_mem, m[0], m[1], m[2]]
	VEXT    $12, V3.B16, V12.B16, V4.B16
	VFSUB   V4.S4, V2.S4, V2.S4
	VST1.P  [V2.S4], 16(R0)
	VMOV    V3.B16, V12.B16
	SUBS    $1, R2
	BNE     preloop

	VMOV V12.S[3], R3
	MOVW R3, (R4)
	RET

// func preEmphasisStereoNEON(left, right *float32, src *float64, coef float32, mem *[2]float32, blocks int)
TEXT ·preEmphasisStereoNEON(SB), NOSPLIT, $0-48
	MOVD  left+0(FP), R0
	MOVD  right+8(FP), R1
	MOVD  src+16(FP), R2
	MOVWU coef+24(FP), R4
	MOVD  mem+32(FP), R5
	MOVD  blocks+40(FP), R3

	VDUP R4, V10.S4        // coef
	MOVW $0x47000000, R4   // 32768.0
	VDUP R4, V11.S4
	MOVWU 0(R5), R4
	VDUP R4, V12.S4        // prev mem[0]
	MOVWU 4(R5), R4
	VDUP R4, V13.S4        // prev mem[1]

prestloop:
	VLD1.P  64(R2), [V0.D2, V1.D2, V2.D2, V3.D2]
	VFCVTN  V0.D2, V4.S2
	VFCVTN2 V1.D2, V4.S4
	VFCVTN  V2.D2, V5.S2
	VFCVTN2 V3.D2, V5.S4
	VUZP1   V5.S4, V4.S4, V6.S4 // left 4
	VUZP2   V5.S4, V4.S4, V7.S4 // right 4

	VFMUL  V11.S4, V6.S4, V6.S4
	VFMUL  V11.S4, V7.S4, V7.S4
	VFMUL  V10.S4, V6.S4, V8.S4
	VFMUL  V10.S4, V7.S4, V9.S4
	VEXT   $12, V8.B16, V12.B16, V14.B16
	VEXT   $12, V9.B16, V13.B16, V15.B16
	VFSUB  V14.S4, V6.S4, V6.S4
	VFSUB  V15.S4, V7.S4, V7.S4
	VST1.P [V6.S4], 16(R0)
	VST1.P [V7.S4], 16(R1)
	VMOV   V8.B16, V12.B16
	VMOV   V9.B16, V13.B16
	SUBS   $1, R3
	BNE    prestloop

	VMOV V12.S[3], R4
	MOVW R4, 0(R5)
	VMOV V13.S[3], R4
	MOVW R4, 4(R5)
	RET

// func dcRejectStereoNEON(dst, src *float64, coef, rest, tiny float32, m *[2]float32, pairs int)
TEXT ·dcRejectStereoNEON(SB), NOSPLIT, $0-48
	MOVD  dst+0(FP), R0
	MOVD  src+8(FP), R1
	MOVWU coef+16(FP), R3
	VDUP  R3, V10.S2
	MOVWU rest+20(FP), R3
	VDUP  R3, V11.S2
	MOVWU tiny+24(FP), R3
	VDUP  R3, V12.S2
	MOVD  m+32(FP), R4
	MOVD  pairs+40(FP), R2

	VLD1 (R4), [V13.S2] // [m0, m1]

dcloop:
	VLD1.P 16(R1), [V0.D2]
	VFCVTN V0.D2, V1.S2          // [x, y]
	VFSUB  V13.S2, V1.S2, V2.S2  // [x-m0, y-m1]
	VFCVTL V2.S2, V2.D2
	VST1.P [V2.D2], 16(R0)

	VFMUL  V10.S2, V1.S2, V3.S2  // coef*x
	VFADD  V12.S2, V3.S2, V3.S2  // coef*x + tiny
	VFMUL  V11.S2, V13.S2, V4.S2 // rest*m
	VFADD  V4.S2, V3.S2, V13.S2  // m = (coef*x + tiny) + rest*m

	SUBS $1, R2
	BNE  dcloop

	VST1 [V13.S2], (R4)
	RET

// func stereoEnergiesNEON(src *float64, groups int, sums *[4]float32)
// Each group is 4 stereo pairs (8 float64s). Sums products in exact left-to-right order.
TEXT ·stereoEnergiesNEON(SB), NOSPLIT, $0-24
	MOVD src+0(FP), R0
	MOVD groups+8(FP), R1
	MOVD sums+16(FP), R2

	VEOR V10.B16, V10.B16, V10.B16 // [xx, yy, xy, 0]
	VEOR V11.B16, V11.B16, V11.B16 // zero

seloop:
	VLD1.P  64(R0), [V0.D2, V1.D2, V2.D2, V3.D2]
	VFCVTN  V0.D2, V4.S2
	VFCVTN2 V1.D2, V4.S4
	VFCVTN  V2.D2, V5.S2
	VFCVTN2 V3.D2, V5.S4
	VUZP1   V5.S4, V4.S4, V6.S4 // x = [x0, x1, x2, x3]
	VUZP2   V5.S4, V4.S4, V7.S4 // y = [y0, y1, y2, y3]

	VFMUL V6.S4, V6.S4, V0.S4 // x*x
	VFMUL V7.S4, V7.S4, V1.S4 // y*y
	VFMUL V7.S4, V6.S4, V2.S4 // x*y

	// Transpose 4x4 of (V0, V1, V2, 0) so each column is [xx_k, yy_k, xy_k, 0].
	VTRN1 V1.S4, V0.S4, V4.S4 // [xx0, yy0, xx2, yy2]
	VTRN2 V1.S4, V0.S4, V5.S4 // [xx1, yy1, xx3, yy3]
	VTRN1 V11.S4, V2.S4, V6.S4 // [xy0, 0, xy2, 0]
	VTRN2 V11.S4, V2.S4, V7.S4 // [xy1, 0, xy3, 0]
	VTRN1 V6.D2, V4.D2, V0.D2 // pair 0: [xx0, yy0, xy0, 0]
	VTRN1 V7.D2, V5.D2, V1.D2 // pair 1: [xx1, yy1, xy1, 0]
	VTRN2 V6.D2, V4.D2, V2.D2 // pair 2: [xx2, yy2, xy2, 0]
	VTRN2 V7.D2, V5.D2, V3.D2 // pair 3: [xx3, yy3, xy3, 0]

	// Exact left-to-right addition: (((p0 + p1) + p2) + p3), then acc += sum.
	VFADD V1.S4, V0.S4, V0.S4
	VFADD V2.S4, V0.S4, V0.S4
	VFADD V3.S4, V0.S4, V0.S4
	VFADD V0.S4, V10.S4, V10.S4

	SUBS $1, R1
	BNE  seloop

	VST1 [V10.S4], (R2)
	RET

// func gain64NEON(x *float64, gain float32, blocks int)
TEXT ·gain64NEON(SB), NOSPLIT, $0-24
	MOVD  x+0(FP), R0
	MOVWU gain+8(FP), R2
	VDUP  R2, V10.S4
	MOVD  blocks+16(FP), R1

g64loop:
	VLD1    (R0), [V0.D2, V1.D2]
	VFCVTN  V0.D2, V2.S2
	VFCVTN2 V1.D2, V2.S4
	VFMUL   V10.S4, V2.S4, V2.S4
	VFCVTL  V2.S2, V0.D2
	VFCVTL2 V2.S4, V1.D2
	VST1.P  [V0.D2, V1.D2], 32(R0)
	SUBS    $1, R1
	BNE     g64loop
	RET

// func biquadStereoNEON(dst, src *float64, coef *[6]float32, s *[4]float32, pairs int)
// coef = [b0, b1, b2, a0, a1, tiny]; s = [l0, r0, l1, r1].
TEXT ·biquadStereoNEON(SB), NOSPLIT, $0-40
	MOVD dst+0(FP), R0
	MOVD src+8(FP), R1
	MOVD coef+16(FP), R2
	MOVD s+24(FP), R3
	MOVD pairs+32(FP), R4

	MOVWU 0(R2), R5
	VDUP  R5, V20.S2 // b0
	MOVWU 4(R2), R5
	VDUP  R5, V21.S2 // b1
	MOVWU 8(R2), R5
	VDUP  R5, V22.S2 // b2
	MOVWU 12(R2), R5
	VDUP  R5, V23.S2 // a0
	MOVWU 16(R2), R5
	VDUP  R5, V24.S2 // a1
	MOVWU 20(R2), R5
	VDUP  R5, V25.S2 // tiny

	VLD1 (R3), [V10.S2, V11.S2] // V10=[l0,r0], V11=[l1,r1]

bqloop:
	VLD1.P 16(R1), [V0.D2]
	VFCVTN V0.D2, V1.S2 // [x, y]

	// u = s0 + b0*x
	VFMUL V20.S2, V1.S2, V2.S2
	VFADD V2.S2, V10.S2, V3.S2 // u

	// s0 = (s1 - u*a0) + b1*x
	VFMUL V23.S2, V3.S2, V4.S2
	VFSUB V4.S2, V11.S2, V4.S2
	VFMUL V21.S2, V1.S2, V5.S2
	VFADD V5.S2, V4.S2, V10.S2

	// s1 = ((-u)*a1 + b2*x) + tiny
	VFNEG V3.S2, V6.S2
	VFMUL V24.S2, V6.S2, V6.S2
	VFMUL V22.S2, V1.S2, V7.S2
	VFADD V7.S2, V6.S2, V6.S2
	VFADD V25.S2, V6.S2, V11.S2

	VFCVTL V3.S2, V3.D2
	VST1.P [V3.D2], 16(R0)

	SUBS $1, R4
	BNE  bqloop

	VST1 [V10.S2, V11.S2], (R3)
	RET

// BQMONO_STEP runs one sample of the scalar DF-II-T recurrence using precomputed
// p0=b0*x in F1, p1=b1*x in F2, p2=b2*x in F3 (lane 0), appending y into V4.S[lane].
// F10 = s0, F11 = s1, F23 = a0, F24 = a1, F25 = tiny.
#define BQMONO_STEP(lane) \
	FADDS F1, F10, F7;       \
	FMULS F23, F7, F8;       \
	FSUBS F8, F11, F8;       \
	FADDS F2, F8, F10;       \
	FNEGS F7, F9;            \
	FMULS F24, F9, F9;       \
	FADDS F3, F9, F9;        \
	FADDS F25, F9, F11;      \
	VMOV  V7.S[0], V4.S[lane]

// func biquadMonoNEON(dst, src *float64, coef *[6]float32, s *[2]float32, blocks int)
// Four samples per pass: vectorizes float64->float32, b0/b1/b2 multiplies, and
// float32->float64 while preserving exact scalar DF-II-T rounding order (no FMA).
TEXT ·biquadMonoNEON(SB), NOSPLIT, $0-40
	MOVD  dst+0(FP), R0
	MOVD  src+8(FP), R1
	MOVD  coef+16(FP), R2
	MOVD  s+24(FP), R3
	MOVD  blocks+32(FP), R4

	MOVWU 0(R2), R5
	VDUP  R5, V20.S4 // b0
	MOVWU 4(R2), R5
	VDUP  R5, V21.S4 // b1
	MOVWU 8(R2), R5
	VDUP  R5, V22.S4 // b2
	FMOVS 12(R2), F23 // a0
	FMOVS 16(R2), F24 // a1
	FMOVS 20(R2), F25 // tiny
	FMOVS 0(R3), F10  // s0
	FMOVS 4(R3), F11  // s1

bqmloop:
	VLD1.P  32(R1), [V0.D2, V1.D2]
	VFCVTN  V0.D2, V0.S2
	VFCVTN2 V1.D2, V0.S4
	VFMUL   V20.S4, V0.S4, V1.S4 // b0*x[0..3]
	VFMUL   V21.S4, V0.S4, V2.S4 // b1*x[0..3]
	VFMUL   V22.S4, V0.S4, V3.S4 // b2*x[0..3]

	BQMONO_STEP(0)
	VEXT $4, V1.B16, V1.B16, V1.B16
	VEXT $4, V2.B16, V2.B16, V2.B16
	VEXT $4, V3.B16, V3.B16, V3.B16
	BQMONO_STEP(1)
	VEXT $4, V1.B16, V1.B16, V1.B16
	VEXT $4, V2.B16, V2.B16, V2.B16
	VEXT $4, V3.B16, V3.B16, V3.B16
	BQMONO_STEP(2)
	VEXT $4, V1.B16, V1.B16, V1.B16
	VEXT $4, V2.B16, V2.B16, V2.B16
	VEXT $4, V3.B16, V3.B16, V3.B16
	BQMONO_STEP(3)

	VFCVTL  V4.S2, V5.D2
	VFCVTL2 V4.S4, V6.D2
	VST1.P  [V5.D2, V6.D2], 32(R0)

	SUBS $1, R4
	BNE  bqmloop

	FMOVS F10, 0(R3)
	FMOVS F11, 4(R3)
	RET
