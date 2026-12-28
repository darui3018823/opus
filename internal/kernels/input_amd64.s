//go:build amd64 && !purego

#include "textflag.h"

DATA inScale<>+0(SB)/4, $0x47000000 // 32768
GLOBL inScale<>(SB), RODATA|NOPTR, $4

// EMPH sets out to x minus the products coef*x one sample earlier; prev holds
// the products of the block before and receives this block's.
#define EMPH(x, prev, out, t) \
	VMULPS     Y15, x, t \
	VPERM2F128 $0x21, t, prev, prev \
	VPALIGNR   $12, prev, t, prev \
	VSUBPS     prev, x, out \
	VMOVAPS    t, prev

// func preEmphasisAVX2(dst *float32, src *float64, blocks int, coef float32, mem *float32)
TEXT ·preEmphasisAVX2(SB), NOSPLIT, $0-40
	MOVQ         dst+0(FP), DI
	MOVQ         src+8(FP), SI
	MOVQ         blocks+16(FP), CX
	VBROADCASTSS coef+24(FP), Y15
	MOVQ         mem+32(FP), AX
	VBROADCASTSS inScale<>(SB), Y14
	VBROADCASTSS (AX), Y13

loop1:
	VCVTPD2PSY  0(SI), X0
	VCVTPD2PSY  32(SI), X1
	VINSERTF128 $1, X1, Y0, Y0
	VMULPS      Y14, Y0, Y0
	EMPH(Y0, Y13, Y2, Y3)
	VMOVUPS     Y2, (DI)
	ADDQ        $64, SI
	ADDQ        $32, DI
	DECQ        CX
	JNZ         loop1

	VEXTRACTF128 $1, Y13, X13
	VEXTRACTPS   $3, X13, (AX)
	VZEROUPPER
	RET

// func preEmphasisStereoAVX2(left, right *float32, src *float64, blocks int, coef float32, mem *[2]float32)
TEXT ·preEmphasisStereoAVX2(SB), NOSPLIT, $0-48
	MOVQ         left+0(FP), DI
	MOVQ         right+8(FP), DX
	MOVQ         src+16(FP), SI
	MOVQ         blocks+24(FP), CX
	VBROADCASTSS coef+32(FP), Y15
	MOVQ         mem+40(FP), AX
	VBROADCASTSS inScale<>(SB), Y14
	VBROADCASTSS 0(AX), Y13
	VBROADCASTSS 4(AX), Y12

loop2:
	VCVTPD2PSY  0(SI), X0
	VCVTPD2PSY  32(SI), X1
	VCVTPD2PSY  64(SI), X2
	VCVTPD2PSY  96(SI), X3
	VINSERTF128 $1, X2, Y0, Y0
	VINSERTF128 $1, X3, Y1, Y1
	VMULPS      Y14, Y0, Y0
	VMULPS      Y14, Y1, Y1
	VSHUFPS     $0x88, Y1, Y0, Y2
	VSHUFPS     $0xDD, Y1, Y0, Y3
	EMPH(Y2, Y13, Y4, Y5)
	EMPH(Y3, Y12, Y6, Y7)
	VMOVUPS     Y4, (DI)
	VMOVUPS     Y6, (DX)
	ADDQ        $128, SI
	ADDQ        $32, DI
	ADDQ        $32, DX
	DECQ        CX
	JNZ         loop2

	VEXTRACTF128 $1, Y13, X13
	VEXTRACTF128 $1, Y12, X12
	VEXTRACTPS   $3, X13, 0(AX)
	VEXTRACTPS   $3, X12, 4(AX)
	VZEROUPPER
	RET

// func dcRejectStereoSSE2(dst, src *float64, pairs int, coef, rest, tiny float32, m *[2]float32)
TEXT ·dcRejectStereoSSE2(SB), NOSPLIT, $0-48
	MOVQ     dst+0(FP), DI
	MOVQ     src+8(FP), SI
	MOVQ     pairs+16(FP), CX
	MOVSS    coef+24(FP), X4
	MOVSS    rest+28(FP), X5
	MOVSS    tiny+32(FP), X6
	MOVQ     m+40(FP), AX
	UNPCKLPS X4, X4
	UNPCKLPS X5, X5
	UNPCKLPS X6, X6
	MOVSD    (AX), X3

