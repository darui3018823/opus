//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// Coefficients of the three all-pass sections: [even, odd] in V.S2.
DATA up2HQCoefs2NEON<>+0(SB)/4, $1746
DATA up2HQCoefs2NEON<>+4(SB)/4, $6854
DATA up2HQCoefs2NEON<>+8(SB)/4, $14986
DATA up2HQCoefs2NEON<>+12(SB)/4, $25769
DATA up2HQCoefs2NEON<>+16(SB)/4, $39083
DATA up2HQCoefs2NEON<>+20(SB)/4, $55542
GLOBL up2HQCoefs2NEON<>(SB), RODATA|NOPTR, $24

// func up2HQASM(dst, in *int16, n int, s *[6]int32)
// Runs the even and odd 3-section all-pass chains in 64-bit integer registers:
// each section's recurrence SUB -> MUL -> ASR $16 -> ADD is 5 cycles on
// Neoverse V2, about half the latency of the 2-lane NEON VSMULL/VSHRN chain,
// with no GP<->SIMD transfers and all six coefficients held in registers.
TEXT ·up2HQASM(SB), NOSPLIT, $0-32
	MOVD dst+0(FP), R0
	MOVD in+8(FP), R1
	MOVD n+16(FP), R2
	MOVD s+24(FP), R3

	// Load states sign-extended to int64.
	MOVW 0(R3), R4
	MOVW 4(R3), R5
	MOVW 8(R3), R6
	MOVW 12(R3), R7
	MOVW 16(R3), R8
	MOVW 20(R3), R9

	// All-pass coefficients.
	MOVD $1746, R10
	MOVD $14986, R11
	MOVD $39083, R12
	MOVD $6854, R13
	MOVD $25769, R14
	MOVD $55542, R15

	// Saturation bounds for sat16.
	MOVD $32767, R16
	MOVD $-32768, R17

loop:
	MOVH.P 2(R1), R19
	LSL    $10, R19, R19

	// Even chain: s0(R4), s1(R5), s2(R6).
	SUB    R4, R19, R20
	MUL    R10, R20, R20
	ASR    $16, R20, R20
	ADD    R20, R4, R21
	ADD    R20, R19, R4

	SUB    R5, R21, R20
	MUL    R11, R20, R20
	ASR    $16, R20, R20
	ADD    R20, R5, R22
	ADD    R20, R21, R5

	SUB    R6, R22, R20
	MUL    R12, R20, R20
	ASR    $16, R20, R20
	ADD    R20, R6, R23
	ADD    R20, R22, R6

	// Odd chain: s3(R7), s4(R8), s5(R9).
	SUB    R7, R19, R20
	MUL    R13, R20, R20
	ASR    $16, R20, R20
	ADD    R20, R7, R21
	ADD    R20, R19, R7

	SUB    R8, R21, R20
	MUL    R14, R20, R20
	ASR    $16, R20, R20
	ADD    R20, R8, R22
	ADD    R20, R21, R8

	SUB    R9, R22, R20
	MUL    R15, R20, R20
	ASR    $16, R20, R20
	ADD    R20, R9, R24
	ADD    R20, R22, R9

	// Round and saturate both outputs (off the recurrence critical path).
	ADD    $512, R23, R23
	ASR    $10, R23, R23
	CMP    R16, R23
	CSEL   GT, R16, R23, R23
	CMP    R17, R23
	CSEL   LT, R17, R23, R23

	ADD    $512, R24, R24
	ASR    $10, R24, R24
	CMP    R16, R24
	CSEL   GT, R16, R24, R24
	CMP    R17, R24
	CSEL   LT, R17, R24, R24

	BFI    $16, R24, $16, R23
	MOVW.P R23, 4(R0)

	SUBS   $1, R2
	BNE    loop

	MOVW R4, 0(R3)
	MOVW R5, 4(R3)
	MOVW R6, 8(R3)
	MOVW R7, 12(R3)
	MOVW R8, 16(R3)
	MOVW R9, 20(R3)
	RET

// SAMPLE2 upsamples lane k of V20 (ch0) and V21 (ch1) into out0.S2 and out1.S2.
// Running the two channels in separate V.S2 chains avoids VSHRN2's serial
// read-modify-write hazard and keeps all 4 ASIMD pipes fed with zero GP<->SIMD
// traffic.
#define SAMPLE2(k, out0, out1) \
	VDUP   V20.S[k], V6.S2       \
	VDUP   V21.S[k], V7.S2       \
	VSUB   V0.S2, V6.S2, V8.S2   \
	VSUB   V3.S2, V7.S2, V9.S2   \
	VSMULL V28.S2, V8.S2, V10.D2 \
	VSMULL V28.S2, V9.S2, V11.D2 \
	VSHRN  $16, V10.D2, V8.S2    \
	VSHRN  $16, V11.D2, V9.S2    \
	VADD   V8.S2, V0.S2, V12.S2  \
	VADD   V9.S2, V3.S2, V13.S2  \
	VADD   V8.S2, V6.S2, V0.S2   \
	VADD   V9.S2, V7.S2, V3.S2   \
	VSUB   V1.S2, V12.S2, V8.S2  \
	VSUB   V4.S2, V13.S2, V9.S2  \
	VSMULL V29.S2, V8.S2, V10.D2 \
	VSMULL V29.S2, V9.S2, V11.D2 \
	VSHRN  $16, V10.D2, V8.S2    \
	VSHRN  $16, V11.D2, V9.S2    \
	VADD   V8.S2, V1.S2, V6.S2   \
	VADD   V9.S2, V4.S2, V7.S2   \
	VADD   V8.S2, V12.S2, V1.S2  \
	VADD   V9.S2, V13.S2, V4.S2  \
	VSUB   V2.S2, V6.S2, V8.S2   \
	VSUB   V5.S2, V7.S2, V9.S2   \
	VSMULL V30.S2, V8.S2, V10.D2 \
	VSMULL V30.S2, V9.S2, V11.D2 \
	VSHRN  $16, V10.D2, V8.S2    \
	VSHRN  $16, V11.D2, V9.S2    \
	VADD   V8.S2, V2.S2, out0.S2 \
	VADD   V9.S2, V5.S2, out1.S2 \
	VADD   V8.S2, V6.S2, V2.S2   \
	VADD   V9.S2, V7.S2, V5.S2

