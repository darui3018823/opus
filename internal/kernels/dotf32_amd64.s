//go:build amd64 && !purego

#include "textflag.h"

// func innerProductF32AVX(x, y *float32, blocks int) float64
TEXT ·innerProductF32AVX(SB), NOSPLIT, $0-32
	MOVQ   x+0(FP), SI
	MOVQ   y+8(FP), DX
	MOVQ   blocks+16(FP), CX
	VXORPD X0, X0, X0

iploop:
	VCVTPS2PD    (SI), Y1
	VCVTPS2PD    (DX), Y2
	VMULPD       Y2, Y1, Y1
	VEXTRACTF128 $1, Y1, X2
	VUNPCKHPD    X1, X1, X3
	VADDSD       X3, X1, X1
	VADDSD       X2, X1, X1
	VUNPCKHPD    X2, X2, X2
	VADDSD       X2, X1, X1
	VADDSD       X1, X0, X0
	ADDQ         $16, SI
	ADDQ         $16, DX
	DECQ         CX
	JNE          iploop

	VMOVSD X0, ret+24(FP)
	VZEROUPPER
	RET

// func energyF32AVX(x *float32, blocks int) float64
TEXT ·energyF32AVX(SB), NOSPLIT, $0-24
	MOVQ   x+0(FP), SI
	MOVQ   blocks+8(FP), CX
	VXORPD X0, X0, X0

enloop:
	VCVTPS2PD    (SI), Y1
	VMULPD       Y1, Y1, Y1
	VEXTRACTF128 $1, Y1, X2
	VUNPCKHPD    X1, X1, X3
	VADDSD       X3, X1, X1
	VADDSD       X2, X1, X1
	VUNPCKHPD    X2, X2, X2
	VADDSD       X2, X1, X1
	VADDSD       X1, X0, X0
	ADDQ         $16, SI
	DECQ         CX
	JNE          enloop

	VMOVSD X0, ret+16(FP)
	VZEROUPPER
	RET
