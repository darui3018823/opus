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

DATA nsqdRound<>+0(SB)/8, $0x0000020000000200
DATA nsqdRound<>+8(SB)/8, $0x0000020000000200
GLOBL nsqdRound<>(SB), RODATA|NOPTR, $16

DATA nsqdPen<>+0(SB)/8, $0x07ffffff07ffffff
DATA nsqdPen<>+8(SB)/8, $0x07ffffff07ffffff
GLOBL nsqdPen<>(SB), RODATA|NOPTR, $16

DATA nsqdBias<>+0(SB)/8, $0x0400000004000000
DATA nsqdBias<>+8(SB)/8, $0x0400000004000000
GLOBL nsqdBias<>(SB), RODATA|NOPTR, $16

DATA nsqdOut<>+0(SB)/8, $0xf8000000f8000000
DATA nsqdOut<>+8(SB)/8, $0xf8000000f8000000
GLOBL nsqdOut<>(SB), RODATA|NOPTR, $16

// The lane numbers, as dwords and bytes.
DATA nsqdOwn<>+0(SB)/4, $0x03020100
GLOBL nsqdOwn<>(SB), RODATA|NOPTR, $4

// Shuffle that copies lane j to all.
DATA nsqdDup<>+0(SB)/8, $0x0302010003020100
DATA nsqdDup<>+8(SB)/8, $0x0302010003020100
DATA nsqdDup<>+16(SB)/8, $0x0706050407060504
DATA nsqdDup<>+24(SB)/8, $0x0706050407060504
DATA nsqdDup<>+32(SB)/8, $0x0b0a09080b0a0908
DATA nsqdDup<>+40(SB)/8, $0x0b0a09080b0a0908
DATA nsqdDup<>+48(SB)/8, $0x0f0e0d0c0f0e0d0c
DATA nsqdDup<>+56(SB)/8, $0x0f0e0d0c0f0e0d0c
GLOBL nsqdDup<>(SB), RODATA|NOPTR, $64

// Mask of lane j.
DATA nsqdLane<>+0(SB)/8, $0x00000000ffffffff
DATA nsqdLane<>+8(SB)/8, $0x0000000000000000
DATA nsqdLane<>+16(SB)/8, $0xffffffff00000000
DATA nsqdLane<>+24(SB)/8, $0x0000000000000000
DATA nsqdLane<>+32(SB)/8, $0x0000000000000000
DATA nsqdLane<>+40(SB)/8, $0x00000000ffffffff
DATA nsqdLane<>+48(SB)/8, $0x0000000000000000
DATA nsqdLane<>+56(SB)/8, $0xffffffff00000000
GLOBL nsqdLane<>(SB), RODATA|NOPTR, $64

// Shuffles that copy lane s over lane d, at 4*d+s: dword lanes, the bytes of
// every dword, and qword lanes for VPERMD.
DATA nsqdCopy4<>+0(SB)/8, $0x0706050403020100
DATA nsqdCopy4<>+8(SB)/8, $0x0f0e0d0c0b0a0908
DATA nsqdCopy4<>+16(SB)/8, $0x0706050407060504
DATA nsqdCopy4<>+24(SB)/8, $0x0f0e0d0c0b0a0908
DATA nsqdCopy4<>+32(SB)/8, $0x070605040b0a0908
DATA nsqdCopy4<>+40(SB)/8, $0x0f0e0d0c0b0a0908
DATA nsqdCopy4<>+48(SB)/8, $0x070605040f0e0d0c
DATA nsqdCopy4<>+56(SB)/8, $0x0f0e0d0c0b0a0908
DATA nsqdCopy4<>+64(SB)/8, $0x0302010003020100
DATA nsqdCopy4<>+72(SB)/8, $0x0f0e0d0c0b0a0908
DATA nsqdCopy4<>+80(SB)/8, $0x0706050403020100
DATA nsqdCopy4<>+88(SB)/8, $0x0f0e0d0c0b0a0908
DATA nsqdCopy4<>+96(SB)/8, $0x0b0a090803020100
DATA nsqdCopy4<>+104(SB)/8, $0x0f0e0d0c0b0a0908
DATA nsqdCopy4<>+112(SB)/8, $0x0f0e0d0c03020100
DATA nsqdCopy4<>+120(SB)/8, $0x0f0e0d0c0b0a0908
DATA nsqdCopy4<>+128(SB)/8, $0x0706050403020100
DATA nsqdCopy4<>+136(SB)/8, $0x0f0e0d0c03020100
DATA nsqdCopy4<>+144(SB)/8, $0x0706050403020100
DATA nsqdCopy4<>+152(SB)/8, $0x0f0e0d0c07060504
DATA nsqdCopy4<>+160(SB)/8, $0x0706050403020100
DATA nsqdCopy4<>+168(SB)/8, $0x0f0e0d0c0b0a0908
DATA nsqdCopy4<>+176(SB)/8, $0x0706050403020100
DATA nsqdCopy4<>+184(SB)/8, $0x0f0e0d0c0f0e0d0c
DATA nsqdCopy4<>+192(SB)/8, $0x0706050403020100
DATA nsqdCopy4<>+200(SB)/8, $0x030201000b0a0908
DATA nsqdCopy4<>+208(SB)/8, $0x0706050403020100
DATA nsqdCopy4<>+216(SB)/8, $0x070605040b0a0908
DATA nsqdCopy4<>+224(SB)/8, $0x0706050403020100
DATA nsqdCopy4<>+232(SB)/8, $0x0b0a09080b0a0908
DATA nsqdCopy4<>+240(SB)/8, $0x0706050403020100
DATA nsqdCopy4<>+248(SB)/8, $0x0f0e0d0c0b0a0908
GLOBL nsqdCopy4<>(SB), RODATA|NOPTR, $256

