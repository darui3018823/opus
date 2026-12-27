//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// Four rotations per pass, as in mdct_amd64.s. VLD2 splits pairs into even
// and odd vectors; REV64 followed by EXT #8 reverses four lanes.

#define REV4(v) \
	VREV64 v.S4, v.S4 \
	VEXT   $8, v.B16, v.B16, v.B16

// func imdctPreNEON(fout *float32, x *float32, trig *float32, bitrev *int, n4, blocks int)
TEXT ·imdctPreNEON(SB), NOSPLIT, $0-48
	MOVD fout+0(FP), R0
	MOVD x+8(FP), R1
	MOVD trig+16(FP), R2
	MOVD bitrev+24(FP), R3
	MOVD n4+32(FP), R4
	MOVD blocks+40(FP), R5
	ADD  R4<<3, R1, R6 // x[2n4]
	SUB  $32, R6       // backward window x[2n4-8-2i]
	ADD  R4<<2, R2, R7 // trig[n4+i]

preloop:
	VLD2.P 32(R1), [V4.S4, V5.S4] // xp1 | odd
	VLD2   (R6), [V0.S4, V1.S4]   // even | xp2 reversed
	VORR   V1.B16, V1.B16, V5.B16
	REV4(V5)                      // xp2
	SUB    $32, R6

	VLD1.P 16(R2), [V6.S4] // t0
	VLD1.P 16(R7), [V7.S4] // t1
	VFMUL  V6.S4, V5.S4, V8.S4  // xp2*t0
	VFMUL  V7.S4, V4.S4, V9.S4  // xp1*t1
	VFADD  V9.S4, V8.S4, V10.S4 // yr
	VFMUL  V6.S4, V4.S4, V8.S4  // xp1*t0
	VFMUL  V7.S4, V5.S4, V9.S4  // xp2*t1
	VFSUB  V9.S4, V8.S4, V11.S4 // yi

	VZIP1 V10.S4, V11.S4, V12.S4 // (yi0, yr0, yi1, yr1)
	VZIP2 V10.S4, V11.S4, V13.S4
	MOVD.P 8(R3), R8
	ADD    R8<<3, R0, R8
	VST1   V12.D[0], (R8)
	MOVD.P 8(R3), R8
	ADD    R8<<3, R0, R8
	VST1   V12.D[1], (R8)
	MOVD.P 8(R3), R8
	ADD    R8<<3, R0, R8
	VST1   V13.D[0], (R8)
	MOVD.P 8(R3), R8
	ADD    R8<<3, R0, R8
	VST1   V13.D[1], (R8)

	SUBS $1, R5
	BNE  preloop
	RET

// func imdctPostNEON(buf *float32, fout, trig *float32, n4, blocks int)
TEXT ·imdctPostNEON(SB), NOSPLIT, $0-40
	MOVD buf+0(FP), R0
	MOVD fout+8(FP), R1
	MOVD trig+16(FP), R2
	MOVD n4+24(FP), R4
	MOVD blocks+32(FP), R5
	ADD  R4<<3, R1, R6
	SUB  $32, R6       // fout[n4-4-i]
	ADD  R4<<2, R2, R7 // trig[n4+i]
	SUB  $16, R7, R9   // trig[n4-4-i]
	ADD  R4<<3, R2, R10
	SUB  $16, R10      // trig[2n4-4-i]
	ADD  R4<<3, R0, R11
	SUB  $32, R11      // buf[2n4-8-2i]

