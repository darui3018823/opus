//go:build amd64 && !purego

#include "textflag.h"

DATA tfHalf<>+0(SB)/4, $0x3f000000
GLOBL tfHalf<>(SB), RODATA|NOPTR, $4

// HPSTEP runs the high-pass filter for one sample of both channels in the
// low lanes of x: y = m0+x, m0 = (m0-x) + 0.5*m1, m1 = x-m0.
#define HPSTEP(x, y) \
	VADDPS  x, X14, y \
	VSUBPS  x, X14, X4 \
	VMULPS  X10, X13, X5 \
	VSUBPS  X14, x, X13 \
	VADDPS  X5, X4, X14

// HPPAIR runs a pair of samples of both channels, a0 b0 a1 b1 in x, and sets
// out to the forward pass's output.
#define HPPAIR(x, out) \
	VMOVQ   x, X6 \
	VPSRLDQ $8, x, X7 \
	HPSTEP(X6, X0) \
	HPSTEP(X7, X1) \
	VMULPS  X0, X0, X0 \
	VMULPS  X1, X1, X1 \
	VADDPS  X1, X0, X0 \
	VADDPS  X0, X11, X11 \
	VMULPS  X9, X12, X12 \
	VADDPS  X12, X0, X12 \
	VMULPS  X8, X12, out

// LAGMUL adds the products with sample off/4 of x to the lag sums.
#define LAGMUL(off, y) \
	VBROADCASTSS off(DI), Y4 \
	VMULPS       Y4, y, y \
	VADDPS       y, Y15, Y15

// func transientForwardAVX(t *TransientForward, a, b, x, tmpA, tmpB *float32, blocks int, decay, rest float32)
TEXT ·transientForwardAVX(SB), NOSPLIT, $0-64
	MOVQ         t+0(FP), AX
	MOVQ         a+8(FP), R8
	MOVQ         b+16(FP), R9
	MOVQ         x+24(FP), DI
	MOVQ         tmpA+32(FP), R10
	MOVQ         tmpB+40(FP), R11
	MOVQ         blocks+48(FP), CX
	VBROADCASTSS decay+56(FP), X8
	VBROADCASTSS rest+60(FP), X9
	VBROADCASTSS tfHalf<>(SB), X10
	VMOVSD       0(AX), X14  // m0
	VMOVSD       8(AX), X13  // m1
	VMOVSD       16(AX), X12 // mem
	VMOVSD       24(AX), X11 // mean
	VMOVUPS      32(AX), Y15 // lag sums

block:
	// Four samples at the lags 0 1 2 4 | 8 16 32 64, transposed.
	VMOVUPS      0(DI), X0
	VINSERTF128  $1, 32(DI), Y0, Y0
	VMOVUPS      4(DI), X1
	VINSERTF128  $1, 64(DI), Y1, Y1
	VMOVUPS      8(DI), X2
	VINSERTF128  $1, 128(DI), Y2, Y2
	VMOVUPS      16(DI), X3
	VINSERTF128  $1, 256(DI), Y3, Y3
	VUNPCKLPS    Y1, Y0, Y4
	VUNPCKHPS    Y1, Y0, Y5
	VUNPCKLPS    Y3, Y2, Y6
	VUNPCKHPS    Y3, Y2, Y7
	VUNPCKLPD    Y6, Y4, Y0
	VUNPCKHPD    Y6, Y4, Y1
	VUNPCKLPD    Y7, Y5, Y2
	VUNPCKHPD    Y7, Y5, Y3
	LAGMUL(0, Y0)
	LAGMUL(4, Y1)
	LAGMUL(8, Y2)
	LAGMUL(12, Y3)

	VMOVUPS   (R8), X0
	VMOVUPS   (R9), X1
	VUNPCKLPS X1, X0, X2
	VUNPCKHPS X1, X0, X3
	HPPAIR(X2, X2)
	HPPAIR(X3, X3)
	VUNPCKLPS X3, X2, X2 // a a b b
	VMOVLPS   X2, (R10)
	VMOVHPS   X2, (R11)

	ADDQ $16, R8
	ADDQ $16, R9
	ADDQ $16, DI
	ADDQ $8, R10
	ADDQ $8, R11
	DECQ CX
	JNZ  block

	VMOVLPS X14, 0(AX)
	VMOVLPS X13, 8(AX)
	VMOVLPS X12, 16(AX)
	VMOVLPS X11, 24(AX)
	VMOVUPS Y15, 32(AX)
	VZEROUPPER
	RET