// func up2HQ2NEON(dst0, dst1, in0, in1 *int16, n int, s0, s1 *[6]int32)
// Processes 4 input samples per iteration on two stereo channels in parallel.
TEXT ·up2HQ2NEON(SB), NOSPLIT, $0-56
	MOVD dst0+0(FP), R0
	MOVD dst1+8(FP), R1
	MOVD in0+16(FP), R2
	MOVD in1+24(FP), R3
	MOVD n+32(FP), R4
	MOVD s0+40(FP), R5
	MOVD s1+48(FP), R6

	MOVD $up2HQCoefs2NEON<>(SB), R7
	VLD1 (R7), [V28.S2, V29.S2, V30.S2]

	// Load ch0 state: V0=[s0[0],s0[3]], V1=[s0[1],s0[4]], V2=[s0[2],s0[5]].
	MOVW 0(R5), R8
	MOVW 12(R5), R9
	VMOV R8, V0.S[0]
	VMOV R9, V0.S[1]
	MOVW 4(R5), R8
	MOVW 16(R5), R9
	VMOV R8, V1.S[0]
	VMOV R9, V1.S[1]
	MOVW 8(R5), R8
	MOVW 20(R5), R9
	VMOV R8, V2.S[0]
	VMOV R9, V2.S[1]

	// Load ch1 state: V3=[s1[0],s1[3]], V4=[s1[1],s1[4]], V5=[s1[2],s1[5]].
	MOVW 0(R6), R8
	MOVW 12(R6), R9
	VMOV R8, V3.S[0]
	VMOV R9, V3.S[1]
	MOVW 4(R6), R8
	MOVW 16(R6), R9
	VMOV R8, V4.S[0]
	VMOV R9, V4.S[1]
	MOVW 8(R6), R8
	MOVW 20(R6), R9
	VMOV R8, V5.S[0]
	VMOV R9, V5.S[1]

loop2:
	VLD1.P 8(R2), [V20.H4]
	VLD1.P 8(R3), [V21.H4]
	VSXTL  V20.H4, V20.S4
	VSXTL  V21.H4, V21.S4
	VSHL   $10, V20.S4, V20.S4
	VSHL   $10, V21.S4, V21.S4

	SAMPLE2(0, V14, V22)
	SAMPLE2(1, V15, V23)
	SAMPLE2(2, V16, V24)
	SAMPLE2(3, V17, V25)

	VZIP1   V15.D2, V14.D2, V14.D2
	VZIP1   V17.D2, V16.D2, V16.D2
	VZIP1   V23.D2, V22.D2, V22.D2
	VZIP1   V25.D2, V24.D2, V24.D2

	VSRSHR  $10, V14.S4, V14.S4
	VSRSHR  $10, V16.S4, V16.S4
	VSRSHR  $10, V22.S4, V22.S4
	VSRSHR  $10, V24.S4, V24.S4

	VSQXTN  V14.S4, V14.H4
	VSQXTN2 V16.S4, V14.H8
	VSQXTN  V22.S4, V22.H4
	VSQXTN2 V24.S4, V22.H8

	VST1.P  [V14.H8], 16(R0)
	VST1.P  [V22.H8], 16(R1)

	SUBS $4, R4
	BNE  loop2

	VMOV V0.S[0], R8
	VMOV V0.S[1], R9
	MOVW R8, 0(R5)
	MOVW R9, 12(R5)
	VMOV V1.S[0], R8
	VMOV V1.S[1], R9
	MOVW R8, 4(R5)
	MOVW R9, 16(R5)
	VMOV V2.S[0], R8
	VMOV V2.S[1], R9
	MOVW R8, 8(R5)
	MOVW R9, 20(R5)

	VMOV V3.S[0], R8
	VMOV V3.S[1], R9
	MOVW R8, 0(R6)
	MOVW R9, 12(R6)
	VMOV V4.S[0], R8
	VMOV V4.S[1], R9
	MOVW R8, 4(R6)
	MOVW R9, 16(R6)
	VMOV V5.S[0], R8
	VMOV V5.S[1], R9
	MOVW R8, 8(R6)
	MOVW R9, 20(R6)
	RET
