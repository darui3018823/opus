//go:build amd64 && !purego

#include "textflag.h"

// LOADLAG loads y's next four samples at the lags l and h into the low and
// high half of out.
#define LOADLAG(l, h, out, xout) \
	VMOVUPS     (SI)(l*4), xout \
	VINSERTF128 $1, (SI)(h*4), out, out

// TRANSPOSE turns Y0 to Y3, each four samples of two lags, into four
// vectors of eight lags at one sample each.
#define TRANSPOSE \
	VUNPCKLPS Y1, Y0, Y4 \
	VUNPCKHPS Y1, Y0, Y5 \
	VUNPCKLPS Y3, Y2, Y6 \
	VUNPCKHPS Y3, Y2, Y7 \
	VUNPCKLPD Y6, Y4, Y0 \
	VUNPCKHPD Y6, Y4, Y1 \
	VUNPCKLPD Y7, Y5, Y2 \
	VUNPCKHPD Y7, Y5, Y3

// ACCUMULATE adds the products with the four samples of x in Y8 to Y11.
#define ACCUMULATE(acc) \
	VMULPS Y8, Y0, Y0 \
	VADDPS Y0, acc, acc \
	VMULPS Y9, Y1, Y1 \
	VADDPS Y1, acc, acc \
	VMULPS Y10, Y2, Y2 \
	VADDPS Y2, acc, acc \
	VMULPS Y11, Y3, Y3 \
	VADDPS Y3, acc, acc

#define LOADX \
	VBROADCASTSS 0(DI), Y8 \
	VBROADCASTSS 4(DI), Y9 \
	VBROADCASTSS 8(DI), Y10 \
	VBROADCASTSS 12(DI), Y11

// func lag8AVX(x, y *float32, lags *int, blocks int, sums *float32)
TEXT ·lag8AVX(SB), NOSPLIT, $0-40
	MOVQ    x+0(FP), DI
	MOVQ    y+8(FP), SI
	MOVQ    lags+16(FP), DX
	MOVQ    blocks+24(FP), CX
	MOVQ    sums+32(FP), AX
	VMOVUPS (AX), Y12
	MOVQ    0(DX), AX
	MOVQ    8(DX), BX
	MOVQ    16(DX), R8
	MOVQ    24(DX), R9
	MOVQ    32(DX), R10
	MOVQ    40(DX), R11
	MOVQ    48(DX), R12
	MOVQ    56(DX), R13

lag8:
	LOADLAG(AX, R10, Y0, X0)
	LOADLAG(BX, R11, Y1, X1)
	LOADLAG(R8, R12, Y2, X2)
	LOADLAG(R9, R13, Y3, X3)
	TRANSPOSE
	LOADX
	ACCUMULATE(Y12)
	ADDQ $16, DI
	ADDQ $16, SI
	DECQ CX
	JNZ  lag8

	MOVQ    sums+32(FP), AX
	VMOVUPS Y12, (AX)
	VZEROUPPER
	RET

// LAGS8 loads eight of the lags at DX.
#define LAGS8(off) \
	MOVQ (off+0)(DX), AX \
	MOVQ (off+8)(DX), BX \
	MOVQ (off+16)(DX), R8 \
	MOVQ (off+24)(DX), R9 \
	MOVQ (off+32)(DX), R10 \
	MOVQ (off+40)(DX), R11 \
	MOVQ (off+48)(DX), R12 \
	MOVQ (off+56)(DX), R13

// func lag16AVX(x, y *float32, lags *int, blocks int, sums *float32)
TEXT ·lag16AVX(SB), NOSPLIT, $0-40
	MOVQ    x+0(FP), DI
	MOVQ    y+8(FP), SI
	MOVQ    lags+16(FP), DX
	MOVQ    blocks+24(FP), CX
	MOVQ    sums+32(FP), AX
	VMOVUPS 0(AX), Y12
	VMOVUPS 32(AX), Y13

lag16:
	LOADX
	LAGS8(0)
	LOADLAG(AX, R10, Y0, X0)
	LOADLAG(BX, R11, Y1, X1)
	LOADLAG(R8, R12, Y2, X2)
	LOADLAG(R9, R13, Y3, X3)
	TRANSPOSE
	ACCUMULATE(Y12)
	LAGS8(64)
	LOADLAG(AX, R10, Y0, X0)
	LOADLAG(BX, R11, Y1, X1)
	LOADLAG(R8, R12, Y2, X2)
	LOADLAG(R9, R13, Y3, X3)
	TRANSPOSE
	ACCUMULATE(Y13)
	ADDQ $16, DI
	ADDQ $16, SI
	DECQ CX
	JNZ  lag16

	MOVQ    sums+32(FP), AX
	VMOVUPS Y12, 0(AX)
	VMOVUPS Y13, 32(AX)
	VZEROUPPER
	RET

