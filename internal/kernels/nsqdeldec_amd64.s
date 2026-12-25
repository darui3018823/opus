//go:build amd64 && !purego

#include "go_asm.h"
#include "textflag.h"

// Constants, four lanes each.

DATA nsqdMul<>+0(SB)/8, $0x0bb384350bb38435
DATA nsqdMul<>+8(SB)/8, $0x0bb384350bb38435
GLOBL nsqdMul<>(SB), RODATA|NOPTR, $16

DATA nsqdAdd<>+0(SB)/8, $0x3619636b3619636b
DATA nsqdAdd<>+8(SB)/8, $0x3619636b3619636b
GLOBL nsqdAdd<>(SB), RODATA|NOPTR, $16

DATA nsqdMax<>+0(SB)/8, $0x7fffffff7fffffff
DATA nsqdMax<>+8(SB)/8, $0x7fffffff7fffffff
GLOBL nsqdMax<>(SB), RODATA|NOPTR, $16

DATA nsqdLo<>+0(SB)/8, $0xffff8400ffff8400
DATA nsqdLo<>+8(SB)/8, $0xffff8400ffff8400
GLOBL nsqdLo<>(SB), RODATA|NOPTR, $16

DATA nsqdHi<>+0(SB)/8, $0x0000780000007800
DATA nsqdHi<>+8(SB)/8, $0x0000780000007800
GLOBL nsqdHi<>(SB), RODATA|NOPTR, $16

DATA nsqdAdj<>+0(SB)/8, $0x0000005000000050
DATA nsqdAdj<>+8(SB)/8, $0x0000005000000050
GLOBL nsqdAdj<>(SB), RODATA|NOPTR, $16

DATA nsqdOne<>+0(SB)/8, $0x0000000100000001
DATA nsqdOne<>+8(SB)/8, $0x0000000100000001
GLOBL nsqdOne<>(SB), RODATA|NOPTR, $16

DATA nsqdThree<>+0(SB)/8, $0x0000000300000003
DATA nsqdThree<>+8(SB)/8, $0x0000000300000003
GLOBL nsqdThree<>(SB), RODATA|NOPTR, $16

DATA nsqdEight<>+0(SB)/8, $0x0000000800000008
DATA nsqdEight<>+8(SB)/8, $0x0000000800000008
GLOBL nsqdEight<>(SB), RODATA|NOPTR, $16

DATA nsqdStep<>+0(SB)/8, $0x0000040000000400
DATA nsqdStep<>+8(SB)/8, $0x0000040000000400
GLOBL nsqdStep<>(SB), RODATA|NOPTR, $16

DATA nsqdHalf<>+0(SB)/8, $0x0000200000002000
DATA nsqdHalf<>+8(SB)/8, $0x0000200000002000
GLOBL nsqdHalf<>(SB), RODATA|NOPTR, $16

// The penalty of a diverged state, times 4.
DATA nsqdPen<>+0(SB)/8, $0x1ffffffc1ffffffc
DATA nsqdPen<>+8(SB)/8, $0x1ffffffc1ffffffc
GLOBL nsqdPen<>(SB), RODATA|NOPTR, $16

DATA nsqdTop<>+0(SB)/8, $0x8000000080000000
DATA nsqdTop<>+8(SB)/8, $0x8000000080000000
GLOBL nsqdTop<>(SB), RODATA|NOPTR, $16

// A number plus nsqdBias has none of the bits of nsqdOut if it is in the
// range of 27-bit integers; the same for nsqdBig and nsqdOver and 30 bits.
DATA nsqdBias<>+0(SB)/8, $0x0400000004000000
DATA nsqdBias<>+8(SB)/8, $0x0400000004000000
GLOBL nsqdBias<>(SB), RODATA|NOPTR, $16

DATA nsqdOut<>+0(SB)/8, $0xf8000000f8000000
DATA nsqdOut<>+8(SB)/8, $0xf8000000f8000000
GLOBL nsqdOut<>(SB), RODATA|NOPTR, $16

DATA nsqdBig<>+0(SB)/8, $0x2000000020000000
DATA nsqdBig<>+8(SB)/8, $0x2000000020000000
GLOBL nsqdBig<>(SB), RODATA|NOPTR, $16

DATA nsqdOver<>+0(SB)/8, $0xc0000000c0000000
DATA nsqdOver<>+8(SB)/8, $0xc0000000c0000000
GLOBL nsqdOver<>(SB), RODATA|NOPTR, $16

// Makes the lanes of a row those of two rows.
DATA nsqdRow2<>+0(SB)/8, $0x0000000000000000
DATA nsqdRow2<>+8(SB)/8, $0x0000000000000000
DATA nsqdRow2<>+16(SB)/8, $0x0000000400000004
DATA nsqdRow2<>+24(SB)/8, $0x0000000400000004
GLOBL nsqdRow2<>(SB), RODATA|NOPTR, $32

// Makes the number of a low dword that of the qword.
DATA nsqdHighDword<>+0(SB)/8, $0x0000000100000000
DATA nsqdHighDword<>+8(SB)/8, $0x0000000100000000
DATA nsqdHighDword<>+16(SB)/8, $0x0000000100000000
DATA nsqdHighDword<>+24(SB)/8, $0x0000000100000000
GLOBL nsqdHighDword<>(SB), RODATA|NOPTR, $32

