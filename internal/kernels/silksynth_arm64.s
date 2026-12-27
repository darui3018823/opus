//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// FAR_PAIR accumulates smulwb(vsA[idxA], tapA) into V0.S4 and
// smulwb(vsB[idxB], tapB) into V6.S4 with zero memory loads and zero
// GP->SIMD transfers, interleaving both halves across Neoverse V2's ASIMD pipes.
#define FAR_PAIR(vsA, idxA, tapA, vsB, idxB, tapB) \
	VDUP    vsA.S[idxA], V1.S4     \
	VDUP    vsB.S[idxB], V2.S4     \
	VSMULL  tapA.S2, V1.S2, V3.D2  \
	VSMULL2 tapA.S4, V1.S4, V4.D2  \
	VSMULL  tapB.S2, V2.S2, V7.D2  \
	VSMULL2 tapB.S4, V2.S4, V12.D2 \
	VSHRN   $16, V3.D2, V3.S2      \
	VSHRN   $16, V7.D2, V7.S2      \
	VSHRN2  $16, V4.D2, V3.S4      \
	VSHRN2  $16, V12.D2, V7.S4     \
	VADD    V3.S4, V0.S4, V0.S4    \
	VADD    V7.S4, V6.S4, V6.S4

// func lpcSynthNEON(s, res *int32, a *[16]int16, order, blocks int) int
//
// All 14 shifted tap windows taps[2+q..5+q] live in V14..V27 and the 16-sample
// history s[-16..-1] lives in V8..V11 across blocks, eliminating the stack
// frame, all history/tap memory reads, and all GP->SIMD transfers in the far
// accumulation. The known s[-2] and s[-1] near terms are folded into base0..3
// ahead of time so each output in y0..y3 depends on the previous one through
// just MUL -> ASR $16 -> ADD<<4 (4 cycles per sample on Neoverse V2).
TEXT ·lpcSynthNEON(SB), NOSPLIT, $0-48
	MOVD s+0(FP), R0
	MOVD res+8(FP), R1
	MOVD a+16(FP), R2
	MOVD order+24(FP), R3
	MOVD blocks+32(FP), R4

	// Widen a[0..15] to int32 and prebuild the 14 tap windows in V14..V27.
	VLD1   (R2), [V0.H8, V1.H8]
	VSXTL  V0.H4, V2.S4             // a[0..3]
	VSXTL2 V0.H8, V3.S4             // a[4..7]
	VSXTL  V1.H4, V4.S4             // a[8..11]
	VSXTL2 V1.H8, V5.S4             // a[12..15]
	VEOR   V6.B16, V6.B16, V6.B16   // zeros

	VEXT   $8, V3.B16, V2.B16, V14.B16  // q=0:  taps[2..5]
	VEXT   $12, V3.B16, V2.B16, V15.B16 // q=1:  taps[3..6]
	VMOV   V3.B16, V16.B16              // q=2:  taps[4..7]
	VEXT   $4, V4.B16, V3.B16, V17.B16  // q=3:  taps[5..8]
	VEXT   $8, V4.B16, V3.B16, V18.B16  // q=4:  taps[6..9]
	VEXT   $12, V4.B16, V3.B16, V19.B16 // q=5:  taps[7..10]
	VMOV   V4.B16, V20.B16              // q=6:  taps[8..11]
	VEXT   $4, V5.B16, V4.B16, V21.B16  // q=7:  taps[9..12]
	VEXT   $8, V5.B16, V4.B16, V22.B16  // q=8:  taps[10..13]
	VEXT   $12, V5.B16, V4.B16, V23.B16 // q=9:  taps[11..14]
	VMOV   V5.B16, V24.B16              // q=10: taps[12..15]
	VEXT   $4, V6.B16, V5.B16, V25.B16  // q=11: taps[13..16]
	VEXT   $8, V6.B16, V5.B16, V26.B16  // q=12: taps[14..17]
	VEXT   $12, V6.B16, V5.B16, V27.B16 // q=13: taps[15..18]

	// Load scalar taps a[0..4] sign-extended to int64.
	MOVH 0(R2), R12 // a[0]
	MOVH 2(R2), R13 // a[1]
	MOVH 4(R2), R14 // a[2]
	MOVH 6(R2), R15 // a[3]
	MOVH 8(R2), R16 // a[4]

	// Constants in V28..V31.
	LSR  $1, R3, R8
	VDUP R8, V28.S4 // order >> 1
	MOVW $0x04000000, R8
	VDUP R8, V29.S4 // farBias
	MOVW $0x40000000, R8
	VDUP R8, V30.S4 // resBias
	MOVW $0xF8000000, R8
	VDUP R8, V31.S4 // rangeMask

	// Load initial history s[-16..-1] into V8..V11 and scalar s[-2], s[-1].
	SUB  $64, R0, R8
	VLD1 (R8), [V8.S4, V9.S4, V10.S4, V11.S4]
	MOVW -8(R0), R10 // s[-2]
	MOVW -4(R0), R11 // s[-1]

	MOVD $0, R5 // blocks done
	MOVD $0x40000000, R25
	MOVD $-0x80000000, R26

synthblock:
	VMOV V28.B16, V0.B16
	VEOR V6.B16, V6.B16, V6.B16
	CMP  $10, R3
	BLE  synthrows8
	FAR_PAIR(V8, 0, V27, V8, 1, V26) // q=13 (s[-16]), q=12 (s[-15])
	FAR_PAIR(V8, 2, V25, V8, 3, V24) // q=11 (s[-14]), q=10 (s[-13])
	FAR_PAIR(V9, 0, V23, V9, 1, V22) // q=9  (s[-12]), q=8  (s[-11])

