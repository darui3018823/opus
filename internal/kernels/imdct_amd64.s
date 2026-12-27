//go:build amd64 && !purego

#include "textflag.h"

// The backward MDCT's rotations, eight at a time. The registers hold the
// values of i..i+7 in the order 0 1 4 5 2 3 6 7, in which VSHUFPS and
// VUNPCKxPS split and join pairs without crossing the 128-bit halves; the
// twiddles are brought into it by PAIRS. Reversing a register in that order
// (REV) gives the same order for the reversed values.

#define PAIRS $0xD8

DATA imdctRev<>+0(SB)/8, $0x0000000600000007
DATA imdctRev<>+8(SB)/8, $0x0000000400000005
DATA imdctRev<>+16(SB)/8, $0x0000000200000003
DATA imdctRev<>+24(SB)/8, $0x0000000000000001
GLOBL imdctRev<>(SB), RODATA|NOPTR, $32

// func imdctPreAVX2(fout, x, trig *float32, bitrev *int, n4, blocks int)
TEXT ·imdctPreAVX2(SB), NOSPLIT, $0-48
	MOVQ    fout+0(FP), DI
	MOVQ    x+8(FP), SI
	MOVQ    trig+16(FP), R8
	MOVQ    bitrev+24(FP), R9
	MOVQ    n4+32(FP), DX
	MOVQ    blocks+40(FP), CX
	LEAQ    -64(SI)(DX*8), R10 // x[2n4-16-2i]
	LEAQ    (R8)(DX*4), R11    // trig[n4+i]
	VMOVDQU imdctRev<>(SB), Y15

pre8:
	VMOVUPS 0(SI), Y0
	VSHUFPS $0x88, 32(SI), Y0, Y0  // xp1
	VMOVUPS 0(R10), Y1
	VSHUFPS $0xDD, 32(R10), Y1, Y1
	VPERMPS Y1, Y15, Y1            // xp2
	VPERMPD PAIRS, (R8), Y2        // t0
	VPERMPD PAIRS, (R11), Y3       // t1
	VMULPS  Y2, Y1, Y4             // yr = xp2*t0 + xp1*t1
	VMULPS  Y3, Y0, Y5
	VADDPS  Y5, Y4, Y4
	VMULPS  Y2, Y0, Y5             // yi = xp1*t0 - xp2*t1
	VMULPS  Y3, Y1, Y6
	VSUBPS  Y6, Y5, Y5

	VUNPCKLPS    Y4, Y5, Y0        // pairs (yi, yr) of 0 1 2 3
	VUNPCKHPS    Y4, Y5, Y1        // 4 5 6 7
	VEXTRACTF128 $1, Y0, X2
	VEXTRACTF128 $1, Y1, X3
	MOVQ         0(R9), AX
	MOVQ         8(R9), BX
	VMOVLPS      X0, (DI)(AX*8)
	VMOVHPS      X0, (DI)(BX*8)
	MOVQ         16(R9), AX
	MOVQ         24(R9), BX
	VMOVLPS      X2, (DI)(AX*8)
	VMOVHPS      X2, (DI)(BX*8)
	MOVQ         32(R9), AX
	MOVQ         40(R9), BX
	VMOVLPS      X1, (DI)(AX*8)
	VMOVHPS      X1, (DI)(BX*8)
	MOVQ         48(R9), AX
	MOVQ         56(R9), BX
	VMOVLPS      X3, (DI)(AX*8)
	VMOVHPS      X3, (DI)(BX*8)

	ADDQ $64, SI
	SUBQ $64, R10
	ADDQ $32, R8
	ADDQ $32, R11
	ADDQ $64, R9
	DECQ CX
	JNZ  pre8
	VZEROUPPER
	RET

// func imdctPostAVX2(buf, fout, trig *float32, n4, blocks int)
TEXT ·imdctPostAVX2(SB), NOSPLIT, $0-40
	MOVQ    buf+0(FP), DI
	MOVQ    fout+8(FP), SI
	MOVQ    trig+16(FP), R8
	MOVQ    n4+24(FP), DX
	MOVQ    blocks+32(FP), CX
	LEAQ    -64(SI)(DX*8), R9  // fout[n4-8-i]
	LEAQ    (R8)(DX*4), R10    // trig[n4+i]
	LEAQ    -32(R8)(DX*4), R11 // trig[n4-8-i]
	LEAQ    -32(R8)(DX*8), R12 // trig[2n4-8-i]
	LEAQ    -64(DI)(DX*8), R13 // buf[2n4-16-2i]
	VMOVDQU imdctRev<>(SB), Y15

