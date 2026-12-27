//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// func nlsfVQErrors16NEON(errs *int64, target *int16, cb1Q8 *uint8, cb1WghtQ9 *int16, nEntries int)
TEXT ·nlsfVQErrors16NEON(SB), NOSPLIT, $0-40
	MOVD errs+0(FP), R0
	MOVD target+8(FP), R1
	MOVD cb1Q8+16(FP), R2
	MOVD cb1WghtQ9+24(FP), R3
	MOVD nEntries+32(FP), R4

	// Load target[0..15] widened to int32 in V20..V23; zero in V24.
	VLD1   (R1), [V0.H8, V1.H8]
	VSXTL  V0.H4, V20.S4
	VSXTL2 V0.H8, V21.S4
	VSXTL  V1.H4, V22.S4
	VSXTL2 V1.H8, V23.S4
	VEOR   V24.B16, V24.B16, V24.B16

loop16:
	// Load cb1Q8[0..15] -> uint32 << 7 -> diffQ15 = target - (cb1Q8 << 7).
	VLD1.P  16(R2), [V0.B16]
	VUXTL   V0.B8, V4.H8
	VUXTL2  V0.B16, V5.H8
	VUXTL   V4.H4, V0.S4
	VUXTL2  V4.H8, V1.S4
	VUXTL   V5.H4, V2.S4
	VUXTL2  V5.H8, V3.S4
	VSHL    $7, V0.S4, V0.S4
	VSHL    $7, V1.S4, V1.S4
	VSHL    $7, V2.S4, V2.S4
	VSHL    $7, V3.S4, V3.S4
	VSUB    V0.S4, V20.S4, V0.S4
	VSUB    V1.S4, V21.S4, V1.S4
	VSUB    V2.S4, V22.S4, V2.S4
	VSUB    V3.S4, V23.S4, V3.S4

	// Load cb1WghtQ9[0..15] -> int32 -> diffwQ24 = diffQ15 * w.
	VLD1.P  32(R3), [V4.H8, V5.H8]
	VSXTL   V4.H4, V6.S4
	VSXTL2  V4.H8, V7.S4
	VSXTL   V5.H4, V8.S4
	VSXTL2  V5.H8, V9.S4
	VMUL    V6.S4, V0.S4, V0.S4
	VMUL    V7.S4, V1.S4, V1.S4
	VMUL    V8.S4, V2.S4, V2.S4
	VMUL    V9.S4, V3.S4, V3.S4

	// predQ24[m] = diffwQ24[m+1], predQ24[15] = 0.
	VEXT    $4, V1.B16, V0.B16, V4.B16
	VEXT    $4, V2.B16, V1.B16, V5.B16
	VEXT    $4, V3.B16, V2.B16, V6.B16
	VEXT    $4, V24.B16, V3.B16, V7.B16
	VSSHR   $1, V4.S4, V4.S4
	VSSHR   $1, V5.S4, V5.S4
	VSSHR   $1, V6.S4, V6.S4
	VSSHR   $1, V7.S4, V7.S4
	VSUB    V4.S4, V0.S4, V0.S4
	VSUB    V5.S4, V1.S4, V1.S4
	VSUB    V6.S4, V2.S4, V2.S4
	VSUB    V7.S4, V3.S4, V3.S4
	VABS    V0.S4, V0.S4
	VABS    V1.S4, V1.S4
	VABS    V2.S4, V2.S4
	VABS    V3.S4, V3.S4

	// Sum two abs vectors in uint32 (< 3*2^30 < 2^32), then widen to uint64.
	VADD    V1.S4, V0.S4, V0.S4
	VADD    V3.S4, V2.S4, V2.S4
	VUXTL   V0.S2, V4.D2
	VUXTL2  V0.S4, V5.D2
	VUXTL   V2.S2, V6.D2
	VUXTL2  V2.S4, V7.D2
	VADD    V5.D2, V4.D2, V4.D2
	VADD    V7.D2, V6.D2, V6.D2
	VADD    V6.D2, V4.D2, V4.D2
	VADDP   V4.D2, V4.D2, V4.D2
	FMOVD.P F4, 8(R0)

	SUBS    $1, R4
	BNE     loop16
	RET

