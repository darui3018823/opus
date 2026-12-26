//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// FAR_NEON adds smulwb(s[i-3-q], taps[2+q..5+q]) into V0.S4.
// taps[j] is at 8+4*j(RSP).
#define FAR_NEON(sOff, tapOff) \
	MOVW    sOff(R0), R8       \
	VDUP    R8, V1.S4          \
	ADD     $tapOff, RSP, R9   \
	VLD1    (R9), [V2.S4]      \
	VSMULL  V2.S2, V1.S2, V3.D2 \
	VSMULL2 V2.S4, V1.S4, V4.D2 \
	VSHRN   $16, V3.D2, V3.S2  \
	VSHRN2  $16, V4.D2, V3.S4  \
	VADD    V3.S4, V0.S4, V0.S4

// func lpcSynthNEON(s, res *int32, a *[16]int16, order, blocks int) int
TEXT ·lpcSynthNEON(SB), NOSPLIT, $88-48
	MOVD s+0(FP), R0
	MOVD res+8(FP), R1
	MOVD a+16(FP), R2
	MOVD order+24(FP), R3
	MOVD blocks+32(FP), R4

	// Widen a[0..15] into int32 at 8(RSP)..68(RSP) and zero 72(RSP)..84(RSP).
	// 0(RSP) holds the saved LR, which tracebacks read.
	VLD1   (R2), [V0.H8, V1.H8]
	VSXTL  V0.H4, V2.S4
	VSXTL2 V0.H8, V3.S4
	VSXTL  V1.H4, V4.S4
	VSXTL2 V1.H8, V5.S4
	VEOR   V6.B16, V6.B16, V6.B16
	MOVD   RSP, R8
	ADD    $8, R8
	VST1.P [V2.S4, V3.S4, V4.S4, V5.S4], 64(R8)
	VST1   [V6.S4], (R8)

	// Load scalar taps a[0..4] sign-extended to int64.
	MOVH 0(R2), R12 // a[0]
	MOVH 2(R2), R13 // a[1]
	MOVH 4(R2), R14 // a[2]
	MOVH 6(R2), R15 // a[3]
	MOVH 8(R2), R16 // a[4]

	// V7 = order >> 1 in all 4 lanes.
	LSR  $1, R3, R8
	VDUP R8, V7.S4

	// Overflow guard constants:
	// farBias = 0x04000000, resBias = 0x40000000, rangeMask = 0xF8000000.
	MOVW $0x04000000, R8
	VDUP R8, V20.S4
	MOVW $0x40000000, R8
	VDUP R8, V21.S4
	MOVW $0xF8000000, R8
	VDUP R8, V22.S4

	// History s[-2] and s[-1] sign-extended to int64.
	MOVW -8(R0), R10 // s[i-2]
	MOVW -4(R0), R11 // s[i-1]

	MOVD $0, R5 // blocks done
	MOVD $0x40000000, R25
	MOVD $-0x80000000, R26

synthblock:
	VMOV V7.B16, V0.B16
	CMP  $10, R3
	BLE  synthrows8
	FAR_NEON(-64, 68) // q=13: s[-16], taps[15..18]
	FAR_NEON(-60, 64) // q=12: s[-15], taps[14..17]
	FAR_NEON(-56, 60) // q=11: s[-14], taps[13..16]
	FAR_NEON(-52, 56) // q=10: s[-13], taps[12..15]
	FAR_NEON(-48, 52) // q=9:  s[-12], taps[11..14]
	FAR_NEON(-44, 48) // q=8:  s[-11], taps[10..13]

