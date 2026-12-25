//go:build amd64 && !purego

#include "textflag.h"

// Four rotations per pass. Products are rounded before they are added
// (MULPS then ADDPS/SUBPS).

// func imdctPreSSE(fout *float32, x *float32, trig *float32, bitrev *int, n4, blocks int)
TEXT ·imdctPreSSE(SB), NOSPLIT, $0-48
	MOVQ fout+0(FP), DI
	MOVQ x+8(FP), SI
	MOVQ trig+16(FP), R8
	MOVQ bitrev+24(FP), R9
	MOVQ n4+32(FP), DX
	MOVQ blocks+40(FP), CX
	// R10: x[2n4-8-2i] (backward window), R11: trig[n4+i]
	LEAQ -32(SI)(DX*8), R10
	LEAQ (R8)(DX*4), R11

preloop:
	// xp1 = x[2i], x[2i+2], x[2i+4], x[2i+6]
	MOVUPS 0(SI), X0
	MOVUPS 16(SI), X2
	SHUFPS $0x88, X2, X0
	// xp2 = x[2n4-1-2i], x[2n4-3-2i], ... (odd slots of the window, reversed)
	MOVUPS 0(R10), X4
	MOVUPS 16(R10), X5
	SHUFPS $0xDD, X5, X4
	SHUFPS $0x1B, X4, X4

	MOVUPS (R8), X6  // t0
	MOVUPS (R11), X7 // t1
	MOVAPS X4, X8    // yr = xp2*t0 + xp1*t1
	MULPS  X6, X8
	MOVAPS X0, X9
	MULPS  X7, X9
	ADDPS  X9, X8
	MOVAPS X0, X9    // yi = xp1*t0 - xp2*t1
	MULPS  X6, X9
	MOVAPS X4, X10
	MULPS  X7, X10
	SUBPS  X10, X9

	MOVAPS   X9, X10 // (yi, yr) pairs
	UNPCKLPS X8, X10
	MOVAPS   X9, X11
	UNPCKHPS X8, X11
	MOVQ     0(R9), AX
	MOVQ     X10, (DI)(AX*8)
	MOVQ     8(R9), AX
	MOVHPS   X10, (DI)(AX*8)
	MOVQ     16(R9), AX
	MOVQ     X11, (DI)(AX*8)
	MOVQ     24(R9), AX
	MOVHPS   X11, (DI)(AX*8)

	ADDQ $32, SI
	SUBQ $32, R10
	ADDQ $16, R8
	ADDQ $16, R11
	ADDQ $32, R9
	DECQ CX
	JNZ  preloop
	RET

// func imdctPostSSE(buf *float32, fout, trig *float32, n4, from, blocks int)
TEXT ·imdctPostSSE(SB), NOSPLIT, $0-48
	MOVQ buf+0(FP), DI
	MOVQ fout+8(FP), SI
	MOVQ trig+16(FP), R8
	MOVQ n4+24(FP), DX
	MOVQ from+32(FP), AX
	MOVQ blocks+40(FP), CX
	LEAQ -32(SI)(DX*8), R9   // fout[n4-4-i]
	LEAQ (R8)(DX*4), R10     // trig[n4+i]
	LEAQ -16(R8)(DX*4), R11  // trig[n4-4-i]
	LEAQ -16(R8)(DX*8), R12  // trig[2n4-4-i]
	LEAQ -32(DI)(DX*8), R13 // buf[2n4-8-2i]
	LEAQ (SI)(AX*8), SI
	LEAQ (R8)(AX*4), R8
	LEAQ (R10)(AX*4), R10
	LEAQ (DI)(AX*8), DI
	NEGQ AX
	LEAQ (R9)(AX*8), R9
	LEAQ (R11)(AX*4), R11
	LEAQ (R12)(AX*4), R12
	LEAQ (R13)(AX*8), R13