// The kernel's working copies, from the first multiple of 32 bytes in
// NSQDelDec.work on.
#define wB0 0         // two buffers for the terms p of the filter
#define wB1 768
#define wAR 1536      // shaping coefficients
#define wA 2304       // prediction coefficients, oldest sample first
#define wSpec 2560    // the predicted t[11] of the next sample
#define wPerm 2592    // Y15 and t[0] of the last sample
#define wT0 2624
#define wZ 2656       // p[0]>>16
#define wLTP 2672     // LTP_pred_Q14
#define wBase 2688    // LTP_pred + LPC_pred - x_Q14 + p[0]>>16
#define wTilt 2704    // the tilt's part of n_AR_Q14
#define wBig 2720     // n_LTP_Q14 + LPC_pred + nsqdBig
#define wGain 2736    // the gain of the delayed sample
#define wPulses 2744  // where to put out sample 0, not to be dereferenced
#define wXQ 2752
#define wShp 2760
#define wPred 2768

// ROW computes row j of the filter for all states: t and the product
// t*negWarp from those of the row before, and the term p of the next sample.
#define ROW(j, t, prod, sum) \
	VPSLLQ  $16, t, Y5              \
	VPERMD  (32*j)(R14), Y15, Y4    \
	VPADDQ  prod, Y4, t             \
	VPSRLQ  $16, t, t               \
	VPMULDQ (wAR+32*j)(R13), t, Y4  \
	VPMULDQ Y14, t, prod            \
	VPADDD  Y4, sum, sum            \
	VPSUBQ  prod, Y5, Y5            \
	VMOVDQA Y5, (32*j)(DI)

// HEAD is ROW for the first rows, which also predict t of the next sample.
#define HEAD(j) \
	ROW(j, Y0, Y1, Y2)   \
	VPMULDQ Y14, Y3, Y3  \
	VPADDQ  Y5, Y3, Y3   \
	VPSRLQ  $16, Y3, Y3

#define TAIL(j) ROW(j, Y6, Y7, Y8)

// PREDICT brings the lanes of two rows of SLPC_Q14 up to date and adds their
// part of the prediction: the even lanes to Y6, the odd ones to Y7.
#define PREDICT(j) \
	VPERMD  (32*j)(SI), Y13, Y4     \
	VMOVDQU Y4, (32*j)(SI)          \
	VPMULDQ (wA+32*j)(R13), Y4, Y5  \
	VPSRLQ  $32, Y4, Y4             \
	VPMULDQ (wA+32*j)(R13), Y4, Y4  \
	VPADDD  Y5, Y6, Y6              \
	VPADDD  Y4, Y7, Y7

// PACKLOW and PACKHIGH narrow y to the low or high halves of its qwords, x.
#define PACKLOW(y, x, tmp) \
	VEXTRACTI128 $1, y, tmp \
	VSHUFPS $0x88, tmp, x, x
#define PACKHIGH(y, x, tmp) \
	VEXTRACTI128 $1, y, tmp \
	VSHUFPS $0xDD, tmp, x, x

// LANES makes Y15 and Y13 from the lanes in X7, using Y5 and Y7.
#define LANES \
	VPADDD      X7, X7, X5                     \
	VPMOVZXDQ   X5, Y5                         \
	VPSHUFD     $0xA0, Y5, Y5                  \
	VPOR        nsqdHighDword<>(SB), Y5, Y15   \
	VINSERTI128 $1, X7, Y7, Y7                 \
	VPOR        nsqdRow2<>(SB), Y7, Y13

// DELAYED sets BX to four times the lane of the delayed sample if it is the
// same one for all states, whose paths are Y5 and Y6.
#define DELAYED \
	VMOVMSKPD Y5, AX       \
	VMOVMSKPD Y6, BX       \
	LEAL      1(AX), DX    \
	ANDL      $4, AX       \
	LEAL      1(BX), R10   \
	ANDL      $8, BX       \
	ORL       R10, DX      \
	ORL       AX, BX       \
	TESTL     $14, DX

// func nsqDelDecAVX2(d *NSQDelDec, c *nsqCall) (done int)
//
// Runs whole samples of silk_noise_shape_quantizer_del_dec; see warpedWarpMax
// for how. R12 is d, R11 is c, R13 the working copies, CX the sample, R8 and
// R9 the byte offsets in the rings of the newest and the delayed sample, R14
// and DI the buffers with the terms of the filter for this and the next
// sample. Costs are kept times 4, which leaves room for a lane number, and
// less 2^31, as the comparisons are signed.
//
// Between samples, X8 is t[0] of the next one, X0 the newest sample of
// SLPC_Q14, X12 the prediction from the others, X9 the seeds, X2 LF_AR_Q14,
// X11 the newest sLTP_shp_Q14 and BX what DELAYED says, or negative. Y15
// tells for every qword lane, as an index of dwords, which state it is a copy
// of; Y13 tells the same for the dwords of two rows of SLPC_Q14. The other
// rows of SLPC_Q14 and the terms are still to be permuted that way.
TEXT ·nsqDelDecAVX2(SB), NOSPLIT, $0-24
	MOVQ d+0(FP), R12
	MOVQ c+8(FP), R11
	LEAQ (NSQDelDec_work+31)(R12), R13
	ANDQ $~31, R13

	// Widen the state to wB0 and the shaping coefficients. Rows that the
	// filter does not have are zero.
	VPXOR Y0, Y0, Y0
	XORL  SI, SI

