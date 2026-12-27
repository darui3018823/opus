//go:build amd64 && !purego

#include "textflag.h"

// func interleave2SSE(dst, src *float32, n, blocks int)
//
// Takes the two rows of n values at src and src+n and writes them back
// interleaved in dst, four pairs per pass.
TEXT ·interleave2SSE(SB), NOSPLIT, $0-32
	MOVQ dst+0(FP), DI
	MOVQ src+8(FP), SI
	MOVQ n+16(FP), DX
	SHLQ $2, DX
	MOVQ blocks+24(FP), CX

loop2:
	MOVUPS (SI), X0
	MOVUPS (SI)(DX*1), X1
	MOVAPS X0, X2
	UNPCKLPS X1, X0
	UNPCKHPS X1, X2
	MOVUPS X0, (DI)
	MOVUPS X2, 16(DI)
	ADDQ   $16, SI
	ADDQ   $32, DI
	DECQ   CX
	JNE    loop2
	RET

// func interleave4SSE(dst, src *float32, n, stride, blocks int)
//
// Interleaves four rows of n values at src + k*n, k = 0..3, into the columns
// dst[i*stride+k], four columns per pass. stride is a multiple of four and
// dst points to column k of element i = 0.
TEXT ·interleave4SSE(SB), NOSPLIT, $0-40
	MOVQ dst+0(FP), DI
	MOVQ src+8(FP), SI
	MOVQ n+16(FP), DX
	SHLQ $2, DX
	LEAQ (DX)(DX*1), R10
	LEAQ (DX)(DX*2), R9
	MOVQ stride+24(FP), R8
	SHLQ $2, R8
	LEAQ (R8)(R8*1), R11
	LEAQ (R8)(R8*2), R12
	MOVQ R8, R13
	SHLQ $2, R13
	MOVQ blocks+32(FP), CX

loop4:
	MOVUPS (SI), X0
	MOVUPS (SI)(DX*1), X1
	MOVUPS (SI)(R10*1), X2
	MOVUPS (SI)(R9*1), X3
	MOVAPS X0, X4
	UNPCKLPS X1, X0
	UNPCKHPS X1, X4
	MOVAPS X2, X5
	UNPCKLPS X3, X2
	UNPCKHPS X3, X5
	MOVAPS X0, X1
	MOVLHPS X2, X0
	SHUFPS $0xEE, X2, X1
	MOVAPS X4, X3
	MOVLHPS X5, X4
	SHUFPS $0xEE, X5, X3
	MOVUPS X0, (DI)
	MOVUPS X1, (DI)(R8*1)
	MOVUPS X4, (DI)(R11*1)
	MOVUPS X3, (DI)(R12*1)
	ADDQ   $16, SI
	ADDQ   R13, DI
	DECQ   CX
	JNE    loop4
	RET
