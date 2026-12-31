//go:build amd64 && !purego

#include "textflag.h"
#include "go_asm.h"

// func ltpResidual32AVX(dst, x, past, b *float32, gain float32, blocks int)
TEXT ·ltpResidual32AVX(SB), NOSPLIT, $0-48
	MOVQ         dst+0(FP), DI
	MOVQ         x+8(FP), SI
	MOVQ         past+16(FP), DX
	MOVQ         b+24(FP), R8
	MOVQ         blocks+40(FP), CX
	VBROADCASTSS 0(R8), Y8
	VBROADCASTSS 4(R8), Y9
	VBROADCASTSS 8(R8), Y10
	VBROADCASTSS 12(R8), Y11
	VBROADCASTSS 16(R8), Y12
	VBROADCASTSS gain+32(FP), Y13

ltpblock:
	VMOVUPS (SI), Y0
	VMULPS  16(DX), Y8, Y1
	VSUBPS  Y1, Y0, Y0
	VMULPS  12(DX), Y9, Y2
	VSUBPS  Y2, Y0, Y0
	VMULPS  8(DX), Y10, Y3
	VSUBPS  Y3, Y0, Y0
	VMULPS  4(DX), Y11, Y4
	VSUBPS  Y4, Y0, Y0
	VMULPS  (DX), Y12, Y5
	VSUBPS  Y5, Y0, Y0
	VMULPS  Y13, Y0, Y0
	VMOVUPS Y0, (DI)
	ADDQ    $32, SI
	ADDQ    $32, DX
	ADDQ    $32, DI
	DECQ    CX
	JNE     ltpblock
	VZEROUPPER
	RET

DATA foldRev<>+0(SB)/8, $0x0000000600000007
DATA foldRev<>+8(SB)/8, $0x0000000400000005
DATA foldRev<>+16(SB)/8, $0x0000000200000003
DATA foldRev<>+24(SB)/8, $0x0000000000000001
GLOBL foldRev<>(SB), RODATA|NOPTR, $32

// FOLD adds to Y0 the products of the eight samples at off and their mirror
// images at mir. Only the even dwords of Y0 are sums.
#define FOLD(off, mir, even, odd) \
	VPERMD   mir(BX), Y15, Y1; \
	VPADDD   off(BX), Y1, Y1;  \
	VPMULDQ  even, Y1, Y2;     \
	VPSRLQ   $32, Y1, Y1;      \
	VPMULDQ  odd, Y1, Y1;      \
	VPSRLQ   $16, Y2, Y2;      \
	VPSRLQ   $16, Y1, Y1;      \
	VPADDD   Y2, Y0, Y0;       \
	VPADDD   Y1, Y0, Y0

// ROUND stores the rounded and saturated sum of Y0.
#define ROUND \
	VEXTRACTI128 $1, Y0, X1; \
	VPADDD       X1, X0, X0; \
	VPSHUFD      $0xee, X0, X1; \
	VPADDD       X1, X0, X0; \
	VPSRAD       $5, X0, X0; \
	VPSUBD       X14, X0, X0; \
	VPSRAD       $1, X0, X0; \
	VPACKSSDW    X0, X0, X0; \
	VMOVD        X0, AX; \
	MOVW         AX, (DI); \
	ADDQ         $2, DI

// func decimateFoldAVX2(dst *int16, buf *int32, f *FIRFold, n int, incQ16 int)
TEXT ·decimateFoldAVX2(SB), NOSPLIT, $0-40
	MOVQ     dst+0(FP), DI
	MOVQ     buf+8(FP), SI
	MOVQ     f+16(FP), DX
	MOVQ     n+24(FP), CX
	MOVQ     incQ16+32(FP), R8
	VMOVDQU  foldRev<>(SB), Y15
	VPCMPEQD Y14, Y14, Y14
	VMOVDQU  FIRFold_coef+0(DX), Y8
	VMOVDQU  FIRFold_coef+32(DX), Y9
	VMOVDQU  FIRFold_coef+64(DX), Y10
	VPSRLQ   $32, Y8, Y11
	VPSRLQ   $32, Y9, Y12
	VPSRLQ   $32, Y10, Y13
	XORQ     R9, R9
	CMPQ     FIRFold_order(DX), $36
	JNE      fold24

