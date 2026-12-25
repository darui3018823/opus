//go:build amd64 && !purego

#include "textflag.h"

// LTPTAP adds SMULWB(s[i+j], tap) for eight i: the high halves of the
// products of the even samples go into Y0, those of the odd ones into Y1.
#define LTPTAP(j, tap) \
	VPMULDQ (4*j)(SI)(CX*4), tap, Y2   \
	VPMULDQ (4*j+4)(SI)(CX*4), tap, Y3 \
	VPADDD  Y2, Y0, Y0                 \
	VPADDD  Y3, Y1, Y1

// func ltpSynth8AVX2(s, exc, res, out *int32, b *[5]int32, n int)
TEXT ·ltpSynth8AVX2(SB), NOSPLIT, $0-48
	MOVQ         s+0(FP), SI
	MOVQ         exc+8(FP), DX
	MOVQ         res+16(FP), DI
	MOVQ         out+24(FP), R8
	MOVQ         b+32(FP), R9
	MOVQ         n+40(FP), R10
	VPBROADCASTD 0(R9), Y4
	VPBROADCASTD 4(R9), Y5
	VPBROADCASTD 8(R9), Y6
	VPBROADCASTD 12(R9), Y7
	VPBROADCASTD 16(R9), Y8
	VPCMPEQD     Y9, Y9, Y9
	VPSRLD       $31, Y9, Y9
	VPSLLD       $1, Y9, Y9      // the bias 2
	XORQ         CX, CX

ltploop:
	VPMULDQ  16(SI)(CX*4), Y4, Y0
	VPMULDQ  20(SI)(CX*4), Y4, Y1
	LTPTAP(3, Y5)
	LTPTAP(2, Y6)
	LTPTAP(1, Y7)
	LTPTAP(0, Y8)
	VPSRLQ   $32, Y0, Y0
	VPBLENDD $0xAA, Y1, Y0, Y0
	VPADDD   Y9, Y0, Y0
	VPADDD   Y0, Y0, Y0
	VPADDD   (DX)(CX*4), Y0, Y0
	VMOVDQU  Y0, (DI)(CX*4)
	VPADDD   Y0, Y0, Y0
	VMOVDQU  Y0, (R8)(CX*4)
	ADDQ     $8, CX
	CMPQ     CX, R10
	JLT      ltploop
	VZEROUPPER
	RET

// SMULWW8 sets Y0 to the low halves of (src*Y15)>>16 for the eight samples
// at src.
#define SMULWW8(src) \
	VMOVDQU  src, Y1             \
	VPSRLQ   $32, Y1, Y2         \
	VPMULDQ  Y1, Y15, Y0         \
	VPMULDQ  Y2, Y15, Y2         \
	VPSRLQ   $16, Y0, Y0         \
	VPSLLQ   $16, Y2, Y2         \
	VPBLENDD $0xAA, Y2, Y0, Y0

// func scaleQ16AVX2(x *int32, gain int32, n int)
TEXT ·scaleQ16AVX2(SB), NOSPLIT, $0-24
	MOVQ         x+0(FP), DI
	MOVL         gain+8(FP), AX
	MOVQ         AX, X15
	VPBROADCASTD X15, Y15
	MOVQ         n+16(FP), CX

scaleloop:
	SMULWW8((DI))
	VMOVDQU Y0, (DI)
	ADDQ    $32, DI
	SUBQ    $8, CX
	JNE     scaleloop
	VZEROUPPER
	RET

// func gainToInt16AVX2(dst *int16, src *int32, gainQ10 int32, n int)
TEXT ·gainToInt16AVX2(SB), NOSPLIT, $0-32
	MOVQ         dst+0(FP), DI
	MOVQ         src+8(FP), SI
	MOVL         gainQ10+16(FP), AX
	MOVQ         AX, X15
	VPBROADCASTD X15, Y15
	MOVQ         n+24(FP), CX
	VPCMPEQD     Y14, Y14, Y14

gainloop:
	SMULWW8((SI))
	VPSRAD       $7, Y0, Y0
	VPSUBD       Y14, Y0, Y0
	VPSRAD       $1, Y0, Y0
	VEXTRACTI128 $1, Y0, X1
	VPACKSSDW    X1, X0, X0
	VMOVDQU      X0, (DI)
	ADDQ         $32, SI
	ADDQ         $16, DI
	SUBQ         $8, CX
	JNE          gainloop
	VZEROUPPER
	RET