DATA nsqdCopy1<>+0(SB)/8, $0x0706050403020100
DATA nsqdCopy1<>+8(SB)/8, $0x0f0e0d0c0b0a0908
DATA nsqdCopy1<>+16(SB)/8, $0x0706050503020101
DATA nsqdCopy1<>+24(SB)/8, $0x0f0e0d0d0b0a0909
DATA nsqdCopy1<>+32(SB)/8, $0x0706050603020102
DATA nsqdCopy1<>+40(SB)/8, $0x0f0e0d0e0b0a090a
DATA nsqdCopy1<>+48(SB)/8, $0x0706050703020103
DATA nsqdCopy1<>+56(SB)/8, $0x0f0e0d0f0b0a090b
DATA nsqdCopy1<>+64(SB)/8, $0x0706040403020000
DATA nsqdCopy1<>+72(SB)/8, $0x0f0e0c0c0b0a0808
DATA nsqdCopy1<>+80(SB)/8, $0x0706050403020100
DATA nsqdCopy1<>+88(SB)/8, $0x0f0e0d0c0b0a0908
DATA nsqdCopy1<>+96(SB)/8, $0x0706060403020200
DATA nsqdCopy1<>+104(SB)/8, $0x0f0e0e0c0b0a0a08
DATA nsqdCopy1<>+112(SB)/8, $0x0706070403020300
DATA nsqdCopy1<>+120(SB)/8, $0x0f0e0f0c0b0a0b08
DATA nsqdCopy1<>+128(SB)/8, $0x0704050403000100
DATA nsqdCopy1<>+136(SB)/8, $0x0f0c0d0c0b080908
DATA nsqdCopy1<>+144(SB)/8, $0x0705050403010100
DATA nsqdCopy1<>+152(SB)/8, $0x0f0d0d0c0b090908
DATA nsqdCopy1<>+160(SB)/8, $0x0706050403020100
DATA nsqdCopy1<>+168(SB)/8, $0x0f0e0d0c0b0a0908
DATA nsqdCopy1<>+176(SB)/8, $0x0707050403030100
DATA nsqdCopy1<>+184(SB)/8, $0x0f0f0d0c0b0b0908
DATA nsqdCopy1<>+192(SB)/8, $0x0406050400020100
DATA nsqdCopy1<>+200(SB)/8, $0x0c0e0d0c080a0908
DATA nsqdCopy1<>+208(SB)/8, $0x0506050401020100
DATA nsqdCopy1<>+216(SB)/8, $0x0d0e0d0c090a0908
DATA nsqdCopy1<>+224(SB)/8, $0x0606050402020100
DATA nsqdCopy1<>+232(SB)/8, $0x0e0e0d0c0a0a0908
DATA nsqdCopy1<>+240(SB)/8, $0x0706050403020100
DATA nsqdCopy1<>+248(SB)/8, $0x0f0e0d0c0b0a0908
GLOBL nsqdCopy1<>(SB), RODATA|NOPTR, $256

DATA nsqdCopy8<>+0(SB)/8, $0x0000000100000000
DATA nsqdCopy8<>+8(SB)/8, $0x0000000300000002
DATA nsqdCopy8<>+16(SB)/8, $0x0000000500000004
DATA nsqdCopy8<>+24(SB)/8, $0x0000000700000006
DATA nsqdCopy8<>+32(SB)/8, $0x0000000300000002
DATA nsqdCopy8<>+40(SB)/8, $0x0000000300000002
DATA nsqdCopy8<>+48(SB)/8, $0x0000000500000004
DATA nsqdCopy8<>+56(SB)/8, $0x0000000700000006
DATA nsqdCopy8<>+64(SB)/8, $0x0000000500000004
DATA nsqdCopy8<>+72(SB)/8, $0x0000000300000002
DATA nsqdCopy8<>+80(SB)/8, $0x0000000500000004
DATA nsqdCopy8<>+88(SB)/8, $0x0000000700000006
DATA nsqdCopy8<>+96(SB)/8, $0x0000000700000006
DATA nsqdCopy8<>+104(SB)/8, $0x0000000300000002
DATA nsqdCopy8<>+112(SB)/8, $0x0000000500000004
DATA nsqdCopy8<>+120(SB)/8, $0x0000000700000006
DATA nsqdCopy8<>+128(SB)/8, $0x0000000100000000
DATA nsqdCopy8<>+136(SB)/8, $0x0000000100000000
DATA nsqdCopy8<>+144(SB)/8, $0x0000000500000004
DATA nsqdCopy8<>+152(SB)/8, $0x0000000700000006
DATA nsqdCopy8<>+160(SB)/8, $0x0000000100000000
DATA nsqdCopy8<>+168(SB)/8, $0x0000000300000002
DATA nsqdCopy8<>+176(SB)/8, $0x0000000500000004
DATA nsqdCopy8<>+184(SB)/8, $0x0000000700000006
DATA nsqdCopy8<>+192(SB)/8, $0x0000000100000000
DATA nsqdCopy8<>+200(SB)/8, $0x0000000500000004
DATA nsqdCopy8<>+208(SB)/8, $0x0000000500000004
DATA nsqdCopy8<>+216(SB)/8, $0x0000000700000006
DATA nsqdCopy8<>+224(SB)/8, $0x0000000100000000
DATA nsqdCopy8<>+232(SB)/8, $0x0000000700000006
DATA nsqdCopy8<>+240(SB)/8, $0x0000000500000004
DATA nsqdCopy8<>+248(SB)/8, $0x0000000700000006
DATA nsqdCopy8<>+256(SB)/8, $0x0000000100000000
DATA nsqdCopy8<>+264(SB)/8, $0x0000000300000002
DATA nsqdCopy8<>+272(SB)/8, $0x0000000100000000
DATA nsqdCopy8<>+280(SB)/8, $0x0000000700000006
DATA nsqdCopy8<>+288(SB)/8, $0x0000000100000000
DATA nsqdCopy8<>+296(SB)/8, $0x0000000300000002
DATA nsqdCopy8<>+304(SB)/8, $0x0000000300000002
DATA nsqdCopy8<>+312(SB)/8, $0x0000000700000006
DATA nsqdCopy8<>+320(SB)/8, $0x0000000100000000
DATA nsqdCopy8<>+328(SB)/8, $0x0000000300000002
DATA nsqdCopy8<>+336(SB)/8, $0x0000000500000004
DATA nsqdCopy8<>+344(SB)/8, $0x0000000700000006
DATA nsqdCopy8<>+352(SB)/8, $0x0000000100000000
DATA nsqdCopy8<>+360(SB)/8, $0x0000000300000002
DATA nsqdCopy8<>+368(SB)/8, $0x0000000700000006
DATA nsqdCopy8<>+376(SB)/8, $0x0000000700000006
DATA nsqdCopy8<>+384(SB)/8, $0x0000000100000000
DATA nsqdCopy8<>+392(SB)/8, $0x0000000300000002
DATA nsqdCopy8<>+400(SB)/8, $0x0000000500000004
DATA nsqdCopy8<>+408(SB)/8, $0x0000000100000000
DATA nsqdCopy8<>+416(SB)/8, $0x0000000100000000
DATA nsqdCopy8<>+424(SB)/8, $0x0000000300000002
DATA nsqdCopy8<>+432(SB)/8, $0x0000000500000004
DATA nsqdCopy8<>+440(SB)/8, $0x0000000300000002
DATA nsqdCopy8<>+448(SB)/8, $0x0000000100000000
DATA nsqdCopy8<>+456(SB)/8, $0x0000000300000002
DATA nsqdCopy8<>+464(SB)/8, $0x0000000500000004
DATA nsqdCopy8<>+472(SB)/8, $0x0000000500000004
DATA nsqdCopy8<>+480(SB)/8, $0x0000000100000000
DATA nsqdCopy8<>+488(SB)/8, $0x0000000300000002
DATA nsqdCopy8<>+496(SB)/8, $0x0000000500000004
DATA nsqdCopy8<>+504(SB)/8, $0x0000000700000006
GLOBL nsqdCopy8<>(SB), RODATA|NOPTR, $512

