//go:build amd64 && !purego

#include "textflag.h"

// func transpose4SSE(dst, src *float32, n, stride, blocks int)
TEXT ·transpose4SSE(SB), NOSPLIT, $0-40
	MOVQ dst+0(FP), DI
	MOVQ src+8(FP), SI
	MOVQ n+16(FP), DX
	MOVQ stride+24(FP), R8
	MOVQ blocks+32(FP), CX
	SHLQ $2, DX
	SHLQ $2, R8
	LEAQ (DX)(DX*2), R9
	LEAQ (R8)(R8*2), R10

transpose:
	MOVUPS   (SI), X0          // a0 a1 a2 a3
	MOVUPS   (SI)(R8*1), X1    // b0 b1 b2 b3
	MOVUPS   (SI)(R8*2), X2    // c0 c1 c2 c3
	MOVUPS   (SI)(R10*1), X3   // d0 d1 d2 d3
	MOVAPS   X0, X4
	UNPCKLPS X1, X0            // a0 b0 a1 b1
	UNPCKHPS X1, X4            // a2 b2 a3 b3
	MOVAPS   X2, X5
	UNPCKLPS X3, X2            // c0 d0 c1 d1
	UNPCKHPS X3, X5            // c2 d2 c3 d3
	MOVAPS   X0, X1
	MOVLHPS  X2, X0            // a0 b0 c0 d0
	SHUFPS   $0xEE, X2, X1     // a1 b1 c1 d1
	MOVAPS   X4, X3
	MOVLHPS  X5, X4
	SHUFPS   $0xEE, X5, X3
	MOVUPS   X0, (DI)
	MOVUPS   X1, (DI)(DX*1)
	MOVUPS   X4, (DI)(DX*2)
	MOVUPS   X3, (DI)(R9*1)
	LEAQ     (SI)(R8*4), SI
	ADDQ     $16, DI
	DECQ     CX
	JNE      transpose
	RET

// func deinterleave2SSE(dst, src *float32, n, blocks int)
TEXT ·deinterleave2SSE(SB), NOSPLIT, $0-32
	MOVQ dst+0(FP), DI
	MOVQ src+8(FP), SI
	MOVQ n+16(FP), DX
	MOVQ blocks+24(FP), CX

split2:
	MOVUPS (SI), X0
	MOVUPS 16(SI), X1
	MOVAPS X0, X2
	SHUFPS $0x88, X1, X0
	SHUFPS $0xDD, X1, X2
	MOVUPS X0, (DI)
	MOVUPS X2, (DI)(DX*4)
	ADDQ   $32, SI
	ADDQ   $16, DI
	DECQ   CX
	JNE    split2
	RET
