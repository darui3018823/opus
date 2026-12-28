//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// Periodic 8-tap FIR interpolation for upsampling to 48 kHz:
//   8  -> 48 kHz: period 3, step 1 (24 outputs per iteration)
//   16 -> 48 kHz: period 3, step 2 (24 outputs per iteration)
//   12 -> 48 kHz: period 2, step 1 (16 outputs per iteration)
//
// Each phase computes 8 consecutive outputs in parallel across two int32
// accumulator pairs (even taps k=0,2,4,6 and odd taps k=1,3,5,7) to halve
// the VSMLAL dependency chain, rounds with VSRSHR $15, saturates with
// VSQXTN/VSQXTN2, and interleaves the phases directly with VST3/VST2.
// Loads stay strictly within the 15 (step 1) or 22 (step 2) int16 samples
// required by each 8-output batch, reading nothing past the end of buf.

// STREAM_STEP1 computes 8 outputs of one phase from ptr[0..14] with taps in
// tapRow.H8 into out.H8. Clobbers V0-V7, V10-V11, R12.
#define STREAM_STEP1(ptr, tapRow, out) \
	ADD     $14, ptr, R12                \
	VLD1    (ptr), [V0.H8]               \
	VLD1    (R12), [V1.H8]               \
	VEXT    $2, V1.B16, V1.B16, V2.B16   \
	VDUP    tapRow.H[0], V10.H8          \
	VSMULL  V10.H4, V0.H4, V4.S4         \
	VSMULL2 V10.H8, V0.H8, V5.S4         \
	VEXT    $2, V2.B16, V0.B16, V3.B16   \
	VDUP    tapRow.H[1], V11.H8          \
	VSMULL  V11.H4, V3.H4, V6.S4         \
	VSMULL2 V11.H8, V3.H8, V7.S4         \
	VEXT    $4, V2.B16, V0.B16, V3.B16   \
	VDUP    tapRow.H[2], V10.H8          \
	VSMLAL  V10.H4, V3.H4, V4.S4         \
	VSMLAL2 V10.H8, V3.H8, V5.S4         \
	VEXT    $6, V2.B16, V0.B16, V3.B16   \
	VDUP    tapRow.H[3], V11.H8          \
	VSMLAL  V11.H4, V3.H4, V6.S4         \
	VSMLAL2 V11.H8, V3.H8, V7.S4         \
	VEXT    $8, V2.B16, V0.B16, V3.B16   \
	VDUP    tapRow.H[4], V10.H8          \
	VSMLAL  V10.H4, V3.H4, V4.S4         \
	VSMLAL2 V10.H8, V3.H8, V5.S4         \
	VEXT    $10, V2.B16, V0.B16, V3.B16  \
	VDUP    tapRow.H[5], V11.H8          \
	VSMLAL  V11.H4, V3.H4, V6.S4         \
	VSMLAL2 V11.H8, V3.H8, V7.S4         \
	VEXT    $12, V2.B16, V0.B16, V3.B16  \
	VDUP    tapRow.H[6], V10.H8          \
	VSMLAL  V10.H4, V3.H4, V4.S4         \
	VSMLAL2 V10.H8, V3.H8, V5.S4         \
	VDUP    tapRow.H[7], V11.H8          \
	VSMLAL  V11.H4, V1.H4, V6.S4         \
	VSMLAL2 V11.H8, V1.H8, V7.S4         \
	VADD    V6.S4, V4.S4, V4.S4          \
	VADD    V7.S4, V5.S4, V5.S4          \
	VSRSHR  $15, V4.S4, V4.S4            \
	VSRSHR  $15, V5.S4, V5.S4            \
	VSQXTN  V4.S4, out.H4                \
	VSQXTN2 V5.S4, out.H8