synthrows8:
	FAR_PAIR(V9, 2, V21, V9, 3, V20)   // q=7 (s[-10]), q=6 (s[-9])
	FAR_PAIR(V10, 0, V19, V10, 1, V18) // q=5 (s[-8]),  q=4 (s[-7])
	FAR_PAIR(V10, 2, V17, V10, 3, V16) // q=3 (s[-6]),  q=2 (s[-5])
	FAR_PAIR(V11, 0, V15, V11, 1, V14) // q=1 (s[-4]),  q=0 (s[-3])
	VADD V6.S4, V0.S4, V0.S4

	// Guard: |far| <= 1<<26 and |res| <= 1<<30.
	VLD1  (R1), [V5.S4]
	VADD  V29.S4, V0.S4, V1.S4
	VADD  V30.S4, V5.S4, V2.S4
	VUSHR $4, V2.S4, V2.S4
	VORR  V2.B16, V1.B16, V1.B16
	VAND  V31.B16, V1.B16, V1.B16
	VMOV  V1.D[0], R8
	VMOV  V1.D[1], R9
	ORR   R9, R8, R8
	CBNZ  R8, synthdone

	// base = res + (far << 4), extracted to sign-extended R20..R23.
	VSHL $4, V0.S4, V0.S4
	VADD V5.S4, V0.S4, V0.S4
	VMOV V0.S[0], R20
	SXTW R20, R20
	VMOV V0.S[1], R21
	SXTW R21, R21
	VMOV V0.S[2], R22
	SXTW R22, R22
	VMOV V0.S[3], R23
	SXTW R23, R23

	// Fold known s[-2] (R10) and s[-1] (R11) terms into base0..3 so the
	// dependent y0 -> y1 -> y2 -> y3 chain waits only on a[0] at each step.
	// Output 0: y0 = base0 + 16*((s[-2]*a1)>>16 + (s[-1]*a0)>>16)
	MUL  R13, R10, R8
	ASR  $16, R8, R8
	MUL  R12, R11, R9
	ASR  $16, R9, R9
	ADD  R9, R8, R8
	ADD  R8<<4, R20, R6 // y0

	// Precompute s[-2], s[-1] terms for y1, y2, y3 in parallel with y0 check.
	MUL  R14, R10, R8
	ASR  $16, R8, R8
	MUL  R13, R11, R9
	ASR  $16, R9, R9
	ADD  R9, R8, R8
	ADD  R8<<4, R21, R21 // base1 + 16*(s[-2]*a2 + s[-1]*a1)

	MUL  R15, R10, R8
	ASR  $16, R8, R8
	MUL  R14, R11, R9
	ASR  $16, R9, R9
	ADD  R9, R8, R8
	ADD  R8<<4, R22, R22 // base2 + 16*(s[-2]*a3 + s[-1]*a2)

	MUL  R16, R10, R8
	ASR  $16, R8, R8
	MUL  R15, R11, R9
	ASR  $16, R9, R9
	ADD  R9, R8, R8
	ADD  R8<<4, R23, R23 // base3 + 16*(s[-2]*a4 + s[-1]*a3)

	// Check y0.
	ADD  R25, R6, R8
	TST  R26, R8
	BNE  synthdone

	// Output 1: y1 = base1' + 16*((y0*a0)>>16)
	MUL  R12, R6, R8
	MUL  R13, R6, R9   // y0*a1 for y2 (off critical path)
	MUL  R14, R6, R17  // y0*a2 for y3 (off critical path)
	ASR  $16, R8, R8
	ADD  R8<<4, R21, R7 // y1
	ASR  $16, R9, R9
	ADD  R9<<4, R22, R22
	ASR  $16, R17, R17
	ADD  R17<<4, R23, R23
	ADD  R25, R7, R8
	TST  R26, R8
	BNE  synthdone

	// Output 2: y2 = base2' + 16*((y1*a0)>>16)
	MUL  R12, R7, R8
	MUL  R13, R7, R9    // y1*a1 for y3 (off critical path)
	ASR  $16, R8, R8
	ADD  R8<<4, R22, R19 // y2
	ASR  $16, R9, R9
	ADD  R9<<4, R23, R23
	ADD  R25, R19, R8
	TST  R26, R8
	BNE  synthdone

	// Output 3: y3 = base3' + 16*((y2*a0)>>16)
	MUL  R12, R19, R8
	ASR  $16, R8, R8
	ADD  R8<<4, R23, R24 // y3
	ADD  R25, R24, R8
	TST  R26, R8
	BNE  synthdone

	// Shift history registers V8..V11 and store [y0,y1,y2,y3] in one 128-bit write.
	VMOV   V9.B16, V8.B16
	VMOV   V10.B16, V9.B16
	VMOV   V11.B16, V10.B16
	MOVWU  R6, R8
	BFI    $32, R7, $32, R8
	MOVWU  R19, R9
	BFI    $32, R24, $32, R9
	VMOV   R8, V11.D[0]
	VMOV   R9, V11.D[1]
	VST1.P [V11.S4], 16(R0)

	ADD  $16, R1
	MOVD R19, R10 // next s[-2] = y2
	MOVD R24, R11 // next s[-1] = y3
	ADD  $1, R5
	CMP  R4, R5
	BLT  synthblock

synthdone:
	MOVD R5, ret+40(FP)
	RET