clear:
	VMOVDQA Y0, wB0(R13)(SI*1)
	VMOVDQA Y0, wAR(R13)(SI*1)
	ADDQ    $32, SI
	CMPQ    SI, $768
	JLT     clear

	MOVQ         nsqCall_order(R11), CX
	MOVQ         nsqCall_ar(R11), DX
	LEAQ         NSQDelDec_SAR2Q14(R12), DI
	MOVQ         R13, SI
	MOVQ         $0x4000000, AX
	VMOVQ        AX, X4
	VPBROADCASTQ X4, Y4
	VPXOR        Y3, Y3, Y3

fillshape:
	VPMOVSXDQ    (DI), Y5
	VMOVDQA      Y5, wB0(SI)
	VPADDQ       Y4, Y5, Y5
	VPOR         Y5, Y3, Y3
	MOVWQSX      (DX), AX
	SHLQ         $16, AX
	VMOVQ        AX, X7
	VPBROADCASTQ X7, Y7
	VMOVDQA      Y7, wAR(SI)
	ADDQ         $16, DI
	ADDQ         $32, SI
	ADDQ         $2, DX
	DECQ         CX
	JNZ          fillshape

	// Leave everything to the caller if t or the difference is too large.
	VPSRLQ  $27, Y3, Y3
	VPTEST  Y3, Y3
	JNZ     none
	VMOVDQU NSQDelDec_DiffQ14(R12), X5
	VPADDD  nsqdBias<>(SB), X5, X6
	VPTEST  nsqdOut<>(SB), X6
	JNZ     none
	VMOVDQU NSQDelDec_RDQ10(R12), X6
	VPSRLD  $2, X6, X6
	VPTEST  nsqdOut<>(SB), X6
	JNZ     none

	// The prediction coefficients, last one first, at the end of 16
	VMOVDQA Y0, (wA+0)(R13)
	VMOVDQA Y0, (wA+32)(R13)
	VMOVDQA Y0, (wA+64)(R13)
	VMOVDQA Y0, (wA+96)(R13)
	VMOVDQA Y0, (wA+128)(R13)
	VMOVDQA Y0, (wA+160)(R13)
	VMOVDQA Y0, (wA+192)(R13)
	MOVQ    nsqCall_lpcOrder(R11), CX
	MOVQ    nsqCall_aq12(R11), DX
	LEAQ    (wA+240)(R13), SI

filllpc:
	MOVWQSX     (DX), AX
	SHLQ        $16, AX
	VMOVQ       AX, X7
	VPUNPCKLQDQ X7, X7, X7
	VMOVDQA     X7, (SI)
	ADDQ        $2, DX
	SUBQ        $16, SI
	DECQ        CX
	JNZ         filllpc

	// The terms, and from them the prediction of t[11], which is exact here
	VMOVDQU   nsqCall_negWarp(R11), Y14
	VPMOVSXDQ X5, Y6
	VPXOR     Y4, Y4, Y4
	XORL      SI, SI

fillterms:
	VMOVDQA wB0(R13)(SI*1), Y0
	VPMULDQ Y14, Y0, Y1
	VPSUBQ  Y1, Y4, Y4
	VMOVDQA Y4, wB0(R13)(SI*1)
	VPSLLQ  $16, Y0, Y4
	ADDQ    $32, SI
	CMPQ    SI, $768
	JLT     fillterms

	VMOVDQA wB0(R13), Y3
	VPSRLQ  $16, Y3, Y3
	VPADDD  Y3, Y6, Y3
	VMOVDQA Y3, Y8
	PACKLOW(Y8, X8, X5)
	MOVL    $32, SI

firsthead:
	VPMULDQ Y14, Y3, Y3
	VPADDQ  wB0(R13)(SI*1), Y3, Y3
	VPSRLQ  $16, Y3, Y3
	ADDQ    $32, SI
	CMPQ    SI, $384
	JLT     firsthead
	VMOVDQA Y3, wSpec(R13)
	LEAQ    wB0(R13), R14
	LEAQ    wB1(R13), DI

	// The prediction from all but the newest sample, and that one
	LEAQ    NSQDelDec_SLPCQ14(R12), SI
	VMOVDQU nsqCall_lpcHalf(R11), Y6
	VMOVDQA Y6, Y7
	XORL    AX, AX

