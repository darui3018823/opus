//go:build arm64 && go1.27 && !purego

#include "textflag.h"

// func scaleQ16NEON(x *int32, gain int32, n int)
// Multiplies n int32s (positive multiple of 4) by gain in Q16: (x[i]*gain)>>16.
TEXT ·scaleQ16NEON(SB), NOSPLIT, $0-24
	MOVD x+0(FP), R0
	MOVW gain+8(FP), R1
	MOVD n+16(FP), R2
	VDUP R1, V10.S4

	CMP  $8, R2
	BLT  tail4

loop8:
	VLD1    (R0), [V0.S4, V1.S4]
	VSMULL  V10.S2, V0.S2, V2.D2
	VSMULL2 V10.S4, V0.S4, V3.D2
	VSMULL  V10.S2, V1.S2, V4.D2
	VSMULL2 V10.S4, V1.S4, V5.D2
	VSHRN   $16, V2.D2, V0.S2
	VSHRN2  $16, V3.D2, V0.S4
	VSHRN   $16, V4.D2, V1.S2
	VSHRN2  $16, V5.D2, V1.S4
	VST1.P  [V0.S4, V1.S4], 32(R0)
	SUB     $8, R2
	CMP     $8, R2
	BGE     loop8

tail4:
	CBZ     R2, done
	VLD1    (R0), [V0.S4]
	VSMULL  V10.S2, V0.S2, V2.D2
	VSMULL2 V10.S4, V0.S4, V3.D2
	VSHRN   $16, V2.D2, V0.S2
	VSHRN2  $16, V3.D2, V0.S4
	VST1    [V0.S4], (R0)

done:
	RET

// func scaleInt16Q16NEON(dst *int32, src *int16, gain int32, n int)
// Sets dst[i] = (int32(src[i])*gain)>>16 for n elements (positive multiple of 4).
TEXT ·scaleInt16Q16NEON(SB), NOSPLIT, $0-32
	MOVD dst+0(FP), R0
	MOVD src+8(FP), R1
	MOVW gain+16(FP), R2
	MOVD n+24(FP), R3
	VDUP R2, V10.S4

	CMP  $8, R3
	BLT  itail4

iloop8:
	VLD1.P  16(R1), [V6.H8]
	VSXTL   V6.H4, V0.S4
	VSXTL2  V6.H8, V1.S4
	VSMULL  V10.S2, V0.S2, V2.D2
	VSMULL2 V10.S4, V0.S4, V3.D2
	VSMULL  V10.S2, V1.S2, V4.D2
	VSMULL2 V10.S4, V1.S4, V5.D2
	VSHRN   $16, V2.D2, V0.S2
	VSHRN2  $16, V3.D2, V0.S4
	VSHRN   $16, V4.D2, V1.S2
	VSHRN2  $16, V5.D2, V1.S4
	VST1.P  [V0.S4, V1.S4], 32(R0)
	SUB     $8, R3
	CMP     $8, R3
	BGE     iloop8

itail4:
	CBZ     R3, idone
	VLD1    (R1), [V6.H4]
	VSXTL   V6.H4, V0.S4
	VSMULL  V10.S2, V0.S2, V2.D2
	VSMULL2 V10.S4, V0.S4, V3.D2
	VSHRN   $16, V2.D2, V0.S2
	VSHRN2  $16, V3.D2, V0.S4
	VST1    [V0.S4], (R0)

idone:
	RET