// Shifts every qword left by 16 bits.
DATA nsqdShl16<>+0(SB)/8, $0x0504030201008080
DATA nsqdShl16<>+8(SB)/8, $0x0d0c0b0a09088080
DATA nsqdShl16<>+16(SB)/8, $0x0504030201008080
DATA nsqdShl16<>+24(SB)/8, $0x0d0c0b0a09088080
GLOBL nsqdShl16<>(SB), RODATA|NOPTR, $32

// func nsqDelDecAVX2(d *NSQDelDec, c *nsqCall) (done int)
//
// Runs whole samples of silk_noise_shape_quantizer_del_dec. Each depends on
// the one before through the warped filter, whose chain runs in general
// registers (see warpedWarpMax), and then through the quantizer. The survivor
// selection comes after both and only delays the next sample if a state is
// replaced.
//
// R12 is d, R11 is c, CX the sample, R10 the negated warping coefficient and
// DI the first row of h that the short-term prediction reads.
TEXT ·nsqDelDecAVX2(SB), NOSPLIT, $0-24
	MOVQ    d+0(FP), R12
	MOVQ    c+8(FP), R11
	MOVQ    nsqCall_negWarp(R11), R10
	VMOVDQU nsqCall_warp(R11), Y13
	VMOVDQU nsqdShl16<>(SB), Y12

	// Fill t, p and ar.
	MOVQ         nsqCall_order(R11), CX
	MOVQ         nsqCall_ar(R11), DX
	MOVQ         R12, SI
	LEAQ         NSQDelDec_SAR2Q14(R12), DI
	MOVQ         $0x4000000, AX
	VMOVQ        AX, X4
	VPBROADCASTQ X4, Y4
	VPXOR        Y3, Y3, Y3
	VPXOR        Y6, Y6, Y6

fillshape:
	VPMOVSXDQ    (DI), Y5
	VMOVDQU      Y5, NSQDelDec_t(SI)
	VPADDQ       Y4, Y5, Y7
	VPOR         Y7, Y3, Y3
	VPMULDQ      Y13, Y5, Y7
	VPSHUFB      Y12, Y6, Y6
	VPADDQ       Y6, Y7, Y7
	VMOVDQU      Y7, NSQDelDec_p(SI)
	VMOVDQA      Y5, Y6
	MOVWQSX      (DX), AX
	SHLQ         $16, AX
	VMOVQ        AX, X7
	VPBROADCASTQ X7, Y7
	VMOVDQU      Y7, NSQDelDec_ar(SI)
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
	VPADDD  nsqdBias<>(SB), X5, X5
	VPTEST  nsqdOut<>(SB), X5
	JNZ     none

	// Fill a, last coefficient first, and the past of h.
	MOVQ nsqCall_lpcOrder(R11), CX
	MOVQ nsqCall_aq12(R11), DX
	MOVQ R12, SI

filllpc:
	MOVWQSX      -2(DX)(CX*2), AX
	SHLQ         $16, AX
	VMOVQ        AX, X7
	VPBROADCASTQ X7, Y7
	VMOVDQU      Y7, NSQDelDec_a(SI)
	ADDQ         $32, SI
	DECQ         CX
	JNZ          filllpc

	MOVQ $16, CX
	MOVQ R12, SI
	LEAQ NSQDelDec_SLPCQ14(R12), DI

fillpast:
	VPMOVSXDQ (DI), Y7
	VMOVDQU   Y7, NSQDelDec_h(SI)
	ADDQ      $16, DI
	ADDQ      $32, SI
	DECQ      CX
	JNZ       fillpast

	MOVQ $16, DI
	SUBQ nsqCall_lpcOrder(R11), DI
	SHLQ $5, DI
	LEAQ NSQDelDec_h(R12)(DI*1), DI

sample:
	// X14 = LTP_pred_Q14, X15 = n_LTP_Q14
	XORL  AX, AX
	MOVQ  nsqCall_predLag(R11), SI
	TESTQ SI, SI
	JZ    noltp
	VPMOVSXDQ    (SI)(CX*4), Y0
	VPMULDQ      nsqCall_b(R11), Y0, Y0
	MOVLQSX      16(SI)(CX*4), AX
	IMULQ        nsqCall_b0(R11), AX
	SARQ         $16, AX
	VEXTRACTI128 $1, Y0, X1
	VPADDD       X1, X0, X0
	VPSHUFD      $0xEE, X0, X1
	VPADDD       X1, X0, X0
	VPEXTRD      $1, X0, BX
	LEAL         2(AX)(BX*1), AX
	SHLL         $1, AX

