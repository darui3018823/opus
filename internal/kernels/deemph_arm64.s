//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// LOAD2_CH loads 2 consecutive float32 samples from each of the 4 segments
// (base0, base+segBytes, base+2*segBytes, base+3*segBytes) into t0 (step 0)
// and t1 (step 1).
#define LOAD2_CH(p0, p1, p2, p3, t0, t1) \
	MOVD   (p0), R14             \
	MOVD   (p1), R15             \
	VMOV   R14, V0.D[0]          \
	VMOV   R15, V0.D[1]          \
	MOVD   (p2), R14             \
	MOVD   (p3), R15             \
	VMOV   R14, V1.D[0]          \
	VMOV   R15, V1.D[1]          \
	VUZP1  V1.S4, V0.S4, t0.S4   \
	VUZP2  V1.S4, V0.S4, t1.S4

#define STEP_CH(y, st) \
	VFADD V21.S4, y.S4, y.S4   \
	VFADD st.S4, y.S4, y.S4    \
	VFMUL V20.S4, y.S4, st.S4

#define STEP_CH_ACCUM(y, st) \
	VFADD st.S4, y.S4, y.S4    \
	VFADD V21.S4, y.S4, y.S4   \
	VFMUL V20.S4, y.S4, st.S4

// STORE2_ALL scales and interleaves ch0 (V4=t0, V5=t1) and ch1 (V6=t0, V7=t1)
// across all 4 segments into out0..out3 (16 bytes each).
#define STORE2_ALL \
	VFMUL  V22.S4, V4.S4, V4.S4 \
	VFMUL  V22.S4, V5.S4, V5.S4 \
	VFMUL  V22.S4, V6.S4, V6.S4 \
	VFMUL  V22.S4, V7.S4, V7.S4 \
	VZIP1  V6.S4, V4.S4, V0.S4  \
	VZIP2  V6.S4, V4.S4, V1.S4  \
	VZIP1  V7.S4, V5.S4, V2.S4  \
	VZIP2  V7.S4, V5.S4, V3.S4  \
	VZIP1  V2.D2, V0.D2, V8.D2  \
	VZIP2  V2.D2, V0.D2, V9.D2  \
	VZIP1  V3.D2, V1.D2, V10.D2 \
	VZIP2  V3.D2, V1.D2, V11.D2 \
	VST1.P [V8.S4], 16(R0)      \
	VST1.P [V9.S4], 16(R19)     \
	VST1.P [V10.S4], 16(R20)    \
	VST1.P [V11.S4], 16(R21)

// func deemphasis2NEON(out, x0, x1 *float32, seg, warm int, accum bool, start, end *[4][2]float32)
TEXT ·deemphasis2NEON(SB), NOSPLIT, $0-64
	MOVD  out+0(FP), R0
	MOVD  x0+8(FP), R1
	MOVD  x1+16(FP), R2
	MOVD  seg+24(FP), R3
	MOVD  warm+32(FP), R4
	MOVBU accum+40(FP), R5
	MOVD  start+48(FP), R6
	MOVD  end+56(FP), R7

	MOVW $0x3f599a00, R8 // 27853/32768
	VDUP R8, V20.S4
	MOVW $0x0da24260, R8 // 1e-30
	VDUP R8, V21.S4
	MOVW $0x38000000, R8 // 1/32768
	VDUP R8, V22.S4

	// Load [4][2]float32 deinterleaved: V12 = ch0[seg0..3], V13 = ch1[seg0..3].
	VLD2 (R6), [V12.S4, V13.S4]
	// Save seg0 initial state for restoration after warm-up.
	VMOV V12.S[0], R22
	VMOV V13.S[0], R23

	// Segment pointers for x0 (R8..R11) and x1 (R12,R13,R16,R17), backed up by warm*4 bytes.
	LSL  $2, R3, R24  // segBytes = seg * 4
	LSL  $2, R4, R25  // warmBytes = warm * 4
	SUB  R25, R1, R8  // x0_0 - warm
	ADD  R24, R8, R9  // x0_1 - warm
	ADD  R24, R9, R10 // x0_2 - warm
	ADD  R24, R10, R11 // x0_3 - warm

	SUB  R25, R2, R12 // x1_0 - warm
	ADD  R24, R12, R13
	ADD  R24, R13, R16
	ADD  R24, R16, R17

	// Output segment pointers: R0, R19, R20, R21 (stride = seg * 8 bytes).
	LSL  $3, R3, R26
	ADD  R26, R0, R19
	ADD  R26, R19, R20
	ADD  R26, R20, R21

	LSR  $1, R4, R4 // warm / 2
	LSR  $1, R3, R3 // seg / 2
	CBNZ R5, warmaccum

warmloop:
	// Lane 0 has no warm-up and reads lane 1's warm-up input safely.
	LOAD2_CH(R9, R9, R10, R11, V4, V5)
	LOAD2_CH(R13, R13, R16, R17, V6, V7)
	STEP_CH(V4, V12)
	STEP_CH(V6, V13)
	STEP_CH(V5, V12)
	STEP_CH(V7, V13)
	ADD  $8, R8
	ADD  $8, R9
	ADD  $8, R10
	ADD  $8, R11
	ADD  $8, R12
	ADD  $8, R13
	ADD  $8, R16
	ADD  $8, R17
	SUBS $1, R4
	BNE  warmloop

	// Restore segment 0 initial state and record start states.
	VMOV R22, V12.S[0]
	VMOV R23, V13.S[0]
	VST2 [V12.S4, V13.S4], (R6)

mainloop:
	LOAD2_CH(R8, R9, R10, R11, V4, V5)
	LOAD2_CH(R12, R13, R16, R17, V6, V7)
	STEP_CH(V4, V12)
	STEP_CH(V6, V13)
	STEP_CH(V5, V12)
	STEP_CH(V7, V13)
	STORE2_ALL
	ADD  $8, R8
	ADD  $8, R9
	ADD  $8, R10
	ADD  $8, R11
	ADD  $8, R12
	ADD  $8, R13
	ADD  $8, R16
	ADD  $8, R17
	SUBS $1, R3
	BNE  mainloop
	B    done

warmaccum:
	LOAD2_CH(R9, R9, R10, R11, V4, V5)
	LOAD2_CH(R13, R13, R16, R17, V6, V7)
	STEP_CH_ACCUM(V4, V12)
	STEP_CH_ACCUM(V6, V13)
	STEP_CH_ACCUM(V5, V12)
	STEP_CH_ACCUM(V7, V13)
	ADD  $8, R8
	ADD  $8, R9
	ADD  $8, R10
	ADD  $8, R11
	ADD  $8, R12
	ADD  $8, R13
	ADD  $8, R16
	ADD  $8, R17
	SUBS $1, R4
	BNE  warmaccum

	VMOV R22, V12.S[0]
	VMOV R23, V13.S[0]
	VST2 [V12.S4, V13.S4], (R6)

mainaccum:
	LOAD2_CH(R8, R9, R10, R11, V4, V5)
	LOAD2_CH(R12, R13, R16, R17, V6, V7)
	STEP_CH_ACCUM(V4, V12)
	STEP_CH_ACCUM(V6, V13)
	STEP_CH_ACCUM(V5, V12)
	STEP_CH_ACCUM(V7, V13)
	STORE2_ALL
	ADD  $8, R8
	ADD  $8, R9
	ADD  $8, R10
	ADD  $8, R11
	ADD  $8, R12
	ADD  $8, R13
	ADD  $8, R16
	ADD  $8, R17
	SUBS $1, R3
	BNE  mainaccum

done:
	VST2 [V12.S4, V13.S4], (R7)
	RET
