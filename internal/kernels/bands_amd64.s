//go:build amd64 && !purego

#include "textflag.h"

DATA haarGain4<>+0(SB)/4, $0x3f3504f3
DATA haarGain4<>+4(SB)/4, $0x3f3504f3
DATA haarGain4<>+8(SB)/4, $0x3f3504f3
DATA haarGain4<>+12(SB)/4, $0x3f3504f3
GLOBL haarGain4<>(SB), RODATA|NOPTR, $16

// func haar1SSE(dst, src *float32, blocks int)
// A block is four adjacent pairs.
TEXT ·haar1SSE(SB), NOSPLIT, $0-24
	MOVQ   dst+0(FP), DI
	MOVQ   src+8(FP), SI
	MOVQ   blocks+16(FP), CX
	MOVUPS haarGain4<>(SB), X7

loop:
	MOVUPS   0(SI), X0
	MOVUPS   16(SI), X1
	MULPS    X7, X0
	MULPS    X7, X1
	MOVAPS   X0, X2
	SHUFPS   $0x88, X1, X0 // first of each pair
	SHUFPS   $0xDD, X1, X2 // second
	MOVAPS   X0, X3
	ADDPS    X2, X0
	SUBPS    X2, X3
	MOVAPS   X0, X1
	UNPCKLPS X3, X0
	UNPCKHPS X3, X1
	MOVUPS   X0, 0(DI)
	MOVUPS   X1, 16(DI)
	ADDQ     $32, SI
	ADDQ     $32, DI
	DECQ     CX
	JNE      loop
	RET

// func haar2SSE(dst, src *float32, blocks int)
// A block is two pairs of two-element rows.
TEXT ·haar2SSE(SB), NOSPLIT, $0-24
	MOVQ   dst+0(FP), DI
	MOVQ   src+8(FP), SI
	MOVQ   blocks+16(FP), CX
	MOVUPS haarGain4<>(SB), X7

loop:
	MOVUPS 0(SI), X0
	MOVUPS 16(SI), X1
	MULPS  X7, X0
	MULPS  X7, X1
	MOVAPS X0, X2
	SHUFPS $0x44, X1, X0 // first rows
	SHUFPS $0xEE, X1, X2 // second rows
	MOVAPS X0, X3
	ADDPS  X2, X0
	SUBPS  X2, X3
	MOVAPS X0, X1
	SHUFPS $0x44, X3, X0
	SHUFPS $0xEE, X3, X1
	MOVUPS X0, 0(DI)
	MOVUPS X1, 16(DI)
	ADDQ   $32, SI
	ADDQ   $32, DI
	DECQ   CX
	JNE    loop
	RET

// func haarRowsSSE(dst, src *float32, stride, pairs int)
// stride is a multiple of 4.
TEXT ·haarRowsSSE(SB), NOSPLIT, $0-32
	MOVQ   dst+0(FP), DI
	MOVQ   src+8(FP), SI
	MOVQ   stride+16(FP), R8
	MOVQ   pairs+24(FP), CX
	MOVUPS haarGain4<>(SB), X7
	LEAQ   (SI)(R8*4), R9  // second row
	LEAQ   (DI)(R8*4), R10

pair:
	XORQ AX, AX

row:
	MOVUPS (SI)(AX*4), X0
	MOVUPS (R9)(AX*4), X1
	MULPS  X7, X0
	MULPS  X7, X1
	MOVAPS X0, X2
	ADDPS  X1, X0
	SUBPS  X1, X2
	MOVUPS X0, (DI)(AX*4)
	MOVUPS X2, (R10)(AX*4)
	ADDQ   $4, AX
	CMPQ   AX, R8
	JLT    row
	LEAQ   (SI)(R8*8), SI
	LEAQ   (R9)(R8*8), R9
	LEAQ   (DI)(R8*8), DI
	LEAQ   (R10)(R8*8), R10
	DECQ   CX
	JNE    pair
	RET

// func stereoMergeSSE(x, y *float32, mid, lgain, rgain float32, blocks int)
TEXT ·stereoMergeSSE(SB), NOSPLIT, $0-40
	MOVQ   x+0(FP), DI
	MOVQ   y+8(FP), SI
	MOVSS  mid+16(FP), X5
	MOVSS  lgain+20(FP), X6
	MOVSS  rgain+24(FP), X7
	MOVQ   blocks+32(FP), CX
	SHUFPS $0, X5, X5
	SHUFPS $0, X6, X6
	SHUFPS $0, X7, X7

loop:
	MOVUPS (DI), X0
	MOVUPS (SI), X1
	MULPS  X5, X0
	MOVAPS X0, X2
	SUBPS  X1, X0
	ADDPS  X1, X2
	MULPS  X6, X0
	MULPS  X7, X2
	MOVUPS X0, (DI)
	MOVUPS X2, (SI)
	ADDQ   $16, DI
	ADDQ   $16, SI
	DECQ   CX
	JNE    loop
	RET