noltp:
	VMOVD        AX, X14
	VPBROADCASTD X14, X14
	MOVQ         nsqCall_shpLag(R11), SI
	TESTQ        SI, SI
	JZ           noharm
	MOVLQSX      (SI)(CX*4), R8
	MOVLQSX      8(SI)(CX*4), R9
	ADDQ         R8, R9
	MOVLQSX      R9, BX
	CMPQ         BX, R9
	JNE          harmsat

harm:
	IMULQ   nsqCall_harmLo(R11), BX
	SARQ    $16, BX
	MOVLQSX 4(SI)(CX*4), R8
	IMULQ   nsqCall_harmHi(R11), R8
	SARQ    $16, R8
	ADDL    R8, BX
	SHLL    $2, BX
	SUBL    BX, AX

noharm:
	VMOVD        AX, X15
	VPBROADCASTD X15, X15

	// X11 = LPC_pred_Q14
	MOVQ    nsqCall_lpcOrder(R11), R13
	MOVQ    R12, SI
	MOVQ    DI, DX
	VMOVDQU nsqCall_lpcHalf(R11), Y11

lpc:
	VMOVDQU (DX), Y0
	VMOVDQU 32(DX), Y1
	VPMULDQ NSQDelDec_a+0(SI), Y0, Y0
	VPMULDQ NSQDelDec_a+32(SI), Y1, Y1
	VPADDD  Y0, Y11, Y11
	VPADDD  Y1, Y11, Y11
	ADDQ    $64, SI
	ADDQ    $64, DX
	SUBQ    $2, R13
	JNZ     lpc
	VEXTRACTI128 $1, Y11, X0
	VSHUFPS      $0xDD, X0, X11, X11
	VPSLLD       $4, X11, X11

	// The warped chain. The last two rows also go to Y0 and Y1 directly:
	// loading them right after these stores would stall.
	CMPB nsqCall_two(R11), $0
	JNE  two
	MOVQ    NSQDelDec_p+0(R12), AX
	SARQ    $16, AX
	MOVLQSX NSQDelDec_DiffQ14+0(R12), DX
	ADDQ    DX, AX
	MOVQ    AX, NSQDelDec_t+0(R12)
	MOVQ    NSQDelDec_p+8(R12), BX
	SARQ    $16, BX
	MOVLQSX NSQDelDec_DiffQ14+4(R12), DX
	ADDQ    DX, BX
	MOVQ    BX, NSQDelDec_t+8(R12)
	MOVQ    NSQDelDec_p+16(R12), R8
	SARQ    $16, R8
	MOVLQSX NSQDelDec_DiffQ14+8(R12), DX
	ADDQ    DX, R8
	MOVQ    R8, NSQDelDec_t+16(R12)
	MOVQ    NSQDelDec_p+24(R12), R9
	SARQ    $16, R9
	MOVLQSX NSQDelDec_DiffQ14+12(R12), DX
	ADDQ    DX, R9
	MOVQ    R9, NSQDelDec_t+24(R12)
	MOVQ    R12, SI
	MOVQ    nsqCall_order(R11), R13
	SHRQ    $1, R13
	SUBQ    $2, R13
	JZ      last4

chain4:
	IMULQ R10, AX
	ADDQ  NSQDelDec_p+32(SI), AX
	SARQ  $16, AX
	MOVQ  AX, NSQDelDec_t+32(SI)
	IMULQ R10, BX
	ADDQ  NSQDelDec_p+40(SI), BX
	SARQ  $16, BX
	MOVQ  BX, NSQDelDec_t+40(SI)
	IMULQ R10, R8
	ADDQ  NSQDelDec_p+48(SI), R8
	SARQ  $16, R8
	MOVQ  R8, NSQDelDec_t+48(SI)
	IMULQ R10, R9
	ADDQ  NSQDelDec_p+56(SI), R9
	SARQ  $16, R9
	MOVQ  R9, NSQDelDec_t+56(SI)
	IMULQ R10, AX
	ADDQ  NSQDelDec_p+64(SI), AX
	SARQ  $16, AX
	MOVQ  AX, NSQDelDec_t+64(SI)
	IMULQ R10, BX
	ADDQ  NSQDelDec_p+72(SI), BX
	SARQ  $16, BX
	MOVQ  BX, NSQDelDec_t+72(SI)
	IMULQ R10, R8
	ADDQ  NSQDelDec_p+80(SI), R8
	SARQ  $16, R8
	MOVQ  R8, NSQDelDec_t+80(SI)
	IMULQ R10, R9
	ADDQ  NSQDelDec_p+88(SI), R9
	SARQ  $16, R9
	MOVQ  R9, NSQDelDec_t+88(SI)
	ADDQ  $64, SI
	DECQ  R13
	JNZ   chain4

last4:
	IMULQ R10, AX
	ADDQ  NSQDelDec_p+32(SI), AX
	SARQ  $16, AX
	MOVQ  AX, NSQDelDec_t+32(SI)
	IMULQ R10, BX
	ADDQ  NSQDelDec_p+40(SI), BX
	SARQ  $16, BX
	MOVQ  BX, NSQDelDec_t+40(SI)
	IMULQ R10, R8
	ADDQ  NSQDelDec_p+48(SI), R8
	SARQ  $16, R8
	MOVQ  R8, NSQDelDec_t+48(SI)
	IMULQ R10, R9
	ADDQ  NSQDelDec_p+56(SI), R9
	SARQ  $16, R9
	MOVQ  R9, NSQDelDec_t+56(SI)
	IMULQ R10, AX
	ADDQ  NSQDelDec_p+64(SI), AX
	SARQ  $16, AX
	MOVQ  AX, NSQDelDec_t+64(SI)
	IMULQ R10, BX
	ADDQ  NSQDelDec_p+72(SI), BX
	SARQ  $16, BX
	MOVQ  BX, NSQDelDec_t+72(SI)
	IMULQ R10, R8
	ADDQ  NSQDelDec_p+80(SI), R8
	SARQ  $16, R8
	MOVQ  R8, NSQDelDec_t+80(SI)
	IMULQ R10, R9
	ADDQ  NSQDelDec_p+88(SI), R9
	SARQ  $16, R9
	MOVQ  R9, NSQDelDec_t+88(SI)
	VMOVQ   AX, X0
	VPINSRQ $1, BX, X0, X0
	VMOVQ   R8, X5
	VPINSRQ $1, R9, X5, X5
	VINSERTI128 $1, X5, Y0, Y0
	IMULQ R10, AX
	ADDQ  NSQDelDec_p+96(SI), AX
	SARQ  $16, AX
	MOVQ  AX, NSQDelDec_t+96(SI)
	IMULQ R10, BX
	ADDQ  NSQDelDec_p+104(SI), BX
	SARQ  $16, BX
	MOVQ  BX, NSQDelDec_t+104(SI)
	IMULQ R10, R8
	ADDQ  NSQDelDec_p+112(SI), R8
	SARQ  $16, R8
	MOVQ  R8, NSQDelDec_t+112(SI)
	IMULQ R10, R9
	ADDQ  NSQDelDec_p+120(SI), R9
	SARQ  $16, R9
	MOVQ  R9, NSQDelDec_t+120(SI)
	VMOVQ   AX, X1
	VPINSRQ $1, BX, X1, X1
	VMOVQ   R8, X5
	VPINSRQ $1, R9, X5, X5
	VINSERTI128 $1, X5, Y1, Y1