fold36:
	MOVQ  R9, BX
	SHRQ  $16, BX
	LEAQ  (SI)(BX*4), BX
	ADDQ  R8, R9
	VPXOR Y0, Y0, Y0
	FOLD(0, 112, Y8, Y11)
	FOLD(32, 80, Y9, Y12)
	FOLD(64, 48, Y10, Y13)
	ROUND
	DECQ  CX
	JNE   fold36
	VZEROUPPER
	RET

fold24:
	MOVQ  R9, BX
	SHRQ  $16, BX
	LEAQ  (SI)(BX*4), BX
	ADDQ  R8, R9
	VPXOR Y0, Y0, Y0
	FOLD(0, 64, Y8, Y11)
	FOLD(32, 32, Y9, Y12)
	ROUND
	DECQ  CX
	JNE   fold24
	VZEROUPPER
	RET

// func polyQ16AVX2(y *[8]int32, p, q *[9]int32, x *[8]int32, dd int)
TEXT ·polyQ16AVX2(SB), NOSPLIT, $0-40
	MOVQ         y+0(FP), DI
	MOVQ         p+8(FP), SI
	MOVQ         q+16(FP), DX
	MOVQ         x+24(FP), R8
	MOVQ         dd+32(FP), CX
	VPMOVSXDQ    0(R8), Y0
	VPMOVSXDQ    16(R8), Y1
	VPBROADCASTD (SI)(CX*4), Y2
	VPBROADCASTD (DX)(CX*4), Y3
	TESTQ        CX, CX
	JEQ          polydone

polystep:
	VPBROADCASTD -4(SI)(CX*4), Y4
	VPBROADCASTD -4(DX)(CX*4), Y5
	VPMULDQ      Y0, Y2, Y2
	VPMULDQ      Y1, Y3, Y3
	VPSRLQ       $16, Y2, Y2
	VPSRLQ       $16, Y3, Y3
	VPADDD       Y4, Y2, Y2
	VPADDD       Y5, Y3, Y3
	DECQ         CX
	JNE          polystep

polydone:
	VSHUFPS $0x88, Y3, Y2, Y2
	VPERMQ  $0xd8, Y2, Y2
	VMOVDQU Y2, (DI)
	VZEROUPPER
	RET

// Lane masks for updating the leading 0..4 float64 entries of the tail block.
DATA burgMask<>+0(SB)/8, $0
DATA burgMask<>+8(SB)/8, $0
DATA burgMask<>+16(SB)/8, $0
DATA burgMask<>+24(SB)/8, $0
DATA burgMask<>+32(SB)/8, $-1
DATA burgMask<>+40(SB)/8, $0
DATA burgMask<>+48(SB)/8, $0
DATA burgMask<>+56(SB)/8, $0
DATA burgMask<>+64(SB)/8, $-1
DATA burgMask<>+72(SB)/8, $-1
DATA burgMask<>+80(SB)/8, $0
DATA burgMask<>+88(SB)/8, $0
DATA burgMask<>+96(SB)/8, $-1
DATA burgMask<>+104(SB)/8, $-1
DATA burgMask<>+112(SB)/8, $-1
DATA burgMask<>+120(SB)/8, $0
DATA burgMask<>+128(SB)/8, $-1
DATA burgMask<>+136(SB)/8, $-1
DATA burgMask<>+144(SB)/8, $-1
DATA burgMask<>+152(SB)/8, $-1
GLOBL burgMask<>(SB), RODATA|NOPTR, $160

// BURGROW subtracts the products of one subframe from the four entries in
// Y0 to Y3. off is its offset in head and tail; t1 and t2 are its sums.
#define BURGROW(off, t1, t2) \
	VBROADCASTSS off(R8), X4;     \
	VBROADCASTSS off(R9), X5;     \
	VMULPS       off+4(R10), X4, X4; \
	VMULPS       off+4(R11), X5, X5; \
	VCVTPS2PD    X4, Y4;          \
	VCVTPS2PD    X5, Y5;          \
	VSUBPD       Y4, Y0, Y0;      \
	VSUBPD       Y5, Y1, Y1;      \
	VCVTPS2PD    off(R10), Y6;    \
	VCVTPS2PD    off(R11), Y7;    \
	VMULPD       t1, Y6, Y6;      \
	VMULPD       t2, Y7, Y7;      \
	VSUBPD       Y6, Y2, Y2;      \
	VSUBPD       Y7, Y3, Y3

