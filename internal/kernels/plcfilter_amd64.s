//go:build amd64 && !purego

#include "textflag.h"

// func fir24AVX(y, x *float32, num *[24]float32, blocks int)
//
// Sixteen outputs per pass, on 128-bit registers: every lane adds the
// products of its output in the scalar order.
TEXT ·fir24AVX(SB), NOSPLIT, $0-32
	MOVQ y+0(FP), DI
	MOVQ x+8(FP), SI
	MOVQ num+16(FP), DX
	MOVQ blocks+24(FP), CX

firblock:
	VMOVUPS 96(SI), X0
	VMOVUPS 112(SI), X1
	VMOVUPS 128(SI), X2
	VMOVUPS 144(SI), X3
	MOVQ    $23, AX
	MOVQ    SI, R8

firtap:
	VBROADCASTSS (DX)(AX*4), X4
	VMULPS       (R8), X4, X5
	VMULPS       16(R8), X4, X6
	VMULPS       32(R8), X4, X7
	VMULPS       48(R8), X4, X8
	VADDPS       X5, X0, X0
	VADDPS       X6, X1, X1
	VADDPS       X7, X2, X2
	VADDPS       X8, X3, X3
	ADDQ         $4, R8
	DECQ         AX
	JGE          firtap

	VMOVUPS X0, (DI)
	VMOVUPS X1, 16(DI)
	VMOVUPS X2, 32(DI)
	VMOVUPS X3, 48(DI)
	ADDQ    $64, SI
	ADDQ    $64, DI
	DECQ    CX
	JNE     firblock
	RET

// TAP adds den[d] * four consecutive values of z.
#define TAP(d, vals) \
	VBROADCASTSS (d*4)(DX), X1 \
	VMULPS       vals, X1, X1  \
	VADDPS       X1, X0, X0

// func iir24AVX(x, z *float32, den *[24]float32, blocks int)
//
// Four outputs per pass. X9 and X8 hold the last two blocks of z: loads that
// straddle such recent stores would have to wait for them to leave the store
// buffer.
TEXT ·iir24AVX(SB), NOSPLIT, $0-32
	MOVQ    x+0(FP), DI
	MOVQ    z+8(FP), SI
	MOVQ    den+16(FP), DX
	MOVQ    blocks+24(FP), CX
	VMOVUPS 64(SI), X8           // z[16:20]
	VMOVUPS 80(SI), X9           // z[20:24]
	VXORPS  X10, X10, X10
	VPCMPEQD X11, X11, X11
	VPSLLD  $31, X11, X11        // the sign bits
	VMOVSS  (DX), X12
	VMOVSS  4(DX), X13
	VMOVSS  8(DX), X14

iirblock:
	VMOVUPS (DI), X0
	TAP(23, 0(SI))
	TAP(22, 4(SI))
	TAP(21, 8(SI))
	TAP(20, 12(SI))
	TAP(19, 16(SI))
	TAP(18, 20(SI))
	TAP(17, 24(SI))
	TAP(16, 28(SI))
	TAP(15, 32(SI))
	TAP(14, 36(SI))
	TAP(13, 40(SI))
	TAP(12, 44(SI))
	TAP(11, 48(SI))
	TAP(10, 52(SI))
	TAP(9, 56(SI))
	TAP(8, 60(SI))
	TAP(7, X8)
	VPALIGNR $4, X8, X9, X2
	TAP(6, X2)
	VPALIGNR $8, X8, X9, X2
	TAP(5, X2)
	VPALIGNR $12, X8, X9, X2
	TAP(4, X2)
	TAP(3, X9)
	VPALIGNR $4, X9, X10, X2
	TAP(2, X2)
	VPALIGNR $8, X9, X10, X2
	TAP(1, X2)
	VPALIGNR $12, X9, X10, X2
	TAP(0, X2)

	// The products with the outputs of this block.
	VPSRLDQ $4, X0, X1           // s1
	VPSRLDQ $8, X0, X2           // s2
	VPSRLDQ $12, X0, X3          // s3
	VXORPS  X11, X0, X4          // z0
	VMULSS  X12, X4, X5
	VADDSS  X5, X1, X1
	VXORPS  X11, X1, X5          // z1
	VMULSS  X12, X5, X6
	VADDSS  X6, X2, X2
	VMULSS  X13, X4, X6
	VADDSS  X6, X2, X2
	VXORPS  X11, X2, X6          // z2
	VMULSS  X12, X6, X7
	VADDSS  X7, X3, X3
	VMULSS  X13, X5, X7
	VADDSS  X7, X3, X3
	VMULSS  X14, X4, X7
	VADDSS  X7, X3, X3

	VUNPCKLPS X1, X0, X0
	VUNPCKLPS X3, X2, X2
	VMOVLHPS  X2, X0, X0         // the outputs
	VMOVUPS   X0, (DI)
	VMOVAPS   X9, X8
	VXORPS    X11, X0, X9
	VMOVUPS   X9, 96(SI)
	ADDQ      $16, SI
	ADDQ      $16, DI
	DECQ      CX
	JNE       iirblock
	RET