shape:
	// X2 = n_AR_Q14, summed in the high halves; and p for the next sample
	MOVQ         R12, SI
	MOVQ         nsqCall_order(R11), R13
	MOVQ         R13, AX
	SHLQ         $31, AX
	SHRQ         $1, R13
	VMOVQ        AX, X2
	VPBROADCASTQ X2, Y2
	VPXOR        Y6, Y6, Y6
	DECQ         R13

sum:
	VMOVDQU NSQDelDec_t+0(SI), Y4
	VPMULDQ NSQDelDec_ar+0(SI), Y4, Y7
	VPADDD  Y7, Y2, Y2
	VPMULDQ Y13, Y4, Y8
	VPSHUFB Y12, Y6, Y6
	VPADDQ  Y6, Y8, Y8
	VMOVDQU Y8, NSQDelDec_p+0(SI)
	VMOVDQU NSQDelDec_t+32(SI), Y6
	VPMULDQ NSQDelDec_ar+32(SI), Y6, Y7
	VPADDD  Y7, Y2, Y2
	VPMULDQ Y13, Y6, Y8
	VPSHUFB Y12, Y4, Y4
	VPADDQ  Y4, Y8, Y8
	VMOVDQU Y8, NSQDelDec_p+32(SI)
	ADDQ    $64, SI
	DECQ    R13
	JNZ     sum
	VPMULDQ NSQDelDec_ar+0(SI), Y0, Y7
	VPADDD  Y7, Y2, Y2
	VPMULDQ Y13, Y0, Y8
	VPSHUFB Y12, Y6, Y6
	VPADDQ  Y6, Y8, Y8
	VMOVDQU Y8, NSQDelDec_p+0(SI)
	VPMULDQ NSQDelDec_ar+32(SI), Y1, Y7
	VPADDD  Y7, Y2, Y2
	VPMULDQ Y13, Y1, Y8
	VPSHUFB Y12, Y0, Y0
	VPADDQ  Y0, Y8, Y8
	VMOVDQU Y8, NSQDelDec_p+32(SI)
	VPMOVSXDQ    NSQDelDec_LFARQ14(R12), Y5
	VPMULDQ      nsqCall_tilt(R11), Y5, Y6
	VPSLLD       $1, Y2, Y2
	VPADDD       Y6, Y2, Y2
	VPSLLD       $2, Y2, Y2
	VEXTRACTI128 $1, Y2, X6
	VSHUFPS      $0xDD, X6, X2, X2

	// X3 = n_LF_Q14
	MOVQ         nsqCall_index(R11), DX
	SHLQ         $4, DX
	VPMOVSXDQ    NSQDelDec_ShapeQ14(R12)(DX*1), Y3
	VPMULDQ      nsqCall_lfLo(R11), Y3, Y3
	VPMULDQ      nsqCall_lfHi(R11), Y5, Y5
	VPADDD       Y5, Y3, Y3
	VEXTRACTI128 $1, Y3, X5
	VSHUFPS      $0xDD, X5, X3, X3
	VPSLLD       $2, X3, X3

	// X0 = seeds, X1 = lanes with a negative one
	VMOVDQU NSQDelDec_Seed(R12), X0
	VPMULLD nsqdMul<>(SB), X0, X0
	VPADDD  nsqdAdd<>(SB), X0, X0
	VPSRAD  $31, X0, X1

	// X4 = ADD_SAT32(n_AR, n_LF)
	VPADDD X3, X2, X4
	VPXOR  X4, X2, X5
	VPXOR  X4, X3, X6
	VPAND  X5, X6, X5
	VPSRAD    $31, X2, X6
	VPXOR     nsqdMax<>(SB), X6, X6
	VBLENDVPS X5, X6, X4, X4

	// X6 = SUB_SAT32(n_LTP + LPC_pred, X4)
	VPADDD X11, X15, X5
	VPSUBD X4, X5, X6
	VPXOR  X4, X5, X7
	VPXOR  X6, X5, X8
	VPAND  X7, X8, X7
	VPSRAD    $31, X5, X8
	VPXOR     nsqdMax<>(SB), X8, X8
	VBLENDVPS X7, X8, X6, X6

	// X5 = r_Q10
	MOVQ         nsqCall_x(R11), SI
	VPBROADCASTD (SI)(CX*4), X9
	VPSRAD       $3, X6, X6
	VPADDD       nsqdOne<>(SB), X6, X6
	VPSRAD       $1, X6, X6
	VPSUBD       X6, X9, X5
	VPXOR        X1, X5, X5
	VPSUBD       X1, X5, X5
	VPMAXSD      nsqdLo<>(SB), X5, X5
	VPMINSD      nsqdHi<>(SB), X5, X5

	// X7 = q1_Q0: the residual less the offset, pulled towards zero by at
	// most rdo (zero unless Lambda_Q10 > 2048), rounded down
	VPSUBD  nsqCall_offset(R11), X5, X6
	VPSRAD  $31, X6, X7
	VPSUBD  X7, X6, X7
	VPMAXSD nsqCall_negRdo(R11), X7, X7
	VPMINSD nsqCall_rdo(R11), X7, X7
	VPSUBD  X7, X6, X7
	VPSRAD  $10, X7, X7

	// X7 = q1_Q10, X8 = q2_Q10: v*1024 - 80*sign(v) + offset for q1_Q0 and
	// the next level; X9 and X10 their magnitudes
	VPADDD  nsqdOne<>(SB), X7, X8
	VMOVDQU nsqdAdj<>(SB), X4
	VPSIGND X7, X4, X6
	VPSIGND X8, X4, X4
	VPSRAD  $31, X7, X9
	VPSRAD  $31, X8, X10
	VPSLLD  $10, X7, X7
	VPSLLD  $10, X8, X8
	VPSUBD  X6, X7, X7
	VPSUBD  X4, X8, X8
	VPADDD  nsqCall_offset(R11), X7, X7
	VPADDD  nsqCall_offset(R11), X8, X8

	// X9 = rd1_Q10, X10 = rd2_Q10: magnitude*lambda + error^2 on 16 bits
	VPXOR    X9, X7, X4
	VPSUBD   X9, X4, X9
	VPXOR    X10, X8, X4
	VPSUBD   X10, X4, X10
	VPSUBD   X7, X5, X4
	VPSUBD   X8, X5, X5
	VPSLLD   $16, X4, X4
	VPSLLD   $16, X5, X5
	VPBLENDW $0xAA, X4, X9, X9
	VPBLENDW $0xAA, X5, X10, X10
	VPBLENDW $0x55, nsqCall_lambda(R11), X4, X4
	VPBLENDW $0x55, nsqCall_lambda(R11), X5, X5
	VPMADDWD X4, X9, X9
	VPMADDWD X5, X10, X10
	VPSRAD   $10, X9, X9
	VPSRAD   $10, X10, X10

	// Order the two: X4, X6 the better level and cost, X5, X7 the other
	VPCMPGTD  X9, X10, X6
	VPBLENDVB X6, X7, X8, X4
	VPBLENDVB X6, X8, X7, X5
	VMOVDQU   NSQDelDec_RDQ10(R12), X8
	VPMINSD   X9, X10, X6
	VPMAXSD   X9, X10, X7
	VPADDD    X8, X6, X6
	VPADDD    X8, X7, X7

	// R8 = the new sample's row, R9 = the row to put out, in bytes
	MOVQ nsqCall_index(R11), R8
	DECQ R8
	JGE  index
	MOVQ $39, R8