// func burgStepAVX(b *Burg, n int)
TEXT ·burgStepAVX(SB), NOSPLIT, $0-16
	MOVQ b+0(FP), DI
	MOVQ n+8(FP), CX

	// The prediction errors of the subframes, side by side.
	MOVQ    CX, AX
	SHLQ    $5, AX
	LEAQ    Burg_headT(DI)(AX*1), R8
	LEAQ    Burg_tailT(DI)(AX*1), R9
	VMOVUPD (R8), Y0
	VMOVUPD (R9), Y1
	LEAQ    Burg_Af(DI), DX
	MOVQ    CX, BX
	TESTQ   BX, BX
	JEQ     burgsums

burgpred:
	VBROADCASTSD (DX), Y2
	VMULPD       -32(R8), Y2, Y3
	VMULPD       -32(R9), Y2, Y4
	VADDPD       Y3, Y0, Y0
	VADDPD       Y4, Y1, Y1
	ADDQ         $8, DX
	SUBQ         $32, R8
	SUBQ         $32, R9
	DECQ         BX
	JNE          burgpred

burgsums:
	VPERM2F128 $0x00, Y0, Y0, Y2
	VPERM2F128 $0x11, Y0, Y0, Y3
	VPERMILPD  $0x0, Y2, Y8
	VPERMILPD  $0xf, Y2, Y9
	VPERMILPD  $0x0, Y3, Y10
	VPERMILPD  $0xf, Y3, Y11
	VPERM2F128 $0x00, Y1, Y1, Y2
	VPERM2F128 $0x11, Y1, Y1, Y3
	VPERMILPD  $0x0, Y2, Y12
	VPERMILPD  $0xf, Y2, Y13
	VPERMILPD  $0x0, Y3, Y14
	VPERMILPD  $0xf, Y3, Y15

	// Sample n of the subframes is at R8 and R9, the ones before it follow.
	MOVQ $(const_BurgOrder-1), AX
	SUBQ CX, AX
	LEAQ Burg_head(DI)(AX*4), R8
	LEAQ Burg_tail(DI)(AX*4), R9
	MOVQ R8, R10
	MOVQ R9, R11
	MOVQ Burg_subframes(DI), BX
	SHRQ $2, CX
	INCQ CX

burgblock:
	VMOVUPD Burg_CFirst(DI), Y0
	VMOVUPD Burg_CLast(DI), Y1
	VMOVUPD Burg_CAf(DI), Y2
	VMOVUPD Burg_CAb(DI), Y3
	BURGROW(0, Y8, Y12)
	CMPQ    BX, $1
	JLE     burgstore
	BURGROW(128, Y9, Y13)
	CMPQ    BX, $2
	JLE     burgstore
	BURGROW(256, Y10, Y14)
	CMPQ    BX, $3
	JLE     burgstore
	BURGROW(384, Y11, Y15)

burgstore:
	CMPQ    CX, $1
	JEQ     burgmasked
	VMOVUPD Y0, Burg_CFirst(DI)
	VMOVUPD Y1, Burg_CLast(DI)
	VMOVUPD Y2, Burg_CAf(DI)
	VMOVUPD Y3, Burg_CAb(DI)
	ADDQ    $32, DI
	ADDQ    $16, R10
	ADDQ    $16, R11
	DECQ    CX
	JNE     burgblock

burgmasked:
	MOVQ      n+8(FP), AX
	ANDQ      $3, AX
	SHLQ      $5, AX
	LEAQ      burgMask<>(SB), DX
	VMOVUPD   (DX)(AX*1), Y4
	VMOVUPD   32(DX)(AX*1), Y5
	VMOVUPD   Burg_CFirst(DI), Y6
	VBLENDVPD Y4, Y0, Y6, Y0
	VMOVUPD   Burg_CLast(DI), Y6
	VBLENDVPD Y4, Y1, Y6, Y1
	VMOVUPD   Burg_CAf(DI), Y6
	VBLENDVPD Y5, Y2, Y6, Y2
	VMOVUPD   Burg_CAb(DI), Y6
	VBLENDVPD Y5, Y3, Y6, Y3
	VMOVUPD   Y0, Burg_CFirst(DI)
	VMOVUPD   Y1, Burg_CLast(DI)
	VMOVUPD   Y2, Burg_CAf(DI)
	VMOVUPD   Y3, Burg_CAb(DI)
	VZEROUPPER
	RET
