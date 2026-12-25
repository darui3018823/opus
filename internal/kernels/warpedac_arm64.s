//go:build arm64 && go1.27 && !purego

#include "textflag.h"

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
	VDUP R5, V20.D2 // warping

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
	VFMUL V20.D2, V8.D2, V8.D2
	VFMUL V20.D2, V9.D2, V9.D2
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
	VFMUL V20.D2, V2.D2, V2.D2
	VFMUL V20.D2, V3.D2, V3.D2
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
	RET