postloop:
	// Forward: re = .i, im = .r
	VLD2.P 32(R1), [V0.S4, V1.S4]
	VLD1.P 16(R2), [V2.S4] // t0
	VLD1.P 16(R7), [V3.S4] // t1
	VFMUL  V2.S4, V1.S4, V4.S4
	VFMUL  V3.S4, V0.S4, V5.S4
	VFADD  V5.S4, V4.S4, V6.S4 // yr = re*t0 + im*t1
	VFMUL  V3.S4, V1.S4, V4.S4
	VFMUL  V2.S4, V0.S4, V5.S4
	VFSUB  V5.S4, V4.S4, V7.S4 // yi = re*t1 - im*t0

	// Backward, reversed into lanes i..i+3
	VLD2   (R6), [V8.S4, V9.S4]
	REV4(V8)
	REV4(V9)
	VLD1   (R9), [V10.S4]
	REV4(V10) // t0'
	VLD1   (R10), [V11.S4]
	REV4(V11) // t1'
	VFMUL  V10.S4, V9.S4, V12.S4
	VFMUL  V11.S4, V8.S4, V13.S4
	VFADD  V13.S4, V12.S4, V14.S4 // yr2 = re*t0' + im*t1'
	VFMUL  V11.S4, V9.S4, V12.S4
	VFMUL  V10.S4, V8.S4, V13.S4
	VFSUB  V13.S4, V12.S4, V15.S4 // yi2 = re*t1' - im*t0'

	// buf[2i..] = yr0, yi2_0, yr1, yi2_1, ...
	VORR   V15.B16, V15.B16, V20.B16
	VORR   V6.B16, V6.B16, V19.B16
	VST2.P [V19.S4, V20.S4], 32(R0)
	// buf[2n4-8-2i..] = yr2_3, yi_3, ..., yr2_0, yi_0
	REV4(V14)
	REV4(V7)
	VORR V14.B16, V14.B16, V19.B16
	VORR V7.B16, V7.B16, V20.B16
	VST2 [V19.S4, V20.S4], (R11)

	SUB  $32, R6
	SUB  $16, R9
	SUB  $16, R10
	SUB  $32, R11
	SUBS $1, R5
	BNE  postloop
	RET

// func tdacWindowNEON(buf, w *float32, n, blocks int)
TEXT ·tdacWindowNEON(SB), NOSPLIT, $0-32
	MOVD buf+0(FP), R0
	MOVD w+8(FP), R1
	MOVD n+16(FP), R2
	MOVD blocks+24(FP), R3
	ADD  R2<<2, R0, R4
	SUB  $16, R4
	ADD  R2<<2, R1, R5
	SUB  $16, R5

tdacloop:
	VLD1   (R0), [V0.S4] // x2
	VLD1   (R4), [V1.S4]
	REV4(V1)             // x1
	VLD1.P 16(R1), [V2.S4] // wi
	VLD1   (R5), [V3.S4]
	REV4(V3)             // wj
	VFMUL  V3.S4, V0.S4, V4.S4
	VFMUL  V2.S4, V1.S4, V5.S4
	VFSUB  V5.S4, V4.S4, V4.S4
	VFMUL  V2.S4, V0.S4, V6.S4
	VFMUL  V3.S4, V1.S4, V7.S4
	VFADD  V7.S4, V6.S4, V6.S4
	REV4(V6)
	VST1.P [V4.S4], 16(R0)
	VST1   [V6.S4], (R4)
	SUB    $16, R4
	SUB    $16, R5
	SUBS   $1, R3
	BNE    tdacloop
	RET

// func mdctPreNEON(fout, f, trig *float32, bitrev *int, n4, blocks int, scale float32)
TEXT ·mdctPreNEON(SB), NOSPLIT, $0-52
	MOVD  fout+0(FP), R0
	MOVD  f+8(FP), R1
	MOVD  trig+16(FP), R2
	MOVD  bitrev+24(FP), R3
	MOVD  n4+32(FP), R4
	MOVD  blocks+40(FP), R5
	FMOVS scale+48(FP), F16
	VDUP  V16.S[0], V16.S4
	ADD   R4<<2, R2, R7 // trig[n4+i]

