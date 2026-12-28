//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// A row of the filter waits 7 cycles or more for the one before, so three
// samples run at once, each a row behind the one before it, on whose rows it
// depends.

// ROW computes one row for two of the lanes: t is replaced by
// s0 + warping*(s1-t), where s0 and s1 are the row before and the same row at
// the sample before, and sum gets the product with the sample x on top of
// from. t0 is the new row's place, t1 the last one's.
#define ROW(t0, t1, s0, s1, x, from, sum, tmp) \
	VFSUB t1.D2, s1.D2, tmp.D2   \
	VFMUL V31.D2, tmp.D2, tmp.D2 \
	VFADD tmp.D2, s0.D2, t0.D2   \
	VFMUL t0.D2, x.D2, tmp.D2    \
	VFADD tmp.D2, from.D2, sum.D2

// STEP does row m of the first sample, row m-1 of the second and row m-2 of
// the third. V0 to V5 are the samples; the first one's rows m-2 and m-1 are in
// a0 and a1, the second's rows m-3 and m-2 in b0 and b1, and the third's row
// m-3 in V14 and V15. s0 and s1 are the rows of the state for the first
// sample, V20 and V21 the sum of row m-1, V22 and V23 that of row m-2.
#define STEP(a0l, a0h, a1l, a1h, b0l, b0h, b1l, b1h, s0l, s0h, s1l, s1h) \
	VLD1.P 32(R7), [s1l.D2, s1h.D2]             \
	VLD1.P 32(R8), [V26.D2, V27.D2]             \
	ROW(V14, V14, b0l, b1l, V4, V22, V24, V28)  \
	ROW(V15, V15, b0h, b1h, V5, V23, V25, V29)  \
	ROW(b0l, b1l, a0l, a1l, V2, V20, V22, V28)  \
	ROW(b0h, b1h, a0h, a1h, V3, V21, V23, V29)  \
	ROW(a0l, a1l, s0l, s1l, V0, V26, V20, V28)  \
	ROW(a0h, a1h, s0h, s1h, V1, V27, V21, V29)  \
	VST1.P [V14.D2, V15.D2], 32(R10)            \
	VST1.P [V24.D2, V25.D2], 32(R11)

// func warpedAutocorr4NEON(c, s *[MaxShapeOrder+1][4]float64, x *[4]float64, n, order int, warping float64)
// Processes 4 independent float64 lanes as two V.D2 vectors (lo: lanes 0..1, hi: lanes 2..3),
// keeping exact scalar operation order (no fused ops).
TEXT ·warpedAutocorr4NEON(SB), NOSPLIT, $0-48
	MOVD c+0(FP), R0
	MOVD s+8(FP), R1
	MOVD x+16(FP), R2
	MOVD n+24(FP), R3
	MOVD order+32(FP), R4
	MOVD warping+40(FP), R5
	VDUP R5, V31.D2
	CMP  $4, R4
	BLT  single

three:
	SUBS   $3, R3
	BLT    rest
	VLD1.P 64(R2), [V0.D2, V1.D2, V2.D2, V3.D2]
	VLD1.P 32(R2), [V4.D2, V5.D2]
	MOVD   R1, R7  // the state to read
	MOVD   R0, R8  // the sums to read
	MOVD   R1, R10 // the state to write
	MOVD   R0, R11 // the sums to write

	// Row 0 is the sample.
	VLD1.P 32(R7), [V16.D2, V17.D2]
	VLD1.P 32(R8), [V24.D2, V25.D2]
	VFMUL  V0.D2, V0.D2, V28.D2
	VFMUL  V1.D2, V1.D2, V29.D2
	VFADD  V28.D2, V24.D2, V24.D2
	VFADD  V29.D2, V25.D2, V25.D2
	VFMUL  V2.D2, V2.D2, V28.D2
	VFMUL  V3.D2, V3.D2, V29.D2
	VFADD  V28.D2, V24.D2, V24.D2
	VFADD  V29.D2, V25.D2, V25.D2
	VFMUL  V4.D2, V4.D2, V28.D2
	VFMUL  V5.D2, V5.D2, V29.D2
	VFADD  V28.D2, V24.D2, V24.D2
	VFADD  V29.D2, V25.D2, V25.D2
	VST1.P [V24.D2, V25.D2], 32(R11)

	// Row 1 of the first sample, then row 2 and row 1 of the second
	VLD1.P 32(R7), [V18.D2, V19.D2]
	VLD1.P 32(R8), [V26.D2, V27.D2]
	ROW(V6, V0, V16, V18, V0, V26, V20, V28)
	ROW(V7, V1, V17, V19, V1, V27, V21, V29)
	ROW(V12, V2, V0, V6, V2, V20, V22, V28)
	ROW(V13, V3, V1, V7, V3, V21, V23, V29)
	VLD1.P 32(R7), [V16.D2, V17.D2]
	VLD1.P 32(R8), [V26.D2, V27.D2]
	ROW(V8, V6, V18, V16, V0, V26, V20, V28)
	ROW(V9, V7, V19, V17, V1, V27, V21, V29)
	VMOV   V2.B16, V10.B16
	VMOV   V3.B16, V11.B16
	VMOV   V4.B16, V14.B16
	VMOV   V5.B16, V15.B16
	VST1.P [V4.D2, V5.D2], 32(R10)
	LSR    $1, R4, R9
	SUB    $1, R9

