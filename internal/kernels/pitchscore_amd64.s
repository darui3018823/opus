//go:build amd64 && !purego

#include "textflag.h"

DATA pitchScale<>+0(SB)/4, $0x2B8CBCCC // 1e-12
GLOBL pitchScale<>(SB), RODATA|NOPTR, $4
DATA pitchFloor<>+0(SB)/4, $0x3F7FBE77 // 0.999
GLOBL pitchFloor<>(SB), RODATA|NOPTR, $4

// func pitchScoresAVX(scores, peaks, xcorr, leaving, entering *float32, blocks int, energy, slack float32) float32
TEXT ·pitchScoresAVX(SB), NOSPLIT, $0-60
	MOVQ         scores+0(FP), DI
	MOVQ         peaks+8(FP), BX
	MOVQ         xcorr+16(FP), SI
	MOVQ         leaving+24(FP), R8
	MOVQ         entering+32(FP), R9
	MOVQ         blocks+40(FP), CX
	VBROADCASTSS energy+48(FP), Y10
	VBROADCASTSS slack+52(FP), Y11
	VBROADCASTSS pitchScale<>(SB), Y12
	VBROADCASTSS pitchFloor<>(SB), Y13
	VXORPS       Y14, Y14, Y14
	XORQ         AX, AX

loop:
	VMOVUPS (R9)(AX*1), Y0
	VMOVUPS (R8)(AX*1), Y1
	VMULPS  Y0, Y0, Y0
	VMULPS  Y1, Y1, Y1
	VSUBPS  Y1, Y0, Y0       // change of the energy after each lag

	// Y1 = running sums of Y0.
	VPERMILPS  $0x90, Y0, Y1
	VBLENDPS   $0x11, Y14, Y1, Y1
	VADDPS     Y1, Y0, Y1
	VSHUFPS    $0x40, Y1, Y14, Y2
	VADDPS     Y2, Y1, Y1
	VPERMILPS  $0xFF, Y1, Y2
	VPERM2F128 $0x08, Y2, Y2, Y2
	VADDPS     Y2, Y1, Y1

	// Denominators.
	VSUBPS     Y0, Y1, Y0
	VADDPS     Y0, Y10, Y0
	VSUBPS     Y11, Y0, Y0
	VMAXPS     Y13, Y0, Y0
	VPERMILPS  $0xFF, Y1, Y1
	VPERM2F128 $0x11, Y1, Y1, Y1
	VADDPS     Y1, Y10, Y10

	VMOVUPS (SI)(AX*1), Y3
	VMAXPS  Y14, Y3, Y3      // zero for a NaN
	VMULPS  Y12, Y3, Y3
	VMULPS  Y3, Y3, Y3
	VDIVPS  Y0, Y3, Y3
	VMOVUPS Y3, (DI)(AX*1)

	VEXTRACTF128 $1, Y3, X4
	VMAXPS       X4, X3, X3
	VPERMILPS    $0x4E, X3, X4
	VMAXPS       X4, X3, X3
	VPERMILPS    $0xB1, X3, X4
	VMAXSS       X4, X3, X3
	VMOVSS       X3, (BX)

	ADDQ $4, BX
	ADDQ $32, AX
	DECQ CX
	JNZ  loop

	VMOVSS     X10, ret+56(FP)
	VZEROUPPER
	RET