synthrows8:
	FAR_NEON(-40, 44) // q=7:  s[-10], taps[9..12]
	FAR_NEON(-36, 40) // q=6:  s[-9],  taps[8..11]
	FAR_NEON(-32, 36) // q=5:  s[-8],  taps[7..10]
	FAR_NEON(-28, 32) // q=4:  s[-7],  taps[6..9]
	FAR_NEON(-24, 28) // q=3:  s[-6],  taps[5..8]
	FAR_NEON(-20, 24) // q=2:  s[-5],  taps[4..7]
	FAR_NEON(-16, 20) // q=1:  s[-4],  taps[3..6]
	FAR_NEON(-12, 16) // q=0:  s[-3],  taps[2..5]

	// Guard: |far| <= 1<<26 and |res| <= 1<<30.
	VLD1  (R1), [V5.S4]
	VADD  V20.S4, V0.S4, V1.S4
	VADD  V21.S4, V5.S4, V2.S4
	VUSHR $4, V2.S4, V2.S4
	VORR  V2.B16, V1.B16, V1.B16
	VAND  V22.B16, V1.B16, V1.B16
	VMOV  V1.D[0], R8
	VMOV  V1.D[1], R9
	ORR   R9, R8, R8
	CBNZ  R8, synthdone

	// base = res + (far << 4)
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

	// Output 0: y0 = base0 + 16*((s[-2]*a1)>>16 + (s[-1]*a0)>>16)
	MUL  R13, R10, R8
	ASR  $16, R8, R8
	MUL  R12, R11, R9
	ASR  $16, R9, R9
	ADD  R9, R8, R8
	ADD  R8<<4, R20, R6 // y0
	ADD  R25, R6, R8
	TST  R26, R8
	BNE  synthdone

	// Output 1: y1 = base1 + 16*((s[-2]*a2)>>16 + (s[-1]*a1)>>16 + (y0*a0)>>16)
	MUL  R14, R10, R8
	ASR  $16, R8, R8
	MUL  R13, R11, R9
	ASR  $16, R9, R9
	ADD  R9, R8, R8
	MUL  R12, R6, R9
	ASR  $16, R9, R9
	ADD  R9, R8, R8
	ADD  R8<<4, R21, R7 // y1
	ADD  R25, R7, R8
	TST  R26, R8
	BNE  synthdone

	// Output 2: y2 = base2 + 16*((s[-2]*a3)>>16 + (s[-1]*a2)>>16 + (y0*a1)>>16 + (y1*a0)>>16)
	MUL  R15, R10, R8
	ASR  $16, R8, R8
	MUL  R14, R11, R9
	ASR  $16, R9, R9
	ADD  R9, R8, R8
	MUL  R13, R6, R9
	ASR  $16, R9, R9
	ADD  R9, R8, R8
	MUL  R12, R7, R9
	ASR  $16, R9, R9
	ADD  R9, R8, R8
	ADD  R8<<4, R22, R19 // y2
	ADD  R25, R19, R8
	TST  R26, R8
	BNE  synthdone

	// Output 3: y3 = base3 + 16*((s[-2]*a4)>>16 + (s[-1]*a3)>>16 + (y0*a2)>>16 + (y1*a1)>>16 + (y2*a0)>>16)
	MUL  R16, R10, R8
	ASR  $16, R8, R8
	MUL  R15, R11, R9
	ASR  $16, R9, R9
	ADD  R9, R8, R8
	MUL  R14, R6, R9
	ASR  $16, R9, R9
	ADD  R9, R8, R8
	MUL  R13, R7, R9
	ASR  $16, R9, R9
	ADD  R9, R8, R8
	MUL  R12, R19, R9
	ASR  $16, R9, R9
	ADD  R9, R8, R8
	ADD  R8<<4, R23, R24 // y3
	ADD  R25, R24, R8
	TST  R26, R8
	BNE  synthdone

	MOVW R6, 0(R0)
	MOVW R7, 4(R0)
	MOVW R19, 8(R0)
	MOVW R24, 12(R0)
	ADD  $16, R0
	ADD  $16, R1
	MOVD R19, R10 // next s[-2] = y2
	MOVD R24, R11 // next s[-1] = y3
	ADD  $1, R5
	CMP  R4, R5
	BLT  synthblock

synthdone:
	MOVD R5, ret+40(FP)
	RET