index:
	MOVQ    R8, nsqCall_index(R11)
	MOVQ    nsqCall_delay(R11), R9
	ADDQ    R8, R9
	LEAQ    -40(R9), BX
	CMPQ    R9, $40
	CMOVQGE BX, R9

	// AX = the winner
	VPMAXSD   nsqCall_liveMin(R11), X6, X8
	VPSHUFD   $0x4E, X8, X9
	VPMINSD   X9, X8, X9
	VPSHUFD   $0xB1, X9, X10
	VPMINSD   X10, X9, X9
	VPCMPEQD  X9, X8, X8
	VMOVMSKPS X8, AX
	BSFL      AX, AX

	// Penalise the states whose delayed random state differs
	MOVQ      R9, BX
	SHLQ      $4, BX
	VPMOVZXBD NSQDelDec_Lane(R12)(R9*4), X8
	VMOVDQU   NSQDelDec_RandState(R12)(BX*1), X9
	VPERMILPS X8, X9, X8
	MOVQ      AX, DX
	SHLQ      $4, DX
	LEAQ      nsqdDup<>(SB), SI
	VPSHUFB   (SI)(DX*1), X8, X9
	VPCMPEQD  X9, X8, X8
	VPANDN    nsqdPen<>(SB), X8, X8
	VPADDD    X8, X6, X6
	VPADDD    X8, X7, X7

	// The worst of the better costs against the best of the others
	VPMINSD   nsqCall_liveMax(R11), X6, X8
	VPSHUFD   $0x4E, X8, X9
	VPMAXSD   X9, X8, X9
	VPSHUFD   $0xB1, X9, X10
	VPMAXSD   X10, X9, X9
	VPCMPEQD  X9, X8, X8
	VMOVD     X9, SI
	VPMAXSD   nsqCall_liveMin(R11), X7, X10
	VPSHUFD   $0x4E, X10, X9
	VPMINSD   X9, X10, X9
	VPSHUFD   $0xB1, X9, X13
	VPMINSD   X13, X9, X9
	VMOVD     X9, DX
	CMPL      DX, SI
	JLT       replace

survivors:
	// X8 = xq_Q14, X9 = Diff_Q14, X13 = LPC_exc_Q14
	MOVQ         nsqCall_x(R11), SI
	VPBROADCASTD (SI)(CX*4), X9
	VPSLLD       $4, X9, X9
	VPSLLD       $4, X4, X13
	VPXOR        X1, X13, X13
	VPSUBD       X1, X13, X13
	VPADDD       X14, X13, X13
	VPADDD       X11, X13, X8
	VPSUBD       X9, X8, X9
	VMOVDQU      X9, NSQDelDec_DiffQ14(R12)

	// X10 = LF_AR_Q14, X5 = sLTP_shp_Q14
	VPSUBD  X2, X9, X10
	VMOVDQU X10, NSQDelDec_LFARQ14(R12)
	VPSUBD  X3, X10, X5
	VPXOR   X3, X10, X7
	VPXOR   X5, X10, X2
	VPAND   X2, X7, X7
	VPSRAD    $31, X10, X2
	VPXOR     nsqdMax<>(SB), X2, X2
	VBLENDVPS X7, X2, X5, X5

	// Put out the winner's delayed sample
	CMPQ CX, nsqCall_from(R11)
	JLT  store
	LEAQ (R12)(R9*4), DX
	MOVBLZX NSQDelDec_Lane(DX)(AX*1), DX
	MOVQ    R9, BX
	SHLQ    $2, BX
	ADDQ    DX, BX // dword index in the rings

	MOVL    NSQDelDec_QQ10(R12)(BX*4), DX
	SARL    $9, DX
	INCL    DX
	SARL    $1, DX
	MOVQ    nsqCall_pulsesBase(R11), AX
	ADDQ    CX, AX
	MOVQ    nsqCall_pulses(R11), SI
	MOVW    DX, (SI)(AX*2)

	MOVLQSX NSQDelDec_XQQ14(R12)(BX*4), DX
	MOVLQSX NSQDelDec_GainQ10(R12)(R9*4), SI
	IMULQ   SI, DX
	SARQ    $16, DX
	SARL    $7, DX
	INCL    DX
	SARL    $1, DX
	MOVWLSX DX, AX
	CMPL    AX, DX
	JNE     xqsat