// func nlsfVQErrors10NEON(errs *int64, target *int16, cb1Q8 *uint8, cb1WghtQ9 *int16, nEntries int)
TEXT ·nlsfVQErrors10NEON(SB), NOSPLIT, $0-40
	MOVD errs+0(FP), R0
	MOVD target+8(FP), R1
	MOVD cb1Q8+16(FP), R2
	MOVD cb1WghtQ9+24(FP), R3
	MOVD nEntries+32(FP), R4

	// Load target[0..9] into V20 (0..3), V21 (4..7), V22 (8..9, 0, 0).
	VLD1   (R1), [V0.H8]
	VSXTL  V0.H4, V20.S4
	VSXTL2 V0.H8, V21.S4
	VEOR   V22.B16, V22.B16, V22.B16
	MOVH   16(R1), R5
	MOVH   18(R1), R6
	VMOV   R5, V22.S[0]
	VMOV   R6, V22.S[1]
	VEOR   V24.B16, V24.B16, V24.B16

loop10:
	// cb1Q8[0..9] -> V0, V1, V2 (lanes 2,3 of V2 stay 0).
	VLD1    (R2), [V0.B8]
	MOVHU   8(R2), R5
	ADD     $10, R2
	VUXTL   V0.B8, V4.H8
	VUXTL   V4.H4, V0.S4
	VUXTL2  V4.H8, V1.S4
	VEOR    V2.B16, V2.B16, V2.B16
	AND     $0xff, R5, R6
	LSR     $8, R5, R7
	VMOV    R6, V2.S[0]
	VMOV    R7, V2.S[1]
	VSHL    $7, V0.S4, V0.S4
	VSHL    $7, V1.S4, V1.S4
	VSHL    $7, V2.S4, V2.S4
	VSUB    V0.S4, V20.S4, V0.S4
	VSUB    V1.S4, V21.S4, V1.S4
	VSUB    V2.S4, V22.S4, V2.S4

	// cb1WghtQ9[0..9] -> V6, V7, V8 (lanes 2,3 of V8 stay 0).
	VLD1    (R3), [V4.H8]
	MOVH    16(R3), R5
	MOVH    18(R3), R6
	ADD     $20, R3
	VSXTL   V4.H4, V6.S4
	VSXTL2  V4.H8, V7.S4
	VEOR    V8.B16, V8.B16, V8.B16
	VMOV    R5, V8.S[0]
	VMOV    R6, V8.S[1]
	VMUL    V6.S4, V0.S4, V0.S4
	VMUL    V7.S4, V1.S4, V1.S4
	VMUL    V8.S4, V2.S4, V2.S4

	// predQ24[m] = diffwQ24[m+1], predQ24[9] = 0 (already 0 in V2.S[2..3]!).
	VEXT    $4, V1.B16, V0.B16, V4.B16
	VEXT    $4, V2.B16, V1.B16, V5.B16
	VEXT    $4, V24.B16, V2.B16, V6.B16
	VSSHR   $1, V4.S4, V4.S4
	VSSHR   $1, V5.S4, V5.S4
	VSSHR   $1, V6.S4, V6.S4
	VSUB    V4.S4, V0.S4, V0.S4
	VSUB    V5.S4, V1.S4, V1.S4
	VSUB    V6.S4, V2.S4, V2.S4
	VABS    V0.S4, V0.S4
	VABS    V1.S4, V1.S4
	VABS    V2.S4, V2.S4

	VADD    V1.S4, V0.S4, V0.S4
	VUXTL   V0.S2, V4.D2
	VUXTL2  V0.S4, V5.D2
	VUXTL   V2.S2, V6.D2 // only lanes 0,1 are non-zero!
	VADD    V5.D2, V4.D2, V4.D2
	VADD    V6.D2, V4.D2, V4.D2
	VADDP   V4.D2, V4.D2, V4.D2
	FMOVD.P F4, 8(R0)

	SUBS    $1, R4
	BNE     loop10
	RET