firstlpc:
	VMOVDQU (SI)(AX*1), X4
	VPMULDQ wA(R13)(AX*1), X4, X5
	VPSRLQ  $32, X4, X4
	VPMULDQ wA(R13)(AX*1), X4, X4
	VPADDD  Y5, Y6, Y6
	VPADDD  Y4, Y7, Y7
	ADDQ    $16, AX
	CMPQ    AX, $240
	JLT     firstlpc
	VEXTRACTI128 $1, Y6, X4
	VEXTRACTI128 $1, Y7, X5
	VPADDD       X4, X6, X6
	VPADDD       X5, X7, X7
	VPSRLQ       $32, X6, X6
	VPBLENDD     $0xA, X7, X6, X12
	VMOVDQU      nsqCall_own(R11), X7
	VPERMILPS    X7, X8, X8
	VPERMILPS    X7, X12, X12
	VMOVDQU      240(SI), X0
	VPERMILPS    X7, X0, X0

	// Where to put out
	MOVQ    nsqCall_pulsesBase(R11), AX
	ADDQ    AX, AX
	ADDQ    nsqCall_pulses(R11), AX
	MOVQ    AX, wPulses(R13)
	MOVQ    nsqCall_xqBase(R11), AX
	ADDQ    AX, AX
	ADDQ    nsqCall_xq(R11), AX
	MOVQ    AX, wXQ(R13)
	MOVQ    nsqCall_shpBase(R11), AX
	SHLQ    $2, AX
	ADDQ    nsqCall_shp(R11), AX
	MOVQ    AX, wShp(R13)
	MOVQ    nsqCall_predBase(R11), AX
	SHLQ    $2, AX
	ADDQ    nsqCall_pred(R11), AX
	MOVQ    AX, wPred(R13)
	MOVLQSX nsqCall_prevGain(R11), AX
	MOVQ    AX, wGain(R13)

	// The rings
	MOVQ    nsqCall_index(R11), R8
	MOVQ    nsqCall_delay(R11), R9
	ADDQ    R8, R9
	LEAQ    -40(R9), AX
	CMPQ    R9, $40
	CMOVQGE AX, R9
	SHLQ    $4, R8
	SHLQ    $4, R9
	VMOVDQU NSQDelDec_ShapeQ14(R12)(R8*1), X11
	VMOVDQU NSQDelDec_LFARQ14(R12), X2
	VMOVDQU NSQDelDec_Seed(R12), X9
	VMOVDQU NSQDelDec_RDQ10(R12), X4
	VPERMILPS X7, X11, X11
	VPERMILPS X7, X2, X2
	VPERMILPS X7, X9, X9
	VPERMILPS X7, X4, X4
	VPSLLD  $2, X4, X4
	VPXOR   nsqdTop<>(SB), X4, X4
	VMOVDQU X4, NSQDelDec_RDQ10(R12)

	// The bit of the delayed sample goes to bit 63 of the paths.
	MOVL    $64, AX
	SUBQ    nsqCall_delay(R11), AX
	VMOVQ   AX, X4
	LANES
	VPERMD  (NSQDelDec_Path+0)(R12), Y15, Y5
	VPERMD  (NSQDelDec_Path+32)(R12), Y15, Y6
	VPSLLQ  X4, Y5, Y5
	VPSLLQ  X4, Y6, Y6
	VMOVDQU Y5, (NSQDelDec_Path+0)(R12)
	VMOVDQU Y6, (NSQDelDec_Path+32)(R12)
	DELAYED
	MOVQ    nsqCall_x(R11), R10
	JZ      start
	MOVQ    $-1, BX

start:
	XORL CX, CX

sample:
	// X12 = LPC_pred_Q14: with the newest sample, X0
	VMOVDQA  (wA+240)(R13), X4
	VPSRLQ   $32, X0, X1
	VPMULDQ  X4, X0, X0
	VPMULDQ  X4, X1, X1
	VPSRLQ   $32, X0, X0
	VPBLENDD $0xA, X1, X0, X0
	VPADDD   X0, X12, X12
	VPSLLD   $4, X12, X12

	// X7 = LTP_pred_Q14, X10 = n_LTP_Q14 + LPC_pred
	VPXOR        X7, X7, X7
	MOVQ         nsqCall_predLag(R11), SI
	TESTQ        SI, SI
	JZ           noltp
	VPMOVSXDQ    (SI)(CX*4), Y0
	VPMULDQ      nsqCall_b(R11), Y0, Y0
	MOVLQSX      16(SI)(CX*4), AX
	IMULQ        nsqCall_b0(R11), AX
	SARQ         $16, AX
	VEXTRACTI128 $1, Y0, X1
	VPADDD       X1, X0, X0
	VPSHUFD      $0xEE, X0, X1
	VPADDD       X1, X0, X0
	VPEXTRD      $1, X0, DX
	LEAL         2(AX)(DX*1), AX
	ADDL         AX, AX
	VMOVD        AX, X7
	VPBROADCASTD X7, X7

noltp:
	VMOVDQA X7, wLTP(R13)
	VPADDD  X12, X7, X7
	VMOVDQA X7, X10
	MOVQ    nsqCall_shpLag(R11), SI
	TESTQ   SI, SI
	JZ      noharm
	MOVLQSX (SI)(CX*4), AX
	MOVLQSX 8(SI)(CX*4), DX
	ADDQ    DX, AX
	MOVLQSX AX, DX
	CMPQ    AX, DX
	JNE     harmsat

harm:
	IMULQ        nsqCall_harmLo(R11), AX
	SARQ         $16, AX
	MOVLQSX      4(SI)(CX*4), DX
	IMULQ        nsqCall_harmHi(R11), DX
	SARQ         $16, DX
	ADDL         DX, AX
	SHLL         $2, AX
	VMOVD        AX, X10
	VPBROADCASTD X10, X10
	VPSUBD       X10, X7, X10

