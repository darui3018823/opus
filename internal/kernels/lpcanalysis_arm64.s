//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// Directly narrows int32 inputs into a sliding 16-sample int16 window in
// V16.H8..V17.H8, loading only 4 int32s per 4 outputs and accumulating all
// 16 taps per output with VSMULL/VSMLAL/VSMLAL2. VSRSHR $12 matches
// ((v>>11)+1)>>1 for every int32, and VSQXTN saturates to int16.

// func lpcAnalysis4NEON(out *int16, in *int32, outIn *int32, taps *[16]int16, n int)
TEXT ·lpcAnalysis4NEON(SB), NOSPLIT, $0-40
	MOVD out+0(FP), R0
	MOVD in+8(FP), R1
	MOVD outIn+16(FP), R2
	MOVD taps+24(FP), R3
	MOVD n+32(FP), R4
	LSR  $2, R4

	VLD1 (R3), [V8.H8, V9.H8]

	// Preload initial 16 history samples int16(in[0..15]) into V16.H8, V17.H8.
	VLD1.P 32(R1), [V0.S4, V1.S4]
	VLD1.P 32(R1), [V2.S4, V3.S4]
	VUZP1  V1.H8, V0.H8, V16.H8
	VUZP1  V3.H8, V2.H8, V17.H8

lpcloop:
	// Load next 4 samples int16(in[i+16..i+19]) into V18.H4.
	VLD1.P 16(R1), [V4.S4]
	VXTN   V4.S4, V18.H4

	// Output 0: window [0..15]
	VSMULL  V8.H4, V16.H4, V0.S4
	VSMLAL2 V8.H8, V16.H8, V0.S4
	VSMLAL  V9.H4, V17.H4, V0.S4
	VSMLAL2 V9.H8, V17.H8, V0.S4

	// Output 1: window [1..16]
	VEXT    $2, V17.B16, V16.B16, V19.B16
	VEXT    $2, V18.B16, V17.B16, V20.B16
	VSMULL  V8.H4, V19.H4, V1.S4
	VSMLAL2 V8.H8, V19.H8, V1.S4
	VSMLAL  V9.H4, V20.H4, V1.S4
	VSMLAL2 V9.H8, V20.H8, V1.S4

	// Output 2: window [2..17]
	VEXT    $4, V17.B16, V16.B16, V19.B16
	VEXT    $4, V18.B16, V17.B16, V20.B16
	VSMULL  V8.H4, V19.H4, V2.S4
	VSMLAL2 V8.H8, V19.H8, V2.S4
	VSMLAL  V9.H4, V20.H4, V2.S4
	VSMLAL2 V9.H8, V20.H8, V2.S4

	// Output 3: window [3..18]
	VEXT    $6, V17.B16, V16.B16, V19.B16
	VEXT    $6, V18.B16, V17.B16, V20.B16
	VSMULL  V8.H4, V19.H4, V3.S4
	VSMLAL2 V8.H8, V19.H8, V3.S4
	VSMLAL  V9.H4, V20.H4, V3.S4
	VSMLAL2 V9.H8, V20.H8, V3.S4

	// Advance sliding window by 4 samples.
	VEXT $8, V17.B16, V16.B16, V16.B16
	VEXT $8, V18.B16, V17.B16, V17.B16

	// Reduce 4 outputs, subtract from outIn<<12, round >>12, saturate to int16.
	VADDP  V1.S4, V0.S4, V4.S4
	VADDP  V3.S4, V2.S4, V5.S4
	VADDP  V5.S4, V4.S4, V6.S4
	VLD1.P 16(R2), [V10.S4]
	VSHL   $12, V10.S4, V10.S4
	VSUB   V6.S4, V10.S4, V10.S4
	VSRSHR $12, V10.S4, V10.S4
	VSQXTN V10.S4, V11.H4
	VST1.P [V11.H4], 8(R0)

	SUBS $1, R4
	BNE  lpcloop
	RET
