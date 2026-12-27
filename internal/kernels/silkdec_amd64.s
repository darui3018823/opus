//go:build amd64 && !purego

#include "textflag.h"

DATA silkExcAdj<>+0(SB)/4, $1280
GLOBL silkExcAdj<>(SB), RODATA|NOPTR, $4

// func silkExcitationAVX2(exc *int32, pulses *int16, offsetQ14 int32, seed *int32, lcg *[3][8]uint32, n int)
//
// With u the seed before a block of eight pulses p, a the multiplier and the
// increments left out, the seed after step k is a^(k+1)*u + Σ_{j<k} a^(k-j)*p[j],
// and p[k] is added to it after its use. With q[k] = Σ_{j<=k} a^(k-j)*p[j],
// built by doubling, that sum is q[k]-p[k], and the seed after the block is
// the one of step 7 plus p[7]. All of it is exact modulo 1<<32.
TEXT ·silkExcitationAVX2(SB), NOSPLIT, $0-48
	MOVQ         exc+0(FP), DI
	MOVQ         pulses+8(FP), SI
	MOVL         offsetQ14+16(FP), AX
	MOVQ         AX, X14
	VPBROADCASTD X14, Y14
	MOVQ         seed+24(FP), R8
	MOVQ         lcg+32(FP), R9
	MOVQ         n+40(FP), CX
	VMOVDQU      0(R9), Y13          // a^(k+1)
	VMOVDQU      32(R9), Y12         // increments
	VPBROADCASTD 64(R9), Y11         // a
	VPBROADCASTD 68(R9), Y10         // a^2
	VPBROADCASTD 72(R9), Y9          // a^4
	VPBROADCASTD silkExcAdj<>(SB), Y8
	VPBROADCASTD (R8), Y7            // u

excloop:
	VPMOVSXWD    (SI), Y0
	// q: add a times the element below, then a^2 times the one two below,
	// then a^4 times the one four below. Y6 = the low half moved up.
	VPERM2I128   $0x08, Y0, Y0, Y6
	VPALIGNR     $12, Y6, Y0, Y1
	VPMULLD      Y11, Y1, Y1
	VPADDD       Y0, Y1, Y1
	VPERM2I128   $0x08, Y1, Y1, Y6
	VPALIGNR     $8, Y6, Y1, Y2
	VPMULLD      Y10, Y2, Y2
	VPADDD       Y1, Y2, Y2
	VPERM2I128   $0x08, Y2, Y2, Y3
	VPMULLD      Y9, Y3, Y3
	VPADDD       Y2, Y3, Y3
	// Y4 = the seeds after their pulse is added.
	VPMULLD      Y13, Y7, Y4
	VPADDD       Y12, Y4, Y4
	VPADDD       Y3, Y4, Y4
	VEXTRACTI128 $1, Y4, X7
	VPSHUFD      $0xFF, X7, X7
	VPBROADCASTD X7, Y7
	// The excitation, negated where the seed was negative.
	VPSUBD       Y0, Y4, Y4
	VPSRAD       $31, Y4, Y4
	VPSLLD       $14, Y0, Y1
	VPSIGND      Y0, Y8, Y2
	VPSUBD       Y2, Y1, Y1
	VPADDD       Y14, Y1, Y1
	VPXOR        Y4, Y1, Y1
	VPSUBD       Y4, Y1, Y1
	VMOVDQU      Y1, (DI)
	ADDQ         $16, SI
	ADDQ         $32, DI
	SUBQ         $8, CX
	JNE          excloop
	MOVQ         X7, AX
	MOVL         AX, (R8)
	VZEROUPPER
	RET

// MULQ16 sets Y0 to the low halves of (a*p)>>16, using Y1.
#define MULQ16(a, p) \
	VPSRLQ   $32, a, Y1         \
	VPSRLQ   $32, p, Y0         \
	VPMULDQ  Y0, Y1, Y1         \
	VPMULDQ  p, a, Y0           \
	VPSRLQ   $16, Y0, Y0        \
	VPSLLQ   $16, Y1, Y1        \
	VPBLENDD $0xAA, Y1, Y0, Y0

// The predictor steps of the first eight outputs, and eight steps.
DATA stereoSteps<>+0(SB)/8, $0x0000000200000001
DATA stereoSteps<>+8(SB)/8, $0x0000000400000003
DATA stereoSteps<>+16(SB)/8, $0x0000000600000005
DATA stereoSteps<>+24(SB)/8, $0x0000000800000007
GLOBL stereoSteps<>(SB), RODATA|NOPTR, $32

// func stereoMSToLRAVX2(left, right, mid, side *int16, predQ13, deltaQ13 *[2]int32, n int)
TEXT ·stereoMSToLRAVX2(SB), NOSPLIT, $0-56
	MOVQ         left+0(FP), DI
	MOVQ         right+8(FP), R8
	MOVQ         mid+16(FP), SI
	MOVQ         side+24(FP), R9
	MOVQ         predQ13+32(FP), R10
	MOVQ         deltaQ13+40(FP), R11
	MOVQ         n+48(FP), CX
	VPBROADCASTD 0(R11), Y14
	VPBROADCASTD 4(R11), Y15
	VPBROADCASTD 0(R10), Y12
	VPBROADCASTD 4(R10), Y13
	VPMULLD      stereoSteps<>(SB), Y14, Y0
	VPMULLD      stereoSteps<>(SB), Y15, Y1
	VPADDD       Y0, Y12, Y12        // the predictors
	VPADDD       Y1, Y13, Y13
	VPSLLD       $3, Y14, Y14        // their advance per block
	VPSLLD       $3, Y15, Y15
	VPCMPEQD     Y11, Y11, Y11

msloop:
	VPMOVSXWD    2(SI), Y5           // mid
	VPMOVSXWD    0(SI), Y2
	VPMOVSXWD    4(SI), Y3
	VPMOVSXWD    2(R9), Y4           // side
	VPADDD       Y3, Y2, Y2
	VPADDD       Y5, Y2, Y2
	VPADDD       Y5, Y2, Y2
	VPSLLD       $9, Y2, Y2
	VPSLLD       $8, Y4, Y4
	MULQ16(Y2, Y12)
	VPADDD       Y0, Y4, Y4
	VPSLLD       $11, Y5, Y5
	MULQ16(Y5, Y13)
	VPADDD       Y0, Y4, Y4
	VPSRAD       $7, Y4, Y4
	VPSUBD       Y11, Y4, Y4
	VPSRAD       $1, Y4, Y4
	VEXTRACTI128 $1, Y4, X3
	VPACKSSDW    X3, X4, X4
	VMOVDQU      2(SI), X5
	VPADDSW      X4, X5, X0
	VPSUBSW      X4, X5, X1
	VMOVDQU      X0, (DI)
	VMOVDQU      X1, (R8)
	VPADDD       Y14, Y12, Y12
	VPADDD       Y15, Y13, Y13
	ADDQ         $16, SI
	ADDQ         $16, R9
	ADDQ         $16, DI
	ADDQ         $16, R8
	SUBQ         $8, CX
	JNE          msloop
	VZEROUPPER
	RET