noharm:
	// X7 = LTP_pred + LPC_pred - x_Q14
	VPBROADCASTD (R10)(CX*4), X0
	VPSLLD       $4, X0, X0
	VPSUBD       X0, X7, X7

	// X11 = n_LF_Q14, wTilt = the tilt's part of n_AR_Q14
	VPMOVSXDQ X2, Y5
	VPMOVSXDQ X11, Y0
	VPMULDQ   nsqCall_tilt(R11), Y5, Y4
	VPMULDQ   nsqCall_lfLo(R11), Y0, Y0
	VPMULDQ   nsqCall_lfHi(R11), Y5, Y5
	VPADDD    Y5, Y0, Y0
	PACKHIGH(Y0, X0, X5)
	VPSLLD    $2, X0, X11
	PACKHIGH(Y4, X4, X5)
	VPSLLD    $2, X4, X4
	VMOVDQA   X4, wTilt(R13)

	// X10 = n_LTP + LPC_pred - n_LF - the tilt's part, and to round, 8
	VPADDD  nsqdBig<>(SB), X10, X5
	VPADDD  nsqdEight<>(SB), X10, X10
	VPSUBD  X11, X10, X10
	VPSUBD  X4, X10, X10
	VMOVDQA X5, wBig(R13)

	// X9 = seeds
	VPMULLD nsqdMul<>(SB), X9, X9
	VPADDD  nsqdAdd<>(SB), X9, X9

	// The filter. The first rows start from t[0], the others at the same
	// time from the prediction of t[11]. Y0 and Y6 are t, Y2 and Y8 the
	// sums; and Y3 is t for the next sample if its difference were zero.
	VMOVDQU   nsqCall_negWarp(R11), Y14
	VMOVDQA   Y15, wPerm(R13)
	VPMOVZXDQ X8, Y0
	VMOVDQA   Y0, wT0(R13)
	VPMULDQ   wAR(R13), Y0, Y2
	VPMULDQ   Y14, Y0, Y1
	VPADDD    nsqCall_arHalf(R11), Y2, Y2
	VPXOR     Y8, Y8, Y8
	VPSUBQ    Y1, Y8, Y3
	VMOVDQA   Y3, (DI)
	VPSRLQ    $16, Y3, Y3
	VMOVDQA   Y3, Y4
	PACKLOW(Y4, X4, X5)
	VMOVDQA   X4, wZ(R13)
	VPADDD    X4, X7, X7
	VMOVDQA   X7, wBase(R13)
	MOVQ      nsqCall_tail(R11), AX
	TESTQ     AX, AX
	JZ        head1
	VPERMD    wSpec(R13), Y15, Y6
	VPMULDQ   Y14, Y6, Y7
	TAIL(12)
	TAIL(13)
	HEAD(1)
	TAIL(14)
	HEAD(2)
	TAIL(15)
	HEAD(3)
	CMPL AX, $2
	JLT  head2
	TAIL(16)
	HEAD(4)
	TAIL(17)
	HEAD(5)
	TAIL(18)
	HEAD(6)
	TAIL(19)
	HEAD(7)
	CMPL AX, $3
	JLT  head3
	TAIL(20)
	HEAD(8)
	TAIL(21)
	HEAD(9)
	TAIL(22)
	HEAD(10)
	TAIL(23)
	HEAD(11)

headdone:
	// The other rows are right if they started from the right t[11].
	VPERMD   wSpec(R13), Y15, Y4
	VPCMPEQD Y4, Y0, Y4
	VMOVMSKPS Y4, DX
	ANDL     $0x55, DX
	CMPL     DX, $0x55
	JNE      mispredicted

predicted:
	VPADDD  Y8, Y2, Y2
	VMOVDQA Y3, wSpec(R13)
	XCHGQ   DI, R14

	// X13 = the prediction for the next sample from all but the newest
	MOVQ    CX, SI
	SHLQ    $4, SI
	LEAQ    (NSQDelDec_SLPCQ14+16)(R12)(SI*1), SI
	VMOVDQU nsqCall_lpcHalf(R11), Y6
	VMOVDQA Y6, Y7
	PREDICT(0)
	PREDICT(1)
	PREDICT(2)
	PREDICT(3)
	PREDICT(4)
	PREDICT(5)
	PREDICT(6)
	VMOVDQU      224(SI), X4
	VPMULDQ      (wA+224)(R13), X4, X5
	VPSRLQ       $32, X4, X4
	VPMULDQ      (wA+224)(R13), X4, X4
	VPADDD       Y5, Y6, Y6
	VPADDD       Y4, Y7, Y7
	VEXTRACTI128 $1, Y6, X4
	VEXTRACTI128 $1, Y7, X5
	VPADDD       X4, X6, X6
	VPADDD       X5, X7, X7
	VPSRLQ       $32, X6, X6
	VPBLENDD     $0xA, X7, X6, X13

	// X5 = the prediction less the noise shaping, plus 8, X2 = n_AR_Q14
	VPSLLD $3, Y2, Y2
	PACKHIGH(Y2, X2, X4)
	VPSUBD X2, X10, X5
	VPADDD wTilt(R13), X2, X2

	// The sums do not saturate while all of n_AR, n_LF and n_LTP + LPC_pred
	// are small.
	VPADDD nsqdBig<>(SB), X11, X6
	VPADDD nsqdBig<>(SB), X2, X7
	VPOR   wBig(R13), X6, X6
	VPOR   X7, X6, X6
	VPTEST nsqdOver<>(SB), X6
	JNZ    saturate
	VPSRAD $4, X5, X5

rounded:
	// X5 = r_Q10, X1 = lanes with a negative seed
	VPBROADCASTD (R10)(CX*4), X4
	VPSRAD       $31, X9, X1
	VPSUBD       X5, X4, X5
	VPXOR        X1, X5, X5
	VPSUBD       X1, X5, X5
	VPMAXSD      nsqdLo<>(SB), X5, X5
	VPMINSD      nsqdHi<>(SB), X5, X5

	// X6 = the residual less the offset
	VMOVDQU nsqCall_offset(R11), X0
	VPSUBD  X0, X5, X6
	CMPB    nsqCall_rdoOn(R11), $0
	JNE     rdo

