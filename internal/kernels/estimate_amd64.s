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

// func energyEstimatesAVX(x, y *float32, n int, sums *[2]float32)
//
// n is a positive multiple of 4.
TEXT ·energyEstimatesAVX(SB), NOSPLIT, $0-32
	MOVQ   x+0(FP), SI
	MOVQ   y+8(FP), DX
	MOVQ   n+16(FP), CX
	MOVQ   sums+24(FP), DI
	VXORPS Y0, Y0, Y0
	VXORPS Y1, Y1, Y1
	VXORPS Y5, Y5, Y5
	VXORPS Y6, Y6, Y6
	SUBQ   $16, CX
	JLT    tail

loop16:
	VMOVUPS (SI), Y2
	VMOVUPS (DX), Y3
	VMULPS  Y2, Y2, Y2
	VMULPS  Y3, Y3, Y3
	VADDPS  Y2, Y0, Y0
	VADDPS  Y3, Y1, Y1
	VMOVUPS 32(SI), Y2
	VMOVUPS 32(DX), Y3
	VMULPS  Y2, Y2, Y2
	VMULPS  Y3, Y3, Y3
	VADDPS  Y2, Y5, Y5
	VADDPS  Y3, Y6, Y6
	ADDQ    $64, SI
	ADDQ    $64, DX
	SUBQ    $16, CX
	JGE     loop16

tail:
	TESTQ   $8, CX
	JZ      tail4
	VMOVUPS (SI), Y2
	VMOVUPS (DX), Y3
	VMULPS  Y2, Y2, Y2
	VMULPS  Y3, Y3, Y3
	VADDPS  Y2, Y0, Y0
	VADDPS  Y3, Y1, Y1
	ADDQ    $32, SI
	ADDQ    $32, DX

tail4:
	TESTQ   $4, CX
	JZ      done
	VMOVUPS (SI), X2
	VMOVUPS (DX), X3
	VMULPS  X2, X2, X2
	VMULPS  X3, X3, X3
	VADDPS  Y2, Y5, Y5
	VADDPS  Y3, Y6, Y6

done:
	VADDPS Y5, Y0, Y0
	VADDPS Y6, Y1, Y1
	HSUM2(Y0, Y1, X0, X2)
	VZEROUPPER
	RET

// func midSideEstimatesAVX(x, y *float32, n int, sums *[2]float32)
//
// n is a positive multiple of 4.
TEXT ·midSideEstimatesAVX(SB), NOSPLIT, $0-32
	MOVQ   x+0(FP), SI
	MOVQ   y+8(FP), DX
	MOVQ   n+16(FP), CX
	MOVQ   sums+24(FP), DI
	VXORPS Y0, Y0, Y0
	VXORPS Y1, Y1, Y1
	VXORPS Y5, Y5, Y5
	VXORPS Y6, Y6, Y6
	SUBQ   $16, CX
	JLT    tail

loop16:
	VMOVUPS (SI), Y2
	VMOVUPS (DX), Y3
	VADDPS  Y3, Y2, Y4
	VSUBPS  Y3, Y2, Y3
	VMULPS  Y4, Y4, Y2
	VMULPS  Y3, Y3, Y3
	VADDPS  Y2, Y0, Y0
	VADDPS  Y3, Y1, Y1
	VMOVUPS 32(SI), Y2
	VMOVUPS 32(DX), Y3
	VADDPS  Y3, Y2, Y4
	VSUBPS  Y3, Y2, Y3
	VMULPS  Y4, Y4, Y2
	VMULPS  Y3, Y3, Y3
	VADDPS  Y2, Y5, Y5
	VADDPS  Y3, Y6, Y6
	ADDQ    $64, SI
	ADDQ    $64, DX
	SUBQ    $16, CX
	JGE     loop16

tail:
	TESTQ   $8, CX
	JZ      tail4
	VMOVUPS (SI), Y2
	VMOVUPS (DX), Y3
	VADDPS  Y3, Y2, Y4
	VSUBPS  Y3, Y2, Y3
	VMULPS  Y4, Y4, Y2
	VMULPS  Y3, Y3, Y3
	VADDPS  Y2, Y0, Y0
	VADDPS  Y3, Y1, Y1
	ADDQ    $32, SI
	ADDQ    $32, DX

tail4:
	TESTQ   $4, CX
	JZ      done
	VMOVUPS (SI), X2
	VMOVUPS (DX), X3
	VADDPS  X3, X2, X4
	VSUBPS  X3, X2, X3
	VMULPS  X4, X4, X2
	VMULPS  X3, X3, X3
	VADDPS  Y2, Y5, Y5
	VADDPS  Y3, Y6, Y6

done:
	VADDPS Y5, Y0, Y0
	VADDPS Y6, Y1, Y1
	HSUM2(Y0, Y1, X0, X2)
	VZEROUPPER
	RET