xq:
	MOVQ nsqCall_xqBase(R11), DX
	ADDQ CX, DX
	MOVQ nsqCall_xq(R11), SI
	MOVW AX, (SI)(DX*2)

	MOVL NSQDelDec_ShapeQ14(R12)(BX*4), DX
	MOVQ nsqCall_shpBase(R11), AX
	ADDQ CX, AX
	MOVQ nsqCall_shp(R11), SI
	MOVL DX, (SI)(AX*4)
	MOVL NSQDelDec_PredQ15(R12)(BX*4), DX
	MOVQ nsqCall_predBase(R11), AX
	ADDQ CX, AX
	MOVQ nsqCall_pred(R11), SI
	MOVL DX, (SI)(AX*4)

store:
	MOVL      nsqCall_gain(R11), DX
	MOVL      DX, NSQDelDec_GainQ10(R12)(R8*4)
	MOVL      nsqdOwn<>(SB), DX
	MOVL      DX, NSQDelDec_Lane(R12)(R8*4)
	SHLQ      $4, R8
	VMOVDQU   X8, NSQDelDec_XQQ14(R12)(R8*1)
	VMOVDQU   X4, NSQDelDec_QQ10(R12)(R8*1)
	VMOVDQU   X5, NSQDelDec_ShapeQ14(R12)(R8*1)
	VPSLLD    $1, X13, X13
	VMOVDQU   X13, NSQDelDec_PredQ15(R12)(R8*1)
	VPADDD    nsqdRound<>(SB), X4, X4
	VPSRAD    $10, X4, X4
	VPADDD    X4, X0, X0
	VMOVDQU   X0, NSQDelDec_Seed(R12)
	VMOVDQU   X0, NSQDelDec_RandState(R12)(R8*1)
	VMOVDQU   X6, NSQDelDec_RDQ10(R12)
	MOVQ      CX, DX
	SHLQ      $5, DX
	VPMOVSXDQ X8, Y8
	VMOVDQU   Y8, (NSQDelDec_h+512)(R12)(DX*1)
	VMOVDQU   nsqCall_warp(R11), Y13

	INCQ CX
	ADDQ $32, DI

	// Stop if the filter might leave its range
	VPADDD nsqdBias<>(SB), X9, X9
	VPTEST nsqdOut<>(SB), X9
	JNZ    finish
	TESTQ  $3, CX
	JZ     check

next:
	CMPQ CX, nsqCall_length(R11)
	JLT  sample

finish:
	// Bring SAR2Q14 and the last 16 rows of SLPCQ14 up to date.
	MOVQ nsqCall_order(R11), R13
	MOVQ R12, SI
	LEAQ NSQDelDec_SAR2Q14(R12), DX

backshape:
	VMOVDQU      NSQDelDec_t(SI), Y0
	VEXTRACTI128 $1, Y0, X1
	VSHUFPS      $0x88, X1, X0, X0
	VMOVDQU      X0, (DX)
	ADDQ         $32, SI
	ADDQ         $16, DX
	DECQ         R13
	JNZ          backshape

	MOVQ CX, SI
	SHLQ $4, SI
	LEAQ NSQDelDec_SLPCQ14(R12)(SI*1), DX
	LEAQ NSQDelDec_h(R12)(SI*2), SI
	MOVQ $16, R13

backlpc:
	VMOVDQU      (SI), Y0
	VEXTRACTI128 $1, Y0, X1
	VSHUFPS      $0x88, X1, X0, X0
	VMOVDQU      X0, (DX)
	ADDQ         $32, SI
	ADDQ         $16, DX
	DECQ         R13
	JNZ          backlpc

	MOVQ CX, done+16(FP)
	VZEROUPPER
	RET

none:
	MOVQ $0, done+16(FP)
	VZEROUPPER
	RET

two:
	MOVQ    NSQDelDec_p+0(R12), AX
	SARQ    $16, AX
	MOVLQSX NSQDelDec_DiffQ14+0(R12), DX
	ADDQ    DX, AX
	MOVQ    AX, NSQDelDec_t+0(R12)
	MOVQ    NSQDelDec_p+8(R12), BX
	SARQ    $16, BX
	MOVLQSX NSQDelDec_DiffQ14+4(R12), DX
	ADDQ    DX, BX
	MOVQ    BX, NSQDelDec_t+8(R12)
	MOVQ    R12, SI
	MOVQ    nsqCall_order(R11), R13
	SHRQ    $1, R13
	SUBQ    $2, R13
	JZ      last2

chain2:
	IMULQ R10, AX
	ADDQ  NSQDelDec_p+32(SI), AX
	SARQ  $16, AX
	MOVQ  AX, NSQDelDec_t+32(SI)
	IMULQ R10, BX
	ADDQ  NSQDelDec_p+40(SI), BX
	SARQ  $16, BX
	MOVQ  BX, NSQDelDec_t+40(SI)
	IMULQ R10, AX
	ADDQ  NSQDelDec_p+64(SI), AX
	SARQ  $16, AX
	MOVQ  AX, NSQDelDec_t+64(SI)
	IMULQ R10, BX
	ADDQ  NSQDelDec_p+72(SI), BX
	SARQ  $16, BX
	MOVQ  BX, NSQDelDec_t+72(SI)
	ADDQ  $64, SI
	DECQ  R13
	JNZ   chain2