fpreloop:
	VLD2.P 32(R1), [V4.S4, V5.S4] // re | im
	VLD1.P 16(R2), [V6.S4]        // t0
	VLD1.P 16(R7), [V7.S4]        // t1
	VFMUL  V6.S4, V4.S4, V8.S4    // re*t0
	VFMUL  V7.S4, V5.S4, V9.S4    // im*t1
	VFSUB  V9.S4, V8.S4, V10.S4   // yr
	VFMUL  V6.S4, V5.S4, V8.S4    // im*t0
	VFMUL  V7.S4, V4.S4, V9.S4    // re*t1
	VFADD  V9.S4, V8.S4, V11.S4   // yi
	VFMUL  V16.S4, V10.S4, V10.S4
	VFMUL  V16.S4, V11.S4, V11.S4

	VZIP1 V11.S4, V10.S4, V12.S4 // (yr0, yi0, yr1, yi1)
	VZIP2 V11.S4, V10.S4, V13.S4
	MOVD.P 8(R3), R8
	ADD    R8<<3, R0, R8
	VST1   V12.D[0], (R8)
	MOVD.P 8(R3), R8
	ADD    R8<<3, R0, R8
	VST1   V12.D[1], (R8)
	MOVD.P 8(R3), R8
	ADD    R8<<3, R0, R8
	VST1   V13.D[0], (R8)
	MOVD.P 8(R3), R8
	ADD    R8<<3, R0, R8
	VST1   V13.D[1], (R8)

	SUBS $1, R5
	BNE  fpreloop
	RET

// func mdctPostNEON(out, fout, trig *float32, n4, blocks int)
TEXT ·mdctPostNEON(SB), NOSPLIT, $0-40
	MOVD out+0(FP), R0
	MOVD fout+8(FP), R1
	MOVD trig+16(FP), R2
	MOVD n4+24(FP), R4
	MOVD blocks+32(FP), R5
	ADD  R4<<3, R1, R6
	SUB  $32, R6       // fout[n4-4-i]
	ADD  R4<<2, R2, R7 // trig[n4+i]
	SUB  $16, R7, R9   // trig[n4-4-i]
	ADD  R4<<3, R2, R10
	SUB  $16, R10      // trig[2n4-4-i]
	ADD  R4<<3, R0, R11
	SUB  $32, R11      // out[2n4-8-2i]

fpostloop:
	// Low end: k = i..i+3
	VLD2.P 32(R1), [V0.S4, V1.S4] // fr | fi
	VLD1.P 16(R2), [V2.S4]        // t0
	VLD1.P 16(R7), [V3.S4]        // t1
	VFMUL  V3.S4, V1.S4, V4.S4
	VFMUL  V2.S4, V0.S4, V5.S4
	VFSUB  V5.S4, V4.S4, V19.S4   // yr = fi*t1 - fr*t0
	VFMUL  V3.S4, V0.S4, V4.S4
	VFMUL  V2.S4, V1.S4, V5.S4
	VFADD  V5.S4, V4.S4, V22.S4   // yi = fr*t1 + fi*t0

	// High end: k = n4-4-i..n4-1-i
	VLD2  (R6), [V0.S4, V1.S4]
	VLD1  (R9), [V2.S4]
	VLD1  (R10), [V3.S4]
	VFMUL V3.S4, V1.S4, V4.S4
	VFMUL V2.S4, V0.S4, V5.S4
	VFSUB V5.S4, V4.S4, V21.S4
	VFMUL V3.S4, V0.S4, V4.S4
	VFMUL V2.S4, V1.S4, V5.S4
	VFADD V5.S4, V4.S4, V20.S4

	// yi of one end interleaves, reversed, with yr of the other.
	REV4(V20)
	REV4(V22)
	VST2.P [V19.S4, V20.S4], 32(R0)
	VST2   [V21.S4, V22.S4], (R11)

	SUB  $32, R6
	SUB  $16, R9
	SUB  $16, R10
	SUB  $32, R11
	SUBS $1, R5
	BNE  fpostloop
	RET