postloop:
	// Forward: fout[i..i+3], re = .i, im = .r
	MOVUPS 0(SI), X0
	MOVUPS 16(SI), X2
	MOVAPS X0, X1
	SHUFPS $0x88, X2, X0
	SHUFPS $0xDD, X2, X1
	MOVUPS (R8), X2
	MOVUPS (R10), X3
	MOVAPS X1, X4 // yr = re*t0 + im*t1
	MULPS  X2, X4
	MOVAPS X0, X5
	MULPS  X3, X5
	ADDPS  X5, X4
	MOVAPS X1, X5 // yi = re*t1 - im*t0
	MULPS  X3, X5
	MOVAPS X0, X6
	MULPS  X2, X6
	SUBPS  X6, X5

	// Backward: fout[k1-3..k1] reversed to lanes i..i+3
	MOVUPS 0(R9), X6
	MOVUPS 16(R9), X2
	MOVAPS X6, X7
	SHUFPS $0x88, X2, X6
	SHUFPS $0xDD, X2, X7
	SHUFPS $0x1B, X6, X6
	SHUFPS $0x1B, X7, X7
	MOVUPS (R11), X8
	SHUFPS $0x1B, X8, X8
	MOVUPS (R12), X9
	SHUFPS $0x1B, X9, X9
	MOVAPS X7, X10 // yr2 = re*t0' + im*t1'
	MULPS  X8, X10
	MOVAPS X6, X11
	MULPS  X9, X11
	ADDPS  X11, X10
	MOVAPS X7, X11 // yi2 = re*t1' - im*t0'
	MULPS  X9, X11
	MOVAPS X6, X12
	MULPS  X8, X12
	SUBPS  X12, X11

	// buf[2i..2i+7] = yr0, yi2_0, yr1, yi2_1, ...
	MOVAPS   X4, X12
	UNPCKLPS X11, X12
	MOVAPS   X4, X13
	UNPCKHPS X11, X13
	MOVUPS   X12, 0(DI)
	MOVUPS   X13, 16(DI)

	// buf[2n4-8-2i..] = yr2_3, yi_3, yr2_2, yi_2, ..., yr2_0, yi_0
	SHUFPS   $0x1B, X10, X10
	SHUFPS   $0x1B, X5, X5
	MOVAPS   X10, X12
	UNPCKLPS X5, X12
	MOVAPS   X10, X13
	UNPCKHPS X5, X13
	MOVUPS   X12, 0(R13)
	MOVUPS   X13, 16(R13)

	ADDQ $32, SI
	SUBQ $32, R9
	ADDQ $16, R8
	ADDQ $16, R10
	SUBQ $16, R11
	SUBQ $16, R12
	ADDQ $32, DI
	SUBQ $32, R13
	DECQ CX
	JNZ  postloop
	RET

// func tdacWindowSSE(buf, w *float32, n, blocks int)
TEXT ·tdacWindowSSE(SB), NOSPLIT, $0-32
	MOVQ buf+0(FP), DI
	MOVQ w+8(FP), SI
	MOVQ n+16(FP), DX
	MOVQ blocks+24(FP), CX
	LEAQ -16(DI)(DX*4), R8
	LEAQ -16(SI)(DX*4), R9

tdacloop:
	MOVUPS (DI), X0      // x2
	MOVUPS (R8), X1
	SHUFPS $0x1B, X1, X1 // x1
	MOVUPS (SI), X2      // wi
	MOVUPS (R9), X3
	SHUFPS $0x1B, X3, X3 // wj
	MOVAPS X0, X4
	MULPS  X3, X4
	MOVAPS X1, X5
	MULPS  X2, X5
	SUBPS  X5, X4
	MULPS  X2, X0
	MULPS  X3, X1
	ADDPS  X1, X0
	SHUFPS $0x1B, X0, X0
	MOVUPS X4, (DI)
	MOVUPS X0, (R8)
	ADDQ   $16, DI
	ADDQ   $16, SI
	SUBQ   $16, R8
	SUBQ   $16, R9
	DECQ   CX
	JNZ    tdacloop
	RET