// STREAM_STEP2 computes 8 outputs of one phase from ptr[0..21] (stride 2
// between outputs) with taps in tapRow.H8 into out.H8. Clobbers V0-V7,
// V10-V11, R12.
#define STREAM_STEP2(ptr, tapRow, out) \
	ADD     $28, ptr, R12                \
	VLD2    (ptr), [V0.H8, V1.H8]        \
	VLD2    (R12), [V2.H4, V3.H4]        \
	VEXT    $2, V2.B8, V2.B8, V2.B8      \
	VEXT    $2, V3.B8, V3.B8, V3.B8      \
	VDUP    tapRow.H[0], V10.H8          \
	VSMULL  V10.H4, V0.H4, V4.S4         \
	VSMULL2 V10.H8, V0.H8, V5.S4         \
	VDUP    tapRow.H[1], V11.H8          \
	VSMULL  V11.H4, V1.H4, V6.S4         \
	VSMULL2 V11.H8, V1.H8, V7.S4         \
	VEXT    $2, V2.B16, V0.B16, V10.B16  \
	VDUP    tapRow.H[2], V11.H8          \
	VSMLAL  V11.H4, V10.H4, V4.S4        \
	VSMLAL2 V11.H8, V10.H8, V5.S4        \
	VEXT    $2, V3.B16, V1.B16, V10.B16  \
	VDUP    tapRow.H[3], V11.H8          \
	VSMLAL  V11.H4, V10.H4, V6.S4        \
	VSMLAL2 V11.H8, V10.H8, V7.S4        \
	VEXT    $4, V2.B16, V0.B16, V10.B16  \
	VDUP    tapRow.H[4], V11.H8          \
	VSMLAL  V11.H4, V10.H4, V4.S4        \
	VSMLAL2 V11.H8, V10.H8, V5.S4        \
	VEXT    $4, V3.B16, V1.B16, V10.B16  \
	VDUP    tapRow.H[5], V11.H8          \
	VSMLAL  V11.H4, V10.H4, V6.S4        \
	VSMLAL2 V11.H8, V10.H8, V7.S4        \
	VEXT    $6, V2.B16, V0.B16, V10.B16  \
	VDUP    tapRow.H[6], V11.H8          \
	VSMLAL  V11.H4, V10.H4, V4.S4        \
	VSMLAL2 V11.H8, V10.H8, V5.S4        \
	VEXT    $6, V3.B16, V1.B16, V10.B16  \
	VDUP    tapRow.H[7], V11.H8          \
	VSMLAL  V11.H4, V10.H4, V6.S4        \
	VSMLAL2 V11.H8, V10.H8, V7.S4        \
	VADD    V6.S4, V4.S4, V4.S4          \
	VADD    V7.S4, V5.S4, V5.S4          \
	VSRSHR  $15, V4.S4, V4.S4            \
	VSRSHR  $15, V5.S4, V5.S4            \
	VSQXTN  V4.S4, out.H4                \
	VSQXTN2 V5.S4, out.H8

// func fir8Periodic3Step1NEON(dst *int16, buf, taps *[3]*int16, n int)
TEXT ·fir8Periodic3Step1NEON(SB), NOSPLIT, $0-32
	MOVD dst+0(FP), R0
	MOVD buf+8(FP), R1
	MOVD taps+16(FP), R2
	MOVD n+24(FP), R3

	MOVD 0(R2), R4
	VLD1 (R4), [V29.H8]
	MOVD 8(R2), R4
	VLD1 (R4), [V30.H8]
	MOVD 16(R2), R4
	VLD1 (R4), [V31.H8]

	MOVD 0(R1), R9
	MOVD 8(R1), R10
	MOVD 16(R1), R11

loop3step1:
	STREAM_STEP1(R9, V29, V20)
	STREAM_STEP1(R10, V30, V21)
	STREAM_STEP1(R11, V31, V22)
	VST3.P [V20.H8, V21.H8, V22.H8], 48(R0)
	ADD    $16, R9
	ADD    $16, R10
	ADD    $16, R11
	SUBS   $24, R3
	BNE    loop3step1
	RET

// func fir8Periodic3Step2NEON(dst *int16, buf, taps *[3]*int16, n int)
TEXT ·fir8Periodic3Step2NEON(SB), NOSPLIT, $0-32
	MOVD dst+0(FP), R0
	MOVD buf+8(FP), R1
	MOVD taps+16(FP), R2
	MOVD n+24(FP), R3

	MOVD 0(R2), R4
	VLD1 (R4), [V29.H8]
	MOVD 8(R2), R4
	VLD1 (R4), [V30.H8]
	MOVD 16(R2), R4
	VLD1 (R4), [V31.H8]

	MOVD 0(R1), R9
	MOVD 8(R1), R10
	MOVD 16(R1), R11

loop3step2:
	STREAM_STEP2(R9, V29, V20)
	STREAM_STEP2(R10, V30, V21)
	STREAM_STEP2(R11, V31, V22)
	VST3.P [V20.H8, V21.H8, V22.H8], 48(R0)
	ADD    $32, R9
	ADD    $32, R10
	ADD    $32, R11
	SUBS   $24, R3
	BNE    loop3step2
	RET

// func fir8Periodic2Step1NEON(dst *int16, buf, taps *[3]*int16, n int)
TEXT ·fir8Periodic2Step1NEON(SB), NOSPLIT, $0-32
	MOVD dst+0(FP), R0
	MOVD buf+8(FP), R1
	MOVD taps+16(FP), R2
	MOVD n+24(FP), R3

	MOVD 0(R2), R4
	VLD1 (R4), [V29.H8]
	MOVD 8(R2), R4
	VLD1 (R4), [V30.H8]

	MOVD 0(R1), R9
	MOVD 8(R1), R10

loop2step1:
	STREAM_STEP1(R9, V29, V20)
	STREAM_STEP1(R10, V30, V21)
	VST2.P [V20.H8, V21.H8], 32(R0)
	ADD    $16, R9
	ADD    $16, R10
	SUBS   $16, R3
	BNE    loop2step1
	RET