// func mdctFoldHeadNEON(f, a, b, c, d, w1, w2 *float32)
// Computes 4 pairs:
//   f[2k]   = a[2k]*w2[7-2k] + b[7-2k]*w1[2k]
//   f[2k+1] = c[2k]*w1[2k]   - d[7-2k]*w2[7-2k]
TEXT ·mdctFoldHeadNEON(SB), NOSPLIT, $0-56
	MOVD f+0(FP), R0
	MOVD a+8(FP), R1
	MOVD b+16(FP), R2
	MOVD c+24(FP), R3
	MOVD d+32(FP), R4
	MOVD w1+40(FP), R5
	MOVD w2+48(FP), R6

	VLD2 (R1), [V0.S4, V1.S4]   // V0 = a[0,2,4,6]
	VLD2 (R2), [V2.S4, V3.S4]   // V3 = b[1,3,5,7]
	REV4(V3)                    // V3 = b[7,5,3,1]
	VLD2 (R3), [V4.S4, V5.S4]   // V4 = c[0,2,4,6]
	VLD2 (R4), [V6.S4, V7.S4]   // V7 = d[1,3,5,7]
	REV4(V7)                    // V7 = d[7,5,3,1]
	VLD2 (R5), [V16.S4, V17.S4] // V16 = w1[0,2,4,6]
	VLD2 (R6), [V18.S4, V19.S4] // V19 = w2[1,3,5,7]
	REV4(V19)                   // V19 = w2[7,5,3,1]

	VFMUL V19.S4, V0.S4, V20.S4
	VFMUL V16.S4, V3.S4, V21.S4
	VFADD V21.S4, V20.S4, V20.S4 // even

	VFMUL V16.S4, V4.S4, V21.S4
	VFMUL V19.S4, V7.S4, V22.S4
	VFSUB V22.S4, V21.S4, V21.S4 // odd

	VST2 [V20.S4, V21.S4], (R0)
	RET

// func mdctFoldTailNEON(f, a, b, c, d, w1, w2 *float32)
// Computes 4 pairs:
//   f[2k]   = (-a[2k])*w1[2k] + b[7-2k]*w2[7-2k]
//   f[2k+1] = c[2k]*w2[7-2k]  + d[7-2k]*w1[2k]
TEXT ·mdctFoldTailNEON(SB), NOSPLIT, $0-56
	MOVD f+0(FP), R0
	MOVD a+8(FP), R1
	MOVD b+16(FP), R2
	MOVD c+24(FP), R3
	MOVD d+32(FP), R4
	MOVD w1+40(FP), R5
	MOVD w2+48(FP), R6

	VLD2 (R1), [V0.S4, V1.S4]
	VLD2 (R2), [V2.S4, V3.S4]
	REV4(V3)
	VLD2 (R3), [V4.S4, V5.S4]
	VLD2 (R4), [V6.S4, V7.S4]
	REV4(V7)
	VLD2 (R5), [V16.S4, V17.S4]
	VLD2 (R6), [V18.S4, V19.S4]
	REV4(V19)

	VFNEG V0.S4, V0.S4
	VFMUL V16.S4, V0.S4, V20.S4
	VFMUL V19.S4, V3.S4, V21.S4
	VFADD V21.S4, V20.S4, V20.S4 // even

	VFMUL V19.S4, V4.S4, V21.S4
	VFMUL V16.S4, V7.S4, V22.S4
	VFADD V22.S4, V21.S4, V21.S4 // odd

	VST2 [V20.S4, V21.S4], (R0)
	RET

// func mdctFoldMidNEON(f, a, b *float32, blocks int)
// Each block writes 4 pairs: f[2k]=b[7-2k], f[2k+1]=a[2k]; a advances +8 floats, b retreats -8 floats.
TEXT ·mdctFoldMidNEON(SB), NOSPLIT, $0-32
	MOVD f+0(FP), R0
	MOVD a+8(FP), R1
	MOVD b+16(FP), R2
	MOVD blocks+24(FP), R3

midloop:
	VLD2.P 32(R1), [V2.S4, V3.S4] // V2 = a[0,2,4,6]
	VLD2   (R2), [V0.S4, V1.S4]   // V1 = b[1,3,5,7]
	REV4(V1)                      // V1 = b[7,5,3,1]
	VST2.P [V1.S4, V2.S4], 32(R0)
	SUB    $32, R2
	SUBS   $1, R3
	BNE    midloop
	RET