post8:
	// Forward: fout[i..i+7], re = .i, im = .r
	VMOVUPS 0(SI), Y1
	VMOVUPS 32(SI), Y2
	VSHUFPS $0x88, Y2, Y1, Y0
	VSHUFPS $0xDD, Y2, Y1, Y1
	VPERMPD PAIRS, (R8), Y2
	VPERMPD PAIRS, (R10), Y3
	VMULPS  Y2, Y1, Y4         // yr = re*t0 + im*t1
	VMULPS  Y3, Y0, Y5
	VADDPS  Y5, Y4, Y4
	VMULPS  Y3, Y1, Y5         // yi = re*t1 - im*t0
	VMULPS  Y2, Y0, Y6
	VSUBPS  Y6, Y5, Y5

	// Backward: fout[k-7..k], k = n4-1-i, by rising index
	VMOVUPS 0(R9), Y7
	VMOVUPS 32(R9), Y2
	VSHUFPS $0x88, Y2, Y7, Y6
	VSHUFPS $0xDD, Y2, Y7, Y7
	VPERMPD PAIRS, (R11), Y8
	VPERMPD PAIRS, (R12), Y9
	VMULPS  Y8, Y7, Y10        // yr2 = re*t0' + im*t1'
	VMULPS  Y9, Y6, Y11
	VADDPS  Y11, Y10, Y10
	VMULPS  Y9, Y7, Y11        // yi2 = re*t1' - im*t0'
	VMULPS  Y8, Y6, Y12
	VSUBPS  Y12, Y11, Y11

	// buf[2i..] = yr, yi2 by rising i; buf[2n4-16-2i..] = yr2, yi by falling i
	VPERMPS   Y11, Y15, Y11
	VPERMPS   Y5, Y15, Y5
	VUNPCKLPS Y11, Y4, Y0
	VUNPCKHPS Y11, Y4, Y1
	VUNPCKLPS Y5, Y10, Y2
	VUNPCKHPS Y5, Y10, Y3
	VMOVUPS   Y0, 0(DI)
	VMOVUPS   Y1, 32(DI)
	VMOVUPS   Y2, 0(R13)
	VMOVUPS   Y3, 32(R13)

	ADDQ $64, SI
	SUBQ $64, R9
	ADDQ $32, R8
	ADDQ $32, R10
	SUBQ $32, R11
	SUBQ $32, R12
	ADDQ $64, DI
	SUBQ $64, R13
	DECQ CX
	JNZ  post8
	VZEROUPPER
	RET

// func tdacWindowAVX2(buf, w *float32, n, blocks int)
TEXT ·tdacWindowAVX2(SB), NOSPLIT, $0-32
	MOVQ    buf+0(FP), DI
	MOVQ    w+8(FP), SI
	MOVQ    n+16(FP), DX
	MOVQ    blocks+24(FP), CX
	LEAQ    -32(DI)(DX*4), R8
	LEAQ    -32(SI)(DX*4), R9
	VMOVDQU imdctRev<>(SB), Y15

tdac8:
	VMOVUPS (DI), Y0           // x2
	VPERMPS (R8), Y15, Y1      // x1
	VMOVUPS (SI), Y2           // wi
	VPERMPS (R9), Y15, Y3      // wj
	VMULPS  Y3, Y0, Y4
	VMULPS  Y2, Y1, Y5
	VSUBPS  Y5, Y4, Y4
	VMULPS  Y2, Y0, Y0
	VMULPS  Y3, Y1, Y1
	VADDPS  Y1, Y0, Y0
	VPERMPS Y0, Y15, Y0
	VMOVUPS Y4, (DI)
	VMOVUPS Y0, (R8)
	ADDQ    $32, DI
	ADDQ    $32, SI
	SUBQ    $32, R8
	SUBQ    $32, R9
	DECQ    CX
	JNZ     tdac8
	VZEROUPPER
	RET