last2:
	IMULQ R10, AX
	ADDQ  NSQDelDec_p+32(SI), AX
	SARQ  $16, AX
	MOVQ  AX, NSQDelDec_t+32(SI)
	IMULQ R10, BX
	ADDQ  NSQDelDec_p+40(SI), BX
	SARQ  $16, BX
	MOVQ  BX, NSQDelDec_t+40(SI)
	IMULQ R10, AX
	ADDQ  NSQDelDec_p+64(SI), AX
	SARQ  $16, AX
	MOVQ  AX, NSQDelDec_t+64(SI)
	IMULQ R10, BX
	ADDQ  NSQDelDec_p+72(SI), BX
	SARQ  $16, BX
	MOVQ  BX, NSQDelDec_t+72(SI)
	VMOVQ   AX, X0
	VPINSRQ $1, BX, X0, X0
	IMULQ R10, AX
	ADDQ  NSQDelDec_p+96(SI), AX
	SARQ  $16, AX
	MOVQ  AX, NSQDelDec_t+96(SI)
	IMULQ R10, BX
	ADDQ  NSQDelDec_p+104(SI), BX
	SARQ  $16, BX
	MOVQ  BX, NSQDelDec_t+104(SI)
	VMOVQ   AX, X1
	VPINSRQ $1, BX, X1, X1
	JMP shape

harmsat:
	MOVQ R9, BX
	SARQ $63, BX
	XORL $0x7fffffff, BX
	MOVLQSX BX, BX
	JMP  harm

xqsat:
	SARL $31, DX
	MOVL DX, AX
	XORL $0x7fff, AX
	JMP  xq

check:
	MOVQ         nsqCall_order(R11), R13
	MOVQ         R12, SI
	MOVQ         $0x4000000, DX
	VMOVQ        DX, X4
	VPBROADCASTQ X4, Y4
	VPXOR        Y3, Y3, Y3

checkrow:
	VPADDQ NSQDelDec_t+0(SI), Y4, Y5
	VPADDQ NSQDelDec_t+32(SI), Y4, Y6
	VPOR   Y5, Y3, Y3
	VPOR   Y6, Y3, Y3
	ADDQ   $64, SI
	SUBQ   $2, R13
	JNZ    checkrow
	VPSRLQ $27, Y3, Y3
	VPTEST Y3, Y3
	JNZ    finish
	JMP    next

replace:
	// State SI, with the highest cost, becomes a copy of DX, whose second
	// choice costs less.
	VPCMPEQD  X9, X10, X9
	VMOVMSKPS X8, SI
	VMOVMSKPS X9, DX
	BSFL      SI, SI
	BSFL      DX, DX
	MOVL      NSQDelDec_SeedInit(R12)(DX*4), BX
	MOVL      BX, NSQDelDec_SeedInit(R12)(SI*4)
	LEAQ      (DX)(SI*4), BX
	SHLQ      $4, SI
	SHLQ      $4, DX
	SHLQ      $4, BX
	LEAQ      nsqdDup<>(SB), R13
	VPSHUFB   (R13)(DX*1), X5, X5
	VPSHUFB   (R13)(DX*1), X7, X7
	LEAQ      nsqdLane<>(SB), R13
	VMOVDQU   (R13)(SI*1), X8
	VPBLENDVB X8, X5, X4, X4
	VPBLENDVB X8, X7, X6, X6
	LEAQ      nsqdCopy4<>(SB), R13
	VMOVDQU   (R13)(BX*1), X8
	VPSHUFB   X8, X0, X0
	VPSHUFB   X8, X1, X1
	VPSHUFB   X8, X2, X2
	VPSHUFB   X8, X3, X3
	VPSHUFB   X8, X11, X11

	LEAQ           nsqdCopy1<>(SB), R13
	VBROADCASTI128 (R13)(BX*1), Y8
	VMOVDQU (NSQDelDec_Lane+0)(R12), Y9
	VPSHUFB Y8, Y9, Y9
	VMOVDQU Y9, (NSQDelDec_Lane+0)(R12)
	VMOVDQU (NSQDelDec_Lane+32)(R12), Y9
	VPSHUFB Y8, Y9, Y9
	VMOVDQU Y9, (NSQDelDec_Lane+32)(R12)
	VMOVDQU (NSQDelDec_Lane+64)(R12), Y9
	VPSHUFB Y8, Y9, Y9
	VMOVDQU Y9, (NSQDelDec_Lane+64)(R12)
	VMOVDQU (NSQDelDec_Lane+96)(R12), Y9
	VPSHUFB Y8, Y9, Y9
	VMOVDQU Y9, (NSQDelDec_Lane+96)(R12)
	VMOVDQU (NSQDelDec_Lane+128)(R12), Y9
	VPSHUFB Y8, Y9, Y9
	VMOVDQU Y9, (NSQDelDec_Lane+128)(R12)

	LEAQ    nsqdCopy8<>(SB), R13
	VMOVDQU (R13)(BX*2), Y8
	MOVQ    nsqCall_order(R11), R13
	MOVQ    R12, SI

copyshape:
	VPERMD  NSQDelDec_t+0(SI), Y8, Y9
	VPERMD  NSQDelDec_p+0(SI), Y8, Y10
	VMOVDQU Y9, NSQDelDec_t+0(SI)
	VMOVDQU Y10, NSQDelDec_p+0(SI)
	VPERMD  NSQDelDec_t+32(SI), Y8, Y9
	VPERMD  NSQDelDec_p+32(SI), Y8, Y10
	VMOVDQU Y9, NSQDelDec_t+32(SI)
	VMOVDQU Y10, NSQDelDec_p+32(SI)
	ADDQ    $64, SI
	SUBQ    $2, R13
	JNZ     copyshape

	// Rows CX to CX+15 of h
	MOVQ CX, SI
	SHLQ $5, SI
	LEAQ NSQDelDec_h(R12)(SI*1), SI
	MOVQ $8, R13

copylpc:
	VPERMD  (SI), Y8, Y9
	VPERMD  32(SI), Y8, Y10
	VMOVDQU Y9, (SI)
	VMOVDQU Y10, 32(SI)
	ADDQ    $64, SI
	DECQ    R13
	JNZ     copylpc
	JMP     survivors