// func mdctPreSSE(fout, f, trig *float32, bitrev *int, n4, blocks int, scale float32)
TEXT ·mdctPreSSE(SB), NOSPLIT, $0-52
	MOVQ   fout+0(FP), DI
	MOVQ   f+8(FP), SI
	MOVQ   trig+16(FP), R8
	MOVQ   bitrev+24(FP), R9
	MOVQ   n4+32(FP), DX
	MOVQ   blocks+40(FP), CX
	MOVSS  scale+48(FP), X12
	SHUFPS $0, X12, X12
	LEAQ   (R8)(DX*4), R11 // trig[n4+i]

fpreloop:
	MOVUPS 0(SI), X0
	MOVUPS 16(SI), X2
	MOVAPS X0, X1
	SHUFPS $0x88, X2, X0 // re
	SHUFPS $0xDD, X2, X1 // im
	MOVUPS (R8), X6      // t0
	MOVUPS (R11), X7     // t1
	MOVAPS X0, X8        // yr = re*t0 - im*t1
	MULPS  X6, X8
	MOVAPS X1, X9
	MULPS  X7, X9
	SUBPS  X9, X8
	MULPS  X6, X1        // yi = im*t0 + re*t1
	MULPS  X7, X0
	ADDPS  X0, X1
	MULPS  X12, X8
	MULPS  X12, X1

	MOVAPS   X8, X10 // (yr, yi) pairs
	UNPCKLPS X1, X10
	UNPCKHPS X1, X8
	MOVQ     0(R9), AX
	MOVLPS   X10, (DI)(AX*8)
	MOVQ     8(R9), AX
	MOVHPS   X10, (DI)(AX*8)
	MOVQ     16(R9), AX
	MOVLPS   X8, (DI)(AX*8)
	MOVQ     24(R9), AX
	MOVHPS   X8, (DI)(AX*8)

	ADDQ $32, SI
	ADDQ $16, R8
	ADDQ $16, R11
	ADDQ $32, R9
	DECQ CX
	JNZ  fpreloop
	RET

// func mdctPostSSE(out, fout, trig *float32, n4, blocks int)
TEXT ·mdctPostSSE(SB), NOSPLIT, $0-40
	MOVQ out+0(FP), DI
	MOVQ fout+8(FP), SI
	MOVQ trig+16(FP), R8
	MOVQ n4+24(FP), DX
	MOVQ blocks+32(FP), CX
	LEAQ -32(SI)(DX*8), R9  // fout[n4-4-i]
	LEAQ (R8)(DX*4), R10    // trig[n4+i]
	LEAQ -16(R8)(DX*4), R11 // trig[n4-4-i]
	LEAQ -16(R8)(DX*8), R12 // trig[2n4-4-i]
	LEAQ -32(DI)(DX*8), R13 // out[2n4-8-2i]

fpostloop:
	// Low end: k = i..i+3
	MOVUPS 0(SI), X0
	MOVUPS 16(SI), X2
	MOVAPS X0, X1
	SHUFPS $0x88, X2, X0 // fr
	SHUFPS $0xDD, X2, X1 // fi
	MOVUPS (R8), X2      // t0
	MOVUPS (R10), X3     // t1
	MOVAPS X1, X4        // yr = fi*t1 - fr*t0
	MULPS  X3, X4
	MOVAPS X0, X5
	MULPS  X2, X5
	SUBPS  X5, X4
	MULPS  X3, X0        // yi = fr*t1 + fi*t0
	MULPS  X2, X1
	ADDPS  X1, X0

	// High end: k = n4-4-i..n4-1-i
	MOVUPS 0(R9), X6
	MOVUPS 16(R9), X2
	MOVAPS X6, X7
	SHUFPS $0x88, X2, X6 // fr
	SHUFPS $0xDD, X2, X7 // fi
	MOVUPS (R11), X2     // t0
	MOVUPS (R12), X3     // t1
	MOVAPS X7, X8        // yr
	MULPS  X3, X8
	MOVAPS X6, X5
	MULPS  X2, X5
	SUBPS  X5, X8
	MULPS  X3, X6        // yi
	MULPS  X2, X7
	ADDPS  X7, X6

	// yi of one end interleaves, reversed, with yr of the other.
	SHUFPS   $0x1B, X6, X6
	SHUFPS   $0x1B, X0, X0
	MOVAPS   X4, X5
	UNPCKLPS X6, X4
	UNPCKHPS X6, X5
	MOVUPS   X4, 0(DI)
	MOVUPS   X5, 16(DI)
	MOVAPS   X8, X5
	UNPCKLPS X0, X8
	UNPCKHPS X0, X5
	MOVUPS   X8, 0(R13)
	MOVUPS   X5, 16(R13)

	ADDQ $32, SI
	SUBQ $32, R9
	ADDQ $16, R8
	ADDQ $16, R10
	SUBQ $16, R11
	SUBQ $16, R12
	ADDQ $32, DI
	SUBQ $32, R13
	DECQ CX
	JNZ  fpostloop
	RET

