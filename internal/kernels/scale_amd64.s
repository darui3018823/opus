//go:build amd64 && !purego

#include "textflag.h"

// func scaleSSE(dst, src *float32, gain float32, blocks int)
TEXT ·scaleSSE(SB), NOSPLIT, $0-32
	MOVQ   dst+0(FP), DI
	MOVQ   src+8(FP), SI
	MOVSS  gain+16(FP), X2
	SHUFPS $0, X2, X2
	MOVQ   blocks+24(FP), CX
	SUBQ   $2, CX
	JLT    flast

floop:
	MOVUPS 0(SI), X0
	MOVUPS 16(SI), X1
	MULPS  X2, X0
	MULPS  X2, X1
	MOVUPS X0, 0(DI)
	MOVUPS X1, 16(DI)
	ADDQ   $32, SI
	ADDQ   $32, DI
	SUBQ   $2, CX
	JGE    floop

flast:
	CMPQ   CX, $-1
	JNE    fdone
	MOVUPS 0(SI), X0
	MULPS  X2, X0
	MOVUPS X0, 0(DI)

fdone:
	RET

// func scaleInt32SSE(dst *float32, src *int32, gain float32, blocks int)
TEXT ·scaleInt32SSE(SB), NOSPLIT, $0-32
	MOVQ   dst+0(FP), DI
	MOVQ   src+8(FP), SI
	MOVSS  gain+16(FP), X2
	SHUFPS $0, X2, X2
	MOVQ   blocks+24(FP), CX
	SUBQ   $2, CX
	JLT    ilast

iloop:
	MOVOU    0(SI), X0
	MOVOU    16(SI), X1
	CVTPL2PS X0, X0
	CVTPL2PS X1, X1
	MULPS  X2, X0
	MULPS  X2, X1
	MOVUPS X0, 0(DI)
	MOVUPS X1, 16(DI)
	ADDQ   $32, SI
	ADDQ   $32, DI
	SUBQ   $2, CX
	JGE    iloop

ilast:
	CMPQ   CX, $-1
	JNE    idone
	MOVOU    0(SI), X0
	CVTPL2PS X0, X0
	MULPS  X2, X0
	MOVUPS X0, 0(DI)

idone:
	RET

// func sum32SSE(dst, a, b *float32, blocks int)
TEXT ·sum32SSE(SB), NOSPLIT, $0-32
	MOVQ dst+0(FP), DI
	MOVQ a+8(FP), SI
	MOVQ b+16(FP), DX
	MOVQ blocks+24(FP), CX

sumloop:
	MOVUPS 0(SI), X0
	MOVUPS 16(SI), X1
	MOVUPS 0(DX), X2
	MOVUPS 16(DX), X3
	ADDPS  X2, X0
	ADDPS  X3, X1
	MOVUPS X0, 0(DI)
	MOVUPS X1, 16(DI)
	ADDQ   $32, SI
	ADDQ   $32, DX
	ADDQ   $32, DI
	DECQ   CX
	JNZ    sumloop
	RET

// func mul32SSE(dst, a, b *float32, blocks int)
TEXT ·mul32SSE(SB), NOSPLIT, $0-32
	MOVQ dst+0(FP), DI
	MOVQ a+8(FP), SI
	MOVQ b+16(FP), DX
	MOVQ blocks+24(FP), CX

mulloop:
	MOVUPS 0(SI), X0
	MOVUPS 16(SI), X1
	MOVUPS 0(DX), X2
	MOVUPS 16(DX), X3
	MULPS  X2, X0
	MULPS  X3, X1
	MOVUPS X0, 0(DI)
	MOVUPS X1, 16(DI)
	ADDQ   $32, SI
	ADDQ   $32, DX
	ADDQ   $32, DI
	DECQ   CX
	JNZ    mulloop
	RET
