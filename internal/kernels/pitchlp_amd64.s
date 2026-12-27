//go:build amd64 && !purego

#include "textflag.h"

DATA lpQuarter<>+0(SB)/4, $0x3e800000
GLOBL lpQuarter<>(SB), RODATA|NOPTR, $4
DATA lpHalf<>+0(SB)/4, $0x3f000000
GLOBL lpHalf<>(SB), RODATA|NOPTR, $4
DATA lpAbs<>+0(SB)/4, $0x7fffffff
GLOBL lpAbs<>(SB), RODATA|NOPTR, $4

// func halfBand2AVX2(dst, src *float32, blocks int, addMask *[8]uint32)
// src points at the sample before the first output's centre.
TEXT ·halfBand2AVX2(SB), NOSPLIT, $0-32
	MOVQ         dst+0(FP), DI
	MOVQ         src+8(FP), SI
	MOVQ         blocks+16(FP), CX
	MOVQ         addMask+24(FP), AX
	VMOVUPS      (AX), Y7
	VBROADCASTSS lpQuarter<>(SB), Y5
	VBROADCASTSS lpHalf<>(SB), Y6

half:
	VMOVUPS 0(SI), Y0
	VMOVUPS 32(SI), Y1
	VMOVUPS 8(SI), Y2
	VMOVUPS 40(SI), Y3
	VSHUFPS $0xDD, Y1, Y0, Y4 // src[2i]
	VSHUFPS $0x88, Y1, Y0, Y0 // src[2i-1]
	VSHUFPS $0x88, Y3, Y2, Y2 // src[2i+1]
	VMULPS  Y5, Y0, Y0
	VMULPS  Y5, Y2, Y2
	VADDPS  Y2, Y0, Y0
	VMULPS  Y6, Y4, Y4
	VADDPS  Y4, Y0, Y0
	VPERMPD $0xD8, Y0, Y0
	VMOVUPS (DI), Y1
	VADDPS  Y0, Y1, Y1
	VBLENDVPS Y7, Y1, Y0, Y0
	VMOVUPS Y0, (DI)
	ADDQ    $64, SI
	ADDQ    $32, DI
	DECQ    CX
	JNZ     half
	VZEROUPPER
	RET

// func firInPlace16AVX(x, coef *float32, order, blocks int)
// x points at the last block; the blocks run downwards.
TEXT ·firInPlace16AVX(SB), NOSPLIT, $0-32
	MOVQ x+0(FP), DI
	MOVQ coef+8(FP), R8
	MOVQ order+16(FP), DX
	MOVQ blocks+24(FP), CX

firblock:
	VMOVUPS 0(DI), Y0
	VMOVUPS 32(DI), Y1
	LEAQ    -4(DI), R9
	MOVQ    R8, R10
	MOVQ    DX, AX

firtap:
	VBROADCASTSS (R10), Y2
	VMULPS       0(R9), Y2, Y3
	VMULPS       32(R9), Y2, Y4
	VADDPS       Y3, Y0, Y0
	VADDPS       Y4, Y1, Y1
	ADDQ         $4, R10
	SUBQ         $4, R9
	DECQ         AX
	JNZ          firtap

	VMOVUPS Y0, 0(DI)
	VMOVUPS Y1, 32(DI)
	SUBQ    $64, DI
	DECQ    CX
	JNZ     firblock
	VZEROUPPER
	RET

// func maxAbs64AVX(x *float64, blocks int) float32
TEXT ·maxAbs64AVX(SB), NOSPLIT, $0-20
	MOVQ         x+0(FP), SI
	MOVQ         blocks+8(FP), CX
	VXORPS       Y0, Y0, Y0
	VXORPS       Y1, Y1, Y1
	VBROADCASTSS lpAbs<>(SB), Y7

peak:
	VCVTPD2PSY  0(SI), X2
	VCVTPD2PSY  32(SI), X3
	VCVTPD2PSY  64(SI), X4
	VCVTPD2PSY  96(SI), X5
	VINSERTF128 $1, X3, Y2, Y2
	VINSERTF128 $1, X5, Y4, Y4
	VANDPS      Y7, Y2, Y2
	VANDPS      Y7, Y4, Y4
	VMAXPS      Y0, Y2, Y0 // keeps Y0 where Y2 is NaN
	VMAXPS      Y1, Y4, Y1
	ADDQ        $128, SI
	DECQ        CX
	JNZ         peak

	VMAXPS       Y1, Y0, Y0
	VEXTRACTF128 $1, Y0, X1
	VMAXPS       X1, X0, X0
	VPERMILPS    $0x4E, X0, X1
	VMAXPS       X1, X0, X0
	VPERMILPS    $0xB1, X0, X1
	VMAXPS       X1, X0, X0
	VMOVSS       X0, ret+16(FP)
	VZEROUPPER
	RET

// func energy64AVX(x *float64, blocks int) float32
TEXT ·energy64AVX(SB), NOSPLIT, $0-20
	MOVQ   x+0(FP), SI
	MOVQ   blocks+8(FP), CX
	VXORPS Y0, Y0, Y0
	VXORPS Y1, Y1, Y1

energy:
	VCVTPD2PSY  0(SI), X2
	VCVTPD2PSY  32(SI), X3
	VCVTPD2PSY  64(SI), X4
	VCVTPD2PSY  96(SI), X5
	VINSERTF128 $1, X3, Y2, Y2
	VINSERTF128 $1, X5, Y4, Y4
	VMULPS      Y2, Y2, Y2
	VMULPS      Y4, Y4, Y4
	VADDPS      Y2, Y0, Y0
	VADDPS      Y4, Y1, Y1
	ADDQ        $128, SI
	DECQ        CX
	JNZ         energy

	VADDPS       Y1, Y0, Y0
	VEXTRACTF128 $1, Y0, X1
	VADDPS       X1, X0, X0
	VPERMILPS    $0x4E, X0, X1
	VADDPS       X1, X0, X0
	VPERMILPS    $0xB1, X0, X1
	VADDPS       X1, X0, X0
	VMOVSS       X0, ret+16(FP)
	VZEROUPPER
	RET

// func absSum32AVX(x *float32, blocks int) float32
TEXT ·absSum32AVX(SB), NOSPLIT, $0-20
	MOVQ         x+0(FP), SI
	MOVQ         blocks+8(FP), CX
	VXORPS       Y0, Y0, Y0
	VXORPS       Y1, Y1, Y1
	VXORPS       Y2, Y2, Y2
	VXORPS       Y3, Y3, Y3
	VBROADCASTSS lpAbs<>(SB), Y7

abssum:
	VANDPS 0(SI), Y7, Y4
	VANDPS 32(SI), Y7, Y5
	VADDPS Y4, Y0, Y0
	VADDPS Y5, Y1, Y1
	VANDPS 64(SI), Y7, Y4
	VANDPS 96(SI), Y7, Y5
	VADDPS Y4, Y2, Y2
	VADDPS Y5, Y3, Y3
	ADDQ   $128, SI
	DECQ   CX
	JNZ    abssum

	VADDPS       Y1, Y0, Y0
	VADDPS       Y3, Y2, Y2
	VADDPS       Y2, Y0, Y0
	VEXTRACTF128 $1, Y0, X1
	VADDPS       X1, X0, X0
	VPERMILPS    $0x4E, X0, X1
	VADDPS       X1, X0, X0
	VPERMILPS    $0xB1, X0, X1
	VADDPS       X1, X0, X0
	VMOVSS       X0, ret+16(FP)
	VZEROUPPER
	RET
