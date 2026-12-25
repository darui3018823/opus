//go:build amd64 && !purego

#include "textflag.h"

DATA i16Scale<>+0(SB)/4, $0x38000000 // 1/32768
DATA i16Scale<>+4(SB)/4, $0x38000000
DATA i16Scale<>+8(SB)/4, $0x38000000
DATA i16Scale<>+12(SB)/4, $0x38000000
GLOBL i16Scale<>(SB), RODATA|NOPTR, $16

DATA f32Abs<>+0(SB)/4, $0x7fffffff
DATA f32Abs<>+4(SB)/4, $0x7fffffff
DATA f32Abs<>+8(SB)/4, $0x7fffffff
DATA f32Abs<>+12(SB)/4, $0x7fffffff
GLOBL f32Abs<>(SB), RODATA|NOPTR, $16

DATA f32One<>+0(SB)/4, $0x3f800000
DATA f32One<>+4(SB)/4, $0x3f800000
DATA f32One<>+8(SB)/4, $0x3f800000
DATA f32One<>+12(SB)/4, $0x3f800000
GLOBL f32One<>(SB), RODATA|NOPTR, $16

// STORE8 widens the eight int16 lanes of x to float32/32768 at 0..31(ptr);
// each lane is unpacked into the high half and shifted down to sign-extend.
#define STORE8(x, tmp, off0, off1, ptr) \
	PUNPCKHWL x, tmp    \
	PUNPCKLWL x, x      \
	PSRAL     $16, tmp  \
	PSRAL     $16, x    \
	CVTPL2PS  tmp, tmp  \
	CVTPL2PS  x, x      \
	MULPS     X7, tmp   \
	MULPS     X7, x     \
	MOVUPS    x, off0(ptr) \
	MOVUPS    tmp, off1(ptr)

// func i16ToF32SSE2(dst *float32, src *int16, blocks int)
TEXT ·i16ToF32SSE2(SB), NOSPLIT, $0-24
	MOVQ   dst+0(FP), DI
	MOVQ   src+8(FP), SI
	MOVQ   blocks+16(FP), CX
	MOVUPS i16Scale<>(SB), X7

widenloop:
	MOVOU (SI), X0
	STORE8(X0, X1, 0, 16, DI)
	ADDQ  $16, SI
	ADDQ  $32, DI
	DECQ  CX
	JNZ   widenloop
	RET

// func interleaveI16SSE2(dst *float32, l, r *int16, blocks int)
TEXT ·interleaveI16SSE2(SB), NOSPLIT, $0-32
	MOVQ   dst+0(FP), DI
	MOVQ   l+8(FP), SI
	MOVQ   r+16(FP), DX
	MOVQ   blocks+24(FP), CX
	MOVUPS i16Scale<>(SB), X7

interloop:
	MOVOU     (SI), X0
	MOVOU     (DX), X1
	MOVOA     X0, X2
	PUNPCKLWL X1, X0
	PUNPCKHWL X1, X2
	STORE8(X0, X3, 0, 16, DI)
	STORE8(X2, X4, 32, 48, DI)
	ADDQ      $16, SI
	ADDQ      $16, DX
	ADDQ      $64, DI
	DECQ      CX
	JNZ       interloop
	RET

// func withinUnitSSE2(x *float32, blocks int) bool
// A lane passes when |x| <= 1; the compare is false for NaN.
TEXT ·withinUnitSSE2(SB), NOSPLIT, $0-17
	MOVQ   x+0(FP), SI
	MOVQ   blocks+8(FP), CX
	MOVUPS f32Abs<>(SB), X6
	MOVUPS f32One<>(SB), X7

unitloop:
	MOVUPS   0(SI), X0
	MOVUPS   16(SI), X1
	MOVUPS   32(SI), X2
	MOVUPS   48(SI), X3
	ANDPS    X6, X0
	ANDPS    X6, X1
	ANDPS    X6, X2
	ANDPS    X6, X3
	CMPPS    X7, X0, $2
	CMPPS    X7, X1, $2
	CMPPS    X7, X2, $2
	CMPPS    X7, X3, $2
	ANDPS    X1, X0
	ANDPS    X3, X2
	ANDPS    X2, X0
	MOVMSKPS X0, AX
	CMPL     AX, $15
	JNE      unitfail
	ADDQ     $64, SI
	DECQ     CX
	JNZ      unitloop
	MOVB     $1, ret+16(FP)
	RET

unitfail:
	MOVB $0, ret+16(FP)
	RET

// func interleavePCM16SSE2(dst, l, r *int16, blocks int)
TEXT ·interleavePCM16SSE2(SB), NOSPLIT, $0-32
	MOVQ dst+0(FP), DI
	MOVQ l+8(FP), SI
	MOVQ r+16(FP), DX
	MOVQ blocks+24(FP), CX

pcmloop:
	MOVOU     (SI), X0
	MOVOU     16(SI), X1
	MOVOU     (DX), X2
	MOVOU     16(DX), X3
	MOVOA     X0, X4
	MOVOA     X1, X5
	PUNPCKLWL X2, X0
	PUNPCKHWL X2, X4
	PUNPCKLWL X3, X1
	PUNPCKHWL X3, X5
	MOVOU     X0, (DI)
	MOVOU     X4, 16(DI)
	MOVOU     X1, 32(DI)
	MOVOU     X5, 48(DI)
	ADDQ      $32, SI
	ADDQ      $32, DX
	ADDQ      $64, DI
	DECQ      CX
	JNZ       pcmloop
	RET

// func addF32SSE(dst, src *float32, blocks int)
TEXT ·addF32SSE(SB), NOSPLIT, $0-24
	MOVQ dst+0(FP), DI
	MOVQ src+8(FP), SI
	MOVQ blocks+16(FP), CX

addloop:
	MOVUPS (DI), X0
	MOVUPS 16(DI), X1
	MOVUPS 32(DI), X2
	MOVUPS 48(DI), X3
	MOVUPS (SI), X4
	MOVUPS 16(SI), X5
	MOVUPS 32(SI), X6
	MOVUPS 48(SI), X7
	ADDPS  X4, X0
	ADDPS  X5, X1
	ADDPS  X6, X2
	ADDPS  X7, X3
	MOVUPS X0, (DI)
	MOVUPS X1, 16(DI)
	MOVUPS X2, 32(DI)
	MOVUPS X3, 48(DI)
	ADDQ   $64, SI
	ADDQ   $64, DI
	DECQ   CX
	JNZ    addloop
	RET