level:
	// X6 = q1_Q10, X7 = q2_Q10: v*1024 - 80*sign(v) + offset for v = q1_Q0
	// and the next level. They have the sign of v, the offset being less
	// than 944 and not negative.
	VPADDD  nsqdStep<>(SB), X6, X7
	VPSRAD  $10, X6, X6
	VPSRAD  $10, X7, X7
	VMOVDQU nsqdAdj<>(SB), X3
	VPSIGND X6, X3, X4
	VPSIGND X7, X3, X3
	VPSUBD  X4, X0, X4
	VPSUBD  X3, X0, X3
	VPSLLD  $10, X6, X6
	VPSLLD  $10, X7, X7
	VPADDD  X4, X6, X6
	VPADDD  X3, X7, X7

	// X3 = rd1_Q10, X0 = rd2_Q10: magnitude*lambda + error^2 on 16 bits
	VPABSD   X6, X3
	VPABSD   X7, X0
	VPSUBD   X6, X5, X4
	VPSUBD   X7, X5, X5
	VPSLLD   $16, X4, X4
	VPSLLD   $16, X5, X5
	VPBLENDW $0xAA, X4, X3, X3
	VPBLENDW $0xAA, X5, X0, X0
	VPBLENDW $0x55, nsqCall_lambda(R11), X4, X4
	VPBLENDW $0x55, nsqCall_lambda(R11), X5, X5
	VPMADDWD X4, X3, X3
	VPMADDWD X5, X0, X0
	VPSRAD   $10, X3, X3
	VPSRAD   $10, X0, X0

	// X6, X7 = t[0] of the next sample for the two levels
	VPSLLD $4, X6, X6
	VPSLLD $4, X7, X7
	VPXOR  X1, X6, X6
	VPXOR  X1, X7, X7
	VPSUBD X1, X6, X6
	VPSUBD X1, X7, X7
	VPADDD wBase(R13), X6, X6
	VPADDD wBase(R13), X7, X7

	// Order the two: X4, X3 the better one and its cost, X5, X0 the other.
	// The low bits of the costs make the first of equal ones win.
	VMOVDQU   nsqdThree<>(SB), X8
	VPANDN    NSQDelDec_RDQ10(R12), X8, X8
	VPCMPGTD  X3, X0, X1
	VBLENDVPS X1, X6, X7, X4
	VBLENDVPS X1, X7, X6, X5
	VPMINSD   X3, X0, X1
	VPMAXSD   X3, X0, X0
	VPSLLD    $2, X1, X1
	VPSLLD    $2, X0, X0
	VPOR      nsqCall_ownUp(R11), X8, X3
	VPOR      nsqCall_own(R11), X8, X8
	VPADDD    X1, X3, X3
	VPADDD    X8, X0, X0

	LEAQ    624(R8), DX
	SUBQ    $16, R8
	CMOVQLT DX, R8
	LEAQ    624(R9), DX
	SUBQ    $16, R9
	CMOVQLT DX, R9
	TESTL   BX, BX
	JLT     diverged

select:
	// The worst of the better costs in X7 against the best of the others in
	// X8: X1 masks the state to replace, if any, by a copy of the state in
	// the low bits of X8
	VPSHUFD  $0x4E, X3, X7
	VPSHUFD  $0x4E, X0, X8
	VPMAXSD  X7, X3, X7
	VPMINSD  X8, X0, X8
	VPSHUFD  $0xB1, X7, X6
	VPSHUFD  $0xB1, X8, X1
	VPMAXSD  X6, X7, X7
	VPMINSD  X1, X8, X8
	VMOVDQU  nsqdThree<>(SB), X0
	VPOR     X0, X8, X6
	VPCMPEQD X7, X3, X1
	VPCMPGTD X6, X7, X6
	VPAND    X6, X1, X1

	// Copy: X3 = RD_Q10, X7 = lanes, X8 = t[0]
	VPAND     X0, X8, X6
	VMOVDQU   nsqCall_own(R11), X7
	VBLENDVPS X1, X8, X3, X3
	VBLENDVPS X1, X6, X7, X7
	VPERMILPS X6, X5, X5
	VBLENDVPS X1, X5, X4, X8
	VMOVDQU   X3, NSQDelDec_RDQ10(R12)
	VMOVDQA   wZ(R13), X4
	VMOVDQU   NSQDelDec_SeedInit(R12), X5
	VPERMILPS X7, X12, X6
	VPERMILPS X7, X11, X11
	VPERMILPS X7, X9, X9
	VPERMILPS X7, X2, X2
	VPERMILPS X7, X4, X4
	VPERMILPS X7, X5, X5
	VPERMILPS X7, X13, X12
	VMOVDQU   X5, NSQDelDec_SeedInit(R12)

	// X4 = Diff_Q14, X0 = xq_Q14, X2 = LF_AR_Q14, X11 = sLTP_shp_Q14
	VPBROADCASTD (R10)(CX*4), X0
	VPSLLD       $4, X0, X0
	VPSUBD       X4, X8, X4
	VPADDD       X0, X4, X0
	VPSUBD       X2, X4, X2
	VPSUBD       X11, X2, X11
	VMOVDQU      X0, 240(SI)

	// X6 = LPC_exc_Q14; less the long-term prediction and without the sign,
	// it is the level
	VPSUBD  X6, X0, X6
	VPADDD  X6, X6, X5
	VPSRAD  $31, X9, X1
	VPSUBD  wLTP(R13), X6, X6
	VPXOR   X1, X6, X6
	VPSUBD  X1, X6, X6
	VPADDD  nsqdHalf<>(SB), X6, X6
	VPSRAD  $14, X6, X6
	VPADDD  X6, X9, X9

	// Put out the delayed sample
	CMPQ CX, nsqCall_from(R11)
	JLT  nothing
	CMPQ CX, nsqCall_delay(R11)
	JEQ  gain

