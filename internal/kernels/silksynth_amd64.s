//go:build amd64 && !purego

#include "textflag.h"

DATA synthFarBias<>+0(SB)/4, $0x04000000
DATA synthFarBias<>+4(SB)/4, $0x04000000
DATA synthFarBias<>+8(SB)/4, $0x04000000
DATA synthFarBias<>+12(SB)/4, $0x04000000
GLOBL synthFarBias<>(SB), RODATA|NOPTR, $16

DATA synthResBias<>+0(SB)/4, $0x40000000
DATA synthResBias<>+4(SB)/4, $0x40000000
DATA synthResBias<>+8(SB)/4, $0x40000000
DATA synthResBias<>+12(SB)/4, $0x40000000
GLOBL synthResBias<>(SB), RODATA|NOPTR, $16

DATA synthRange<>+0(SB)/4, $0xF8000000
DATA synthRange<>+4(SB)/4, $0xF8000000
DATA synthRange<>+8(SB)/4, $0xF8000000
DATA synthRange<>+12(SB)/4, $0xF8000000
GLOBL synthRange<>(SB), RODATA|NOPTR, $16

// The filter is laid out on the stack as taps[k] = a[k]<<16, 64 bits each and
// zero past the end, so that SMULWB(x, a[k]) is the high half of the 64-bit
// product x*taps[k], and the taps of one input sample for four consecutive
// outputs are one unaligned load.
#define TAP(k) (32+8*(k))(SP)

// FAR adds the terms of sample s[i-3-q] to the four outputs of a block.
#define FAR(q) \
	VPBROADCASTD (-4*(3+q))(SI), Y1 \
	VPMULDQ      TAP(2+q), Y1, Y1 \
	VPADDD       Y1, Y0, Y0

// TERM sets d to the term of the sample in y (sign-extended) with tap k.
#define TERM(y, k, d) \
	MOVQ  y, d       \
	IMULQ TAP(k), d  \
	SARQ  $32, d

// OUTPUT finishes output j in y: 16 times the terms in AX, the constant part
// in memory, and 16 times the term of the newest sample, prev, which goes in
// last. It leaves for the reference loop when y is outside [-1<<30, 1<<30).
#define OUTPUT(j, prev, y) \
	SHLQ    $4, AX               \
	MOVLQSX (4*j)(SP), DX        \
	ADDQ    DX, AX               \
	TERM(prev, 0, y)             \
	SHLQ    $4, y                \
	ADDQ    AX, y                \
	LEAQ    0x40000000(y), DX    \
	TESTQ   $-0x80000000, DX     \
	JNE     synthdone

// func lpcSynthAVX2(s, res *int32, a *[16]int16, order, blocks int) int
//
// BX and CX are the outputs i-2 and i-1 before a block of outputs i to i+3,
// R9 to R12 those of the block. The terms of samples i-3 and older come from
// the vector unit, as do those of i-2 and i-1 for the last two outputs; the
// others would arrive too late from there. From output to output the chain is
// one multiply, two shifts and an addition.
//
// The scalar sums are 64 bits wide. With far the wrapped sum of the vector
// terms (order>>1 included), an output is y = res + 16*(far + near), and
// far+near is congruent to the wrapping sum of the reference. The checks
// that |far| <= 1<<26, |res| <= 1<<30 and |y| <= 1<<30 keep res + 16*far
// inside int32 and 16*(far+near) = y-res below 1<<31 in magnitude. So
// far+near equals the reference's sum and neither of its saturations acts.
TEXT ·lpcSynthAVX2(SB), NOSPLIT, $192-48
	MOVQ         s+0(FP), SI
	MOVQ         res+8(FP), DI
	MOVQ         a+16(FP), R8
	MOVQ         blocks+32(FP), R13
	VPMOVSXWQ    0(R8), Y0
	VPMOVSXWQ    8(R8), Y1
	VPMOVSXWQ    16(R8), Y2
	VPMOVSXWQ    24(R8), Y3
	VPSLLQ       $16, Y0, Y0
	VPSLLQ       $16, Y1, Y1
	VPSLLQ       $16, Y2, Y2
	VPSLLQ       $16, Y3, Y3
	VPXOR        X4, X4, X4
	VMOVDQU      Y0, TAP(0)
	VMOVDQU      Y1, TAP(4)
	VMOVDQU      Y2, TAP(8)
	VMOVDQU      Y3, TAP(12)
	VMOVDQU      Y4, TAP(16)
	// Y7 = order>>1 in the high halves.
	MOVQ         order+24(FP), R8
	MOVQ         R8, AX
	SHRQ         $1, AX
	SHLQ         $32, AX
	MOVQ         AX, X7
	VPBROADCASTQ X7, Y7
	VMOVDQU      synthFarBias<>(SB), X6
	VMOVDQU      synthResBias<>(SB), X5
	VMOVDQU      synthRange<>(SB), X4
	MOVLQSX      -8(SI), BX
	MOVLQSX      -4(SI), CX

synthblock:
	VMOVDQA Y7, Y0
	CMPQ    R8, $10
	JLE     synthrows8
	FAR(13)
	FAR(12)
	FAR(11)
	FAR(10)
	FAR(9)
	FAR(8)

synthrows8:
	FAR(7)
	FAR(6)
	FAR(5)
	FAR(4)
	FAR(3)
	FAR(2)
	FAR(1)
	FAR(0)
	// X0 = far, checked with res, then res + 16*far on the stack.
	VEXTRACTI128 $1, Y0, X1
	VSHUFPS      $0xDD, X1, X0, X0
	VMOVDQU      (DI), X2
	VPADDD       X6, X0, X1
	VPADDD       X5, X2, X3
	VPSRLD       $4, X3, X3
	VPOR         X3, X1, X1
	VPTEST       X4, X1
	JNE          synthdone
	VPSLLD       $4, X0, X0
	VPADDD       X2, X0, X0
	VMOVDQU      X0, 0(SP)
	// The terms of samples i-2 and i-1 for outputs i+2 and i+3.
	VPBROADCASTD -8(SI), X1
	VPBROADCASTD -4(SI), X2
	VPMULDQ      TAP(3), X1, X1
	VPMULDQ      TAP(2), X2, X2
	VPADDD       X2, X1, X1
	VMOVDQU      X1, 16(SP)

	TERM(BX, 1, AX)
	OUTPUT(0, CX, R9)

	TERM(BX, 2, AX)
	TERM(CX, 1, DX)
	ADDQ DX, AX
	OUTPUT(1, R9, R10)

	TERM(R9, 1, AX)
	MOVLQSX 20(SP), DX
	ADDQ    DX, AX
	OUTPUT(2, R10, R11)

	TERM(R9, 2, AX)
	TERM(R10, 1, DX)
	ADDQ    DX, AX
	MOVLQSX 28(SP), DX
	ADDQ    DX, AX
	OUTPUT(3, R11, R12)

	// Nothing of a block is stored before it is known to be exact, as res
	// may be s.
	MOVL R9, 0(SI)
	MOVL R10, 4(SI)
	MOVL R11, 8(SI)
	MOVL R12, 12(SI)
	MOVQ R11, BX
	MOVQ R12, CX
	ADDQ $16, SI
	ADDQ $16, DI
	DECQ R13
	JNZ  synthblock

synthdone:
	VZEROUPPER
	MOVQ blocks+32(FP), AX
	SUBQ R13, AX
	MOVQ AX, ret+40(FP)
	RET