dcloop:
	MOVUPD   (SI), X0
	CVTPD2PS X0, X0
	MOVAPS   X0, X1
	SUBPS    X3, X1
	CVTPS2PD X1, X1
	MOVUPD   X1, (DI)
	MULPS    X4, X0
	ADDPS    X6, X0
	MULPS    X5, X3
	ADDPS    X0, X3
	ADDQ     $16, SI
	ADDQ     $16, DI
	DECQ     CX
	JNZ      dcloop

	MOVSD X3, (AX)
	RET

// PAIRSUMS sets lo and hi to x*x, y*y, x*y, x*y for the first and the second
// pair x, y of both lanes of v.
#define PAIRSUMS(v, lo, hi, t) \
	VPERMILPS $0xB1, v, t \
	VMULPS    t, v, t \
	VMULPS    v, v, hi \
	VUNPCKLPD t, hi, lo \
	VUNPCKHPD t, hi, hi

// func stereoEnergiesAVX(src *float64, blocks int, sums *[4]float32)
TEXT ·stereoEnergiesAVX(SB), NOSPLIT, $0-24
	MOVQ   src+0(FP), SI
	MOVQ   blocks+8(FP), CX
	MOVQ   sums+16(FP), DI
	VXORPS X15, X15, X15

seloop:
	VCVTPD2PSY   0(SI), X0
	VCVTPD2PSY   32(SI), X1
	VCVTPD2PSY   64(SI), X2
	VCVTPD2PSY   96(SI), X3
	VINSERTF128  $1, X2, Y0, Y0
	VINSERTF128  $1, X3, Y1, Y1
	PAIRSUMS(Y0, Y4, Y5, Y6)
	PAIRSUMS(Y1, Y7, Y8, Y9)
	VADDPS       Y5, Y4, Y4
	VADDPS       Y7, Y4, Y4
	VADDPS       Y8, Y4, Y4
	VADDPS       X4, X15, X15
	VEXTRACTF128 $1, Y4, X4
	VADDPS       X4, X15, X15
	SUBQ         $-128, SI
	DECQ         CX
	JNZ          seloop

	VMOVUPS X15, (DI)
	VZEROUPPER
	RET

// func gain64SSE2(x *float64, blocks int, gain float32)
TEXT ·gain64SSE2(SB), NOSPLIT, $0-20
	MOVQ   x+0(FP), DI
	MOVQ   blocks+8(FP), CX
	MOVSS  gain+16(FP), X4
	SHUFPS $0, X4, X4

gainloop:
	MOVUPD   0(DI), X0
	MOVUPD   16(DI), X1
	CVTPD2PS X0, X0
	CVTPD2PS X1, X1
	MULPS    X4, X0
	MULPS    X4, X1
	CVTPS2PD X0, X0
	CVTPS2PD X1, X1
	MOVUPD   X0, 0(DI)
	MOVUPD   X1, 16(DI)
	ADDQ     $32, DI
	DECQ     CX
	JNZ      gainloop
	RET

// PAIR loads the float32 at off(AX) into the two low lanes of x.
#define PAIR(off, x) \
	MOVSS    off(AX), x \
	UNPCKLPS x, x

// func biquadStereoSSE2(dst, src *float64, pairs int, coef *[6]float32, s *[4]float32)
TEXT ·biquadStereoSSE2(SB), NOSPLIT, $0-40
	MOVQ  dst+0(FP), DI
	MOVQ  src+8(FP), SI
	MOVQ  pairs+16(FP), CX
	MOVQ  coef+24(FP), AX
	MOVQ  s+32(FP), DX
	PAIR(0, X8)   // b0
	PAIR(4, X9)   // b1
	PAIR(8, X10)  // b2
	PAIR(12, X11) // a0
	PAIR(16, X12) // a1
	PAIR(20, X13) // tiny
	MOVSD 0(DX), X6   // s0
	MOVSD 8(DX), X7   // s1