// PROD64X8 sets a and b to the products of x[off/4] with y at lags 0-3 and
// 4-7.
#define PROD64X8(off, a, b) \
	VBROADCASTSS off(DI), X2 \
	VCVTPS2PD    X2, Y2 \
	VCVTPS2PD    off(SI), a \
	VCVTPS2PD    (off+16)(SI), b \
	VMULPD       Y2, a, a \
	VMULPD       Y2, b, b

// func lag64x8AVX(x, y *float32, groups int, sums *float64)
TEXT ·lag64x8AVX(SB), NOSPLIT, $0-32
	MOVQ    x+0(FP), DI
	MOVQ    y+8(FP), SI
	MOVQ    groups+16(FP), CX
	MOVQ    sums+24(FP), DX
	VMOVUPD 0(DX), Y0
	VMOVUPD 32(DX), Y1

group8:
	PROD64X8(0, Y3, Y4)
	PROD64X8(4, Y5, Y6)
	VADDPD Y5, Y3, Y3
	VADDPD Y6, Y4, Y4
	PROD64X8(8, Y5, Y6)
	VADDPD Y5, Y3, Y3
	VADDPD Y6, Y4, Y4
	PROD64X8(12, Y5, Y6)
	VADDPD Y5, Y3, Y3
	VADDPD Y6, Y4, Y4
	VADDPD Y3, Y0, Y0
	VADDPD Y4, Y1, Y1
	ADDQ   $16, DI
	ADDQ   $16, SI
	DECQ   CX
	JNZ    group8

	VMOVUPD Y0, 0(DX)
	VMOVUPD Y1, 32(DX)
	VZEROUPPER
	RET

#define PROD64X4(off, a) \
	VBROADCASTSS off(DI), X2 \
	VCVTPS2PD    X2, Y2 \
	VCVTPS2PD    off(SI), a \
	VMULPD       Y2, a, a

// func lag64x4AVX(x, y *float32, groups int, sums *float64)
TEXT ·lag64x4AVX(SB), NOSPLIT, $0-32
	MOVQ    x+0(FP), DI
	MOVQ    y+8(FP), SI
	MOVQ    groups+16(FP), CX
	MOVQ    sums+24(FP), DX
	VMOVUPD 0(DX), Y0

group4:
	PROD64X4(0, Y3)
	PROD64X4(4, Y5)
	VADDPD Y5, Y3, Y3
	PROD64X4(8, Y5)
	VADDPD Y5, Y3, Y3
	PROD64X4(12, Y5)
	VADDPD Y5, Y3, Y3
	VADDPD Y3, Y0, Y0
	ADDQ   $16, DI
	ADDQ   $16, SI
	DECQ   CX
	JNZ    group4

	VMOVUPD Y0, 0(DX)
	VZEROUPPER
	RET

// func lpcRes16AVX(dst, s, coef *float32, order, blocks int)
TEXT ·lpcRes16AVX(SB), NOSPLIT, $0-40
	MOVQ dst+0(FP), DI
	MOVQ s+8(FP), SI
	MOVQ coef+16(FP), R8
	MOVQ order+24(FP), DX
	MOVQ blocks+32(FP), CX

resblock:
	VXORPS Y0, Y0, Y0
	VXORPS Y1, Y1, Y1
	LEAQ   -4(SI), R9 // the samples coef[0] multiplies
	MOVQ   R8, R10
	MOVQ   DX, AX

restap:
	VBROADCASTSS (R10), Y2
	VMULPS       0(R9), Y2, Y3
	VMULPS       32(R9), Y2, Y4
	VADDPS       Y3, Y0, Y0
	VADDPS       Y4, Y1, Y1
	ADDQ         $4, R10
	SUBQ         $4, R9
	DECQ         AX
	JNZ          restap

	VMOVUPS 0(SI), Y2
	VMOVUPS 32(SI), Y3
	VSUBPS  Y0, Y2, Y2
	VSUBPS  Y1, Y3, Y3
	VMOVUPS Y2, 0(DI)
	VMOVUPS Y3, 32(DI)
	ADDQ    $64, SI
	ADDQ    $64, DI
	DECQ    CX
	JNZ     resblock
	VZEROUPPER
	RET
