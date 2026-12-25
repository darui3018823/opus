//go:build amd64 && !purego

#include "textflag.h"

DATA estAbs<>+0(SB)/4, $0x7FFFFFFF
GLOBL estAbs<>(SB), RODATA|NOPTR, $4

// HSUM2 stores the sums of the lanes of a and of b at (DI).
#define HSUM2(a, b, xa, xt) \
	VHADDPS      b, a, a \
	VEXTRACTF128 $1, a, xt \
	VADDPS       xt, xa, xa \
	VHADDPS      xa, xa, xa \
	VMOVLPS      xa, (DI)

// func dotEstimateAVX(x, y *float32, blocks int, sums *[2]float32)
TEXT ·dotEstimateAVX(SB), NOSPLIT, $0-32
	MOVQ         x+0(FP), SI
	MOVQ         y+8(FP), DX
	MOVQ         blocks+16(FP), CX
	MOVQ         sums+24(FP), DI
	VBROADCASTSS estAbs<>(SB), Y7
	VXORPS       Y0, Y0, Y0
	VXORPS       Y1, Y1, Y1

dotloop:
	VMOVUPS (SI), Y2
	VMULPS  (DX), Y2, Y2
	VADDPS  Y2, Y0, Y0
	VANDPS  Y7, Y2, Y2
	VADDPS  Y2, Y1, Y1
	ADDQ    $32, SI
	ADDQ    $32, DX
	DECQ    CX
	JNZ     dotloop

	HSUM2(Y0, Y1, X0, X2)
	VZEROUPPER
	RET

// func stereoAbsEstimateAVX(l, r *float32, blocks int, sums *[2]float32)
TEXT ·stereoAbsEstimateAVX(SB), NOSPLIT, $0-32
	MOVQ         l+0(FP), SI
	MOVQ         r+8(FP), DX
	MOVQ         blocks+16(FP), CX
	MOVQ         sums+24(FP), DI
	VBROADCASTSS estAbs<>(SB), Y7
	VXORPS       Y0, Y0, Y0
	VXORPS       Y1, Y1, Y1

saloop:
	VMOVUPS (SI), Y2
	VMOVUPS (DX), Y3
	VADDPS  Y3, Y2, Y4
	VSUBPS  Y3, Y2, Y5
	VANDPS  Y7, Y2, Y2
	VANDPS  Y7, Y3, Y3
	VANDPS  Y7, Y4, Y4
	VANDPS  Y7, Y5, Y5
	VADDPS  Y3, Y2, Y2
	VADDPS  Y5, Y4, Y4
	VADDPS  Y2, Y0, Y0
	VADDPS  Y4, Y1, Y1
	ADDQ    $32, SI
	ADDQ    $32, DX
	DECQ    CX
	JNZ     saloop

	HSUM2(Y0, Y1, X0, X2)
	VZEROUPPER
	RET