gained:
	ADDQ    R9, BX
	MOVL    NSQDelDec_Pulse(R12)(BX*1), DX
	MOVQ    wPulses(R13), AX
	MOVW    DX, (AX)(CX*2)
	MOVL    NSQDelDec_ShapeQ14(R12)(BX*1), DX
	MOVQ    wShp(R13), AX
	MOVL    DX, (AX)(CX*4)
	MOVL    NSQDelDec_PredQ15(R12)(BX*1), DX
	MOVQ    wPred(R13), AX
	MOVL    DX, (AX)(CX*4)
	MOVLQSX NSQDelDec_XQQ14(R12)(BX*1), DX
	IMULQ   wGain(R13), DX
	SARQ    $16, DX
	SARL    $7, DX
	INCL    DX
	SARL    $1, DX
	MOVWLSX DX, AX
	CMPL    AX, DX
	JNE     xqsat

xq:
	MOVQ wXQ(R13), DX
	MOVW AX, (DX)(CX*2)

nothing:
	// The rings, whose newest entry replaces the delayed one if delay is 40
	VMOVDQU X0, NSQDelDec_XQQ14(R12)(R8*1)
	VMOVDQU X11, NSQDelDec_ShapeQ14(R12)(R8*1)
	VMOVDQU X5, NSQDelDec_PredQ15(R12)(R8*1)
	VMOVDQU X6, NSQDelDec_Pulse(R12)(R8*1)
	VMOVDQU X9, NSQDelDec_RandState(R12)(R8*1)
	LANES
	VPERMD  (NSQDelDec_Path+0)(R12), Y15, Y5
	VPERMD  (NSQDelDec_Path+32)(R12), Y15, Y6
	VPADDQ  Y5, Y5, Y5
	VPADDQ  Y6, Y6, Y6
	VPOR    nsqCall_ownLow(R11), Y5, Y5
	VPOR    nsqCall_ownHigh(R11), Y6, Y6
	VMOVDQU Y5, (NSQDelDec_Path+0)(R12)
	VMOVDQU Y6, (NSQDelDec_Path+32)(R12)
	DELAYED
	MOVQ    nsqCall_x(R11), R10
	JNZ     diverge

	// Stop if the filter might leave its range
nextsample:
	VPADDD nsqdBias<>(SB), X4, X4
	INCQ   CX
	VPTEST nsqdOut<>(SB), X4
	JNZ    finish
	CMPQ   CX, nsqCall_length(R11)
	JLT    sample

finish:
	// The last sLTP_shp_Q14 again, now with saturation
	VPSUBD       X11, X2, X5
	VPXOR        X5, X2, X6
	VPXOR        X11, X2, X7
	VPAND        X6, X7, X6
	VPSRAD       $31, X2, X7
	VPXOR        nsqdMax<>(SB), X7, X7
	VBLENDVPS    X6, X7, X11, X11
	VMOVDQU      X11, NSQDelDec_ShapeQ14(R12)(R8*1)
	VMOVDQU      X2, NSQDelDec_LFARQ14(R12)
	VMOVDQU      X9, NSQDelDec_Seed(R12)
	VPBROADCASTD -4(R10)(CX*4), X5
	VPSLLD       $4, X5, X5
	VPSUBD       X5, X0, X5
	VMOVDQU      X5, NSQDelDec_DiffQ14(R12)
	VPXOR        nsqdTop<>(SB), X3, X4
	VPSRLD       $2, X4, X4
	VMOVDQU      X4, NSQDelDec_RDQ10(R12)
	MOVL         $64, AX
	SUBQ         nsqCall_delay(R11), AX
	VMOVQ        AX, X4
	VMOVDQU      (NSQDelDec_Path+0)(R12), Y5
	VMOVDQU      (NSQDelDec_Path+32)(R12), Y6
	VPSRLQ       X4, Y5, Y5
	VPSRLQ       X4, Y6, Y6
	VMOVDQU      Y5, (NSQDelDec_Path+0)(R12)
	VMOVDQU      Y6, (NSQDelDec_Path+32)(R12)

	// SAR2Q14: run the filter once more
	LEAQ    NSQDelDec_SAR2Q14(R12), DX
	MOVQ    nsqCall_order(R11), AX
	VMOVDQU nsqCall_negWarp(R11), Y14
	VMOVDQA wPerm(R13), Y4
	VMOVDQA wT0(R13), Y0
	JMP     backfirst

backshape:
	VPMULDQ Y14, Y0, Y0
	ADDQ    $32, DI
	VPERMD  (DI), Y4, Y1
	VPADDQ  Y1, Y0, Y0
	VPSRLQ  $16, Y0, Y0

backfirst:
	VPERMD  Y0, Y15, Y1
	PACKLOW(Y1, X1, X2)
	VMOVDQU X1, (DX)
	ADDQ    $16, DX
	DECQ    AX
	JNZ     backshape

	// SLPCQ14
	MOVQ CX, SI
	SHLQ $4, SI
	LEAQ NSQDelDec_SLPCQ14(R12)(SI*1), SI
	MOVQ $7, AX

