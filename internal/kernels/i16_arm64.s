//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// STORE8 widens the eight int16 lanes of x to float32/32768.
#define STORE8(x, ptr) \
	VSXTL   x.H4, V16.S4         \
	VSXTL2  x.H8, V17.S4         \
	VSCVTF  V16.S4, V16.S4       \
	VSCVTF  V17.S4, V17.S4       \
	VFMUL   V31.S4, V16.S4, V16.S4 \
	VFMUL   V31.S4, V17.S4, V17.S4 \
	VST1.P  [V16.S4, V17.S4], 32(ptr)

// func i16ToF32NEON(dst *float32, src *int16, blocks int)
TEXT ·i16ToF32NEON(SB), NOSPLIT, $0-24
	MOVD dst+0(FP), R0
	MOVD src+8(FP), R1
	MOVD blocks+16(FP), R2
	MOVW $0x38000000, R3 // 1/32768
	VDUP R3, V31.S4

widenloop:
	VLD1.P 16(R1), [V0.H8]
	STORE8(V0, R0)
	SUBS   $1, R2
	BNE    widenloop
	RET

// func interleaveI16NEON(dst *float32, l, r *int16, blocks int)
TEXT ·interleaveI16NEON(SB), NOSPLIT, $0-32
	MOVD dst+0(FP), R0
	MOVD l+8(FP), R1
	MOVD r+16(FP), R2
	MOVD blocks+24(FP), R4
	MOVW $0x38000000, R3 // 1/32768
	VDUP R3, V31.S4

interloop:
	VLD1.P 16(R1), [V0.H8]
	VLD1.P 16(R2), [V1.H8]
	VZIP1  V1.H8, V0.H8, V2.H8
	VZIP2  V1.H8, V0.H8, V3.H8
	STORE8(V2, R0)
	STORE8(V3, R0)
	SUBS   $1, R4
	BNE    interloop
	RET

// func withinUnitNEON(x *float32, blocks int) bool
// A lane passes when 1 >= x and x >= -1; the compares are false for NaN.
TEXT ·withinUnitNEON(SB), NOSPLIT, $0-17
	MOVD x+0(FP), R0
	MOVD blocks+8(FP), R1
	MOVW $0x3f800000, R3
	VDUP R3, V30.S4
	MOVW $0xbf800000, R3
	VDUP R3, V31.S4

unitloop:
	VLD1.P 64(R0), [V0.S4, V1.S4, V2.S4, V3.S4]
	VFCMGE V0.S4, V30.S4, V4.S4
	VFCMGE V31.S4, V0.S4, V0.S4
	VFCMGE V1.S4, V30.S4, V5.S4
	VFCMGE V31.S4, V1.S4, V1.S4
	VFCMGE V2.S4, V30.S4, V6.S4
	VFCMGE V31.S4, V2.S4, V2.S4
	VFCMGE V3.S4, V30.S4, V7.S4
	VFCMGE V31.S4, V3.S4, V3.S4
	VAND   V4.B16, V0.B16, V0.B16
	VAND   V5.B16, V1.B16, V1.B16
	VAND   V6.B16, V2.B16, V2.B16
	VAND   V7.B16, V3.B16, V3.B16
	VAND   V1.B16, V0.B16, V0.B16
	VAND   V3.B16, V2.B16, V2.B16
	VAND   V2.B16, V0.B16, V0.B16
	VMOV   V0.D[0], R4
	VMOV   V0.D[1], R5
	AND    R5, R4, R4
	CMN    $1, R4
	BNE    unitfail
	SUBS   $1, R1
	BNE    unitloop
	MOVD   $1, R4
	MOVB   R4, ret+16(FP)
	RET

unitfail:
	MOVB ZR, ret+16(FP)
	RET

// func interleavePCM16NEON(dst, l, r *int16, blocks int)
TEXT ·interleavePCM16NEON(SB), NOSPLIT, $0-32
	MOVD dst+0(FP), R0
	MOVD l+8(FP), R1
	MOVD r+16(FP), R2
	MOVD blocks+24(FP), R4

pcmloop:
	VLD1.P 16(R1), [V0.H8]
	VLD1.P 16(R2), [V1.H8]
	VST2.P [V0.H8, V1.H8], 32(R0)
	SUBS   $1, R4
	BNE    pcmloop
	RET