threerows:
	STEP(V6, V7, V8, V9, V10, V11, V12, V13, V16, V17, V18, V19)
	STEP(V8, V9, V6, V7, V12, V13, V10, V11, V18, V19, V16, V17)
	SUBS $1, R9
	BNE  threerows

	// The last row of the second sample and the last two of the third
	ROW(V14, V14, V10, V12, V4, V22, V24, V28)
	ROW(V15, V15, V11, V13, V5, V23, V25, V29)
	ROW(V10, V12, V6, V8, V2, V20, V22, V28)
	ROW(V11, V13, V7, V9, V3, V21, V23, V29)
	VST1.P [V14.D2, V15.D2], 32(R10)
	VST1.P [V24.D2, V25.D2], 32(R11)
	ROW(V14, V14, V12, V10, V4, V22, V24, V28)
	ROW(V15, V15, V13, V11, V5, V23, V25, V29)
	VST1   [V14.D2, V15.D2], (R10)
	VST1   [V24.D2, V25.D2], (R11)
	B      three

rest:
	ADDS $3, R3
	BEQ  done

single:
	LSR $1, R4, R6 // order / 2 (number of 2-tap iterations)

sampleloop:
	VLD1.P 32(R2), [V0.D2, V1.D2] // x = [x0,x1], [x2,x3]
	VMOV   V0.B16, V2.B16         // t_lo = x_lo
	VMOV   V1.B16, V3.B16         // t_hi = x_hi

	MOVD R1, R7 // &s[0]
	MOVD R0, R8 // &c[0]
	MOVD R6, R9 // pairs remaining

	VLD1 (R7), [V4.D2, V5.D2] // s0 = s[0]

taploop:
	ADD  $32, R7, R10
	VLD1 (R10), [V6.D2, V7.D2] // s1 = s[i+1]

	// u = s0 + warping * (s1 - t)
	VFSUB V2.D2, V6.D2, V8.D2
	VFSUB V3.D2, V7.D2, V9.D2
	VFMUL V31.D2, V8.D2, V8.D2
	VFMUL V31.D2, V9.D2, V9.D2
	VFADD V8.D2, V4.D2, V8.D2 // u_lo
	VFADD V9.D2, V5.D2, V9.D2 // u_hi

	// s[i] = t
	VST1 [V2.D2, V3.D2], (R7)

	// c[i] += x * t
	VLD1   (R8), [V10.D2, V11.D2]
	VFMUL  V2.D2, V0.D2, V12.D2
	VFMUL  V3.D2, V1.D2, V13.D2
	VFADD  V12.D2, V10.D2, V10.D2
	VFADD  V13.D2, V11.D2, V11.D2
	VST1.P [V10.D2, V11.D2], 32(R8)

	// Load s2 = s[i+2] into V4, V5 (becomes s0 of next iteration).
	ADD  $64, R7, R7
	VLD1 (R7), [V4.D2, V5.D2]

	// t = s1 + warping * (s2 - u)
	VFSUB V8.D2, V4.D2, V2.D2
	VFSUB V9.D2, V5.D2, V3.D2
	VFMUL V31.D2, V2.D2, V2.D2
	VFMUL V31.D2, V3.D2, V3.D2
	VFADD V2.D2, V6.D2, V2.D2 // t_lo
	VFADD V3.D2, V7.D2, V3.D2 // t_hi

	// s[i+1] = u
	VST1 [V8.D2, V9.D2], (R10)

	// c[i+1] += x * u
	VLD1   (R8), [V10.D2, V11.D2]
	VFMUL  V8.D2, V0.D2, V12.D2
	VFMUL  V9.D2, V1.D2, V13.D2
	VFADD  V12.D2, V10.D2, V10.D2
	VFADD  V13.D2, V11.D2, V11.D2
	VST1.P [V10.D2, V11.D2], 32(R8)

	SUBS $1, R9
	BNE  taploop

	// Final tap: s[order] = t; c[order] += x * t
	VST1  [V2.D2, V3.D2], (R7)
	VLD1  (R8), [V10.D2, V11.D2]
	VFMUL V2.D2, V0.D2, V12.D2
	VFMUL V3.D2, V1.D2, V13.D2
	VFADD V12.D2, V10.D2, V10.D2
	VFADD V13.D2, V11.D2, V11.D2
	VST1  [V10.D2, V11.D2], (R8)

	SUBS $1, R3
	BNE  sampleloop

done:
	RET