backlpc:
	VPERMD    (SI), Y13, Y0
	VMOVDQU   Y0, (SI)
	ADDQ      $32, SI
	DECQ      AX
	JNZ       backlpc
	VMOVDQU   (SI), X0
	VPERMILPS X13, X0, X0
	VMOVDQU   X0, (SI)

	SHRQ $4, R8
	MOVQ R8, nsqCall_index(R11)
	MOVQ CX, done+16(FP)
	VZEROUPPER
	RET

none:
	MOVQ $0, done+16(FP)
	VZEROUPPER
	RET

head1:
	HEAD(1)
	HEAD(2)
	HEAD(3)

head2:
	HEAD(4)
	HEAD(5)
	HEAD(6)
	HEAD(7)

head3:
	HEAD(8)
	HEAD(9)
	HEAD(10)
	HEAD(11)
	TESTQ AX, AX
	JNZ   headdone
	JMP   predicted

mispredicted:
	// Run the other rows again.
	VPXOR   Y8, Y8, Y8
	VMOVDQA Y0, Y6
	VMOVDQA Y1, Y7
	SHLQ    $5, AX
	XORL    SI, SI
	SHLQ    $2, AX

again:
	VPSLLQ  $16, Y6, Y5
	VPERMD  384(R14)(SI*1), Y15, Y4
	VPADDQ  Y7, Y4, Y6
	VPSRLQ  $16, Y6, Y6
	VPMULDQ (wAR+384)(R13)(SI*1), Y6, Y4
	VPMULDQ Y14, Y6, Y7
	VPADDD  Y4, Y8, Y8
	VPSUBQ  Y7, Y5, Y5
	VMOVDQA Y5, 384(DI)(SI*1)
	ADDQ    $32, SI
	CMPQ    SI, AX
	JLT     again
	JMP     predicted

saturate:
	// X5 = SUB_SAT32(n_LTP + LPC_pred, ADD_SAT32(n_AR, n_LF)), shifted by 4
	// with rounding. This sample is the last one.
	VMOVDQA   wBig(R13), X0
	VPSUBD    nsqdBig<>(SB), X0, X0
	VPADDD    X11, X2, X4
	VPXOR     X4, X2, X6
	VPXOR     X4, X11, X7
	VPAND     X6, X7, X6
	VPSRAD    $31, X2, X7
	VPXOR     nsqdMax<>(SB), X7, X7
	VBLENDVPS X6, X7, X4, X4
	VPSUBD    X4, X0, X5
	VPXOR     X4, X0, X6
	VPXOR     X5, X0, X7
	VPAND     X6, X7, X6
	VPSRAD    $31, X0, X7
	VPXOR     nsqdMax<>(SB), X7, X7
	VBLENDVPS X6, X7, X5, X5
	VPSRAD    $3, X5, X5
	VPADDD    nsqdOne<>(SB), X5, X5
	VPSRAD    $1, X5, X5
	LEAQ      1(CX), AX
	MOVQ      AX, nsqCall_length(R11)
	JMP       rounded

rdo:
	// Pull it towards zero by at most rdo.
	VPSRAD  $31, X6, X7
	VPSUBD  X7, X6, X7
	VPMAXSD nsqCall_negRdo(R11), X7, X7
	VPMINSD nsqCall_rdo(R11), X7, X7
	VPSUBD  X7, X6, X6
	JMP     level

diverge:
	MOVQ $-1, BX
	JMP  nextsample

diverged:
	// X6 = the winner in its low bits, X8 = the delayed lanes
	VPXOR   nsqdThree<>(SB), X3, X6
	VPSHUFD $0x4E, X6, X7
	VPMINSD X7, X6, X6
	VPSHUFD $0xB1, X6, X7
	VPMINSD X7, X6, X6
	VMOVDQU (NSQDelDec_Path+0)(R12), Y7
	VMOVDQU (NSQDelDec_Path+32)(R12), Y8
	VPSRLQ  $63, Y7, Y7
	VPSRLQ  $63, Y8, Y8
	VPADDQ  Y8, Y8, Y8
	VPOR    Y7, Y8, Y8
	PACKLOW(Y8, X8, X7)
	VPERMILPS X6, X8, X7
	VMOVD   X7, BX
	SHLL    $2, BX

	// Penalise the states whose delayed random state differs
	VMOVDQU   NSQDelDec_RandState(R12)(R9*1), X7
	VPERMILPS X8, X7, X7
	VPERMILPS X6, X7, X6
	VPCMPEQD  X6, X7, X6
	VPANDN    nsqdPen<>(SB), X6, X6
	VPADDD    X6, X3, X3
	VPADDD    X6, X0, X0

	// Stop after this sample if a cost is above 2^29+2^27. As they start
	// below 2^29 and the samples add less than 2^28, they then stay below
	// 2^30.
	VPCMPGTD  nsqdBig<>(SB), X3, X6
	VMOVMSKPS X6, AX
	TESTL     AX, AX
	JZ        select
	LEAQ      1(CX), AX
	MOVQ      AX, nsqCall_length(R11)
	JMP       select

harmsat:
	SARQ    $63, AX
	XORL    $0x7fffffff, AX
	MOVLQSX AX, AX
	JMP     harm

gain:
	MOVLQSX nsqCall_gain(R11), AX
	MOVQ    AX, wGain(R13)
	JMP     gained

xqsat:
	SARL $31, DX
	MOVL DX, AX
	XORL $0x7fff, AX
	JMP  xq