bqloop:
	MOVUPD   (SI), X0
	CVTPD2PS X0, X0
	MOVAPS   X0, X1
	MULPS    X8, X1
	ADDPS    X6, X1      // y
	CVTPS2PD X1, X2
	MOVUPD   X2, (DI)
	MOVAPS   X1, X2
	MULPS    X11, X2
	MOVAPS   X7, X6
	SUBPS    X2, X6      // s1 - y*a0
	MOVAPS   X0, X2
	MULPS    X9, X2
	ADDPS    X2, X6
	MULPS    X12, X1
	MULPS    X10, X0
	SUBPS    X1, X0      // -y*a1 + b2*x
	ADDPS    X13, X0
	MOVAPS   X0, X7
	ADDQ     $16, SI
	ADDQ     $16, DI
	DECQ     CX
	JNZ      bqloop

	MOVSD X6, 0(DX)
	MOVSD X7, 8(DX)
	RET

// BQM_STEP runs one sample of mono DF-II-T using lane 0 of X1=b0*x, X2=b1*x, X0=b2*x.
// X6=s0, X7=s1, X11=a0, X12=a1, X13=tiny, X14=signbit (-0.0).
// 3-operand AVX eliminates all MOVSS partial-register stalls.
#define BQM_STEP(off) \
	VADDSS    X1, X6, X3;   \
	VMULSS    X11, X3, X4;  \
	VSUBSS    X4, X7, X6;   \
	VADDSS    X2, X6, X6;   \
	VXORPS    X14, X3, X4;  \
	VMULSS    X12, X4, X4;  \
	VADDSS    X0, X4, X4;   \
	VADDSS    X13, X4, X7;  \
	VCVTSS2SD X3, X3, X5;   \
	VMOVSD    X5, off(DI)

// func biquadMonoAVX(dst, src *float64, blocks int, coef *[6]float32, s *[2]float32)
TEXT ·biquadMonoAVX(SB), NOSPLIT, $0-40
	MOVQ         dst+0(FP), DI
	MOVQ         src+8(FP), SI
	MOVQ         blocks+16(FP), CX
	MOVQ         coef+24(FP), AX
	MOVQ         s+32(FP), DX
	VBROADCASTSS 0(AX), X8
	VBROADCASTSS 4(AX), X9
	VBROADCASTSS 8(AX), X10
	VMOVSS       12(AX), X11 // a0
	VMOVSS       16(AX), X12 // a1
	VMOVSS       20(AX), X13 // tiny
	MOVL         $0x80000000, R8
	VMOVD        R8, X14     // -0.0 sign bit
	VMOVSS       0(DX), X6   // s0
	VMOVSS       4(DX), X7   // s1

bqmloop:
	VCVTPD2PSY (SI), X0      // 4 float64 -> 4 float32 in 1 instruction
	VMULPS     X8, X0, X1    // b0*x[0..3]
	VMULPS     X9, X0, X2    // b1*x[0..3]
	VMULPS     X10, X0, X0   // b2*x[0..3]

	BQM_STEP(0)
	VSHUFPS $0x39, X1, X1, X1
	VSHUFPS $0x39, X2, X2, X2
	VSHUFPS $0x39, X0, X0, X0

	BQM_STEP(8)
	VSHUFPS $0x39, X1, X1, X1
	VSHUFPS $0x39, X2, X2, X2
	VSHUFPS $0x39, X0, X0, X0

	BQM_STEP(16)
	VSHUFPS $0x39, X1, X1, X1
	VSHUFPS $0x39, X2, X2, X2
	VSHUFPS $0x39, X0, X0, X0

	BQM_STEP(24)

	ADDQ $32, SI
	ADDQ $32, DI
	DECQ CX
	JNZ  bqmloop

	VMOVSS X6, 0(DX)
	VMOVSS X7, 4(DX)
	VZEROUPPER
	RET