// FORWARD4 loads p[0], p[2], p[4], p[6].
#define FORWARD4(p, x) \
	VMOVUPS (p), x \
	VSHUFPS $0x88, 16(p), x, x

// BACKWARD4 loads p[7], p[5], p[3], p[1].
#define BACKWARD4(p, x) \
	VMOVUPS 16(p), x \
	VSHUFPS $0x77, (p), x, x

// FOLDLOAD loads a, c and w1 forwards and b, d and w2 backwards.
#define FOLDLOAD \
	FORWARD4(AX, X0) \
	BACKWARD4(BX, X1) \
	FORWARD4(CX, X2) \
	BACKWARD4(DX, X3) \
	FORWARD4(R8, X4) \
	BACKWARD4(R9, X5)

// FOLDSTORE stores the pairs re, im.
#define FOLDSTORE(re, im) \
	VUNPCKLPS im, re, X6 \
	VUNPCKHPS im, re, X7 \
	VMOVUPS   X6, 0(DI) \
	VMOVUPS   X7, 16(DI)

// func mdctFoldHeadAVX(f, a, b, c, d, w1, w2 *float32)
// re = a*w2 + b*w1, im = c*w1 - d*w2
TEXT ·mdctFoldHeadAVX(SB), NOSPLIT, $0-56
	MOVQ f+0(FP), DI
	MOVQ a+8(FP), AX
	MOVQ b+16(FP), BX
	MOVQ c+24(FP), CX
	MOVQ d+32(FP), DX
	MOVQ w1+40(FP), R8
	MOVQ w2+48(FP), R9
	FOLDLOAD
	VMULPS X5, X0, X0
	VMULPS X4, X1, X1
	VADDPS X1, X0, X0
	VMULPS X4, X2, X2
	VMULPS X5, X3, X3
	VSUBPS X3, X2, X2
	FOLDSTORE(X0, X2)
	RET

// func mdctFoldTailAVX(f, a, b, c, d, w1, w2 *float32)
// re = -a*w1 + b*w2, im = c*w2 + d*w1
TEXT ·mdctFoldTailAVX(SB), NOSPLIT, $0-56
	MOVQ f+0(FP), DI
	MOVQ a+8(FP), AX
	MOVQ b+16(FP), BX
	MOVQ c+24(FP), CX
	MOVQ d+32(FP), DX
	MOVQ w1+40(FP), R8
	MOVQ w2+48(FP), R9
	FOLDLOAD
	VMULPS X4, X0, X0
	VMULPS X5, X1, X1
	VSUBPS X0, X1, X1
	VMULPS X5, X2, X2
	VMULPS X4, X3, X3
	VADDPS X3, X2, X2
	FOLDSTORE(X1, X2)
	RET

// func mdctFoldMidAVX(f, a, b *float32, blocks int)
TEXT ·mdctFoldMidAVX(SB), NOSPLIT, $0-32
	MOVQ f+0(FP), DI
	MOVQ a+8(FP), AX
	MOVQ b+16(FP), BX
	MOVQ blocks+24(FP), R10

midloop:
	FORWARD4(AX, X2)
	BACKWARD4(BX, X1)
	FOLDSTORE(X1, X2)
	ADDQ $32, AX
	SUBQ $32, BX
	ADDQ $32, DI
	DECQ R10
	JNZ  midloop
	RET
