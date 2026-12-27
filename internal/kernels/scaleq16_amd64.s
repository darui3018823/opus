//go:build amd64 && !purego

#include "textflag.h"

// MULQ16 sets the lanes of Y0 to the middle 32 bits of their products with
// Y7.
#define MULQ16 \
	VPSRLQ   $32, Y0, Y1        \
	VPMULDQ  Y7, Y0, Y0         \
	VPMULDQ  Y7, Y1, Y1         \
	VPSRLQ   $16, Y0, Y0        \
	VPSLLQ   $16, Y1, Y1        \
	VPBLENDD $0xAA, Y1, Y0, Y0

// func scaleQ16AVX2(x *int32, gain int64, blocks int)
TEXT ·scaleQ16AVX2(SB), NOSPLIT, $0-24
	MOVQ         x+0(FP), DI
	VPBROADCASTQ gain+8(FP), Y7
	MOVQ         blocks+16(FP), CX

loop:
	VMOVDQU (DI), Y0
	MULQ16
	VMOVDQU Y0, (DI)
	ADDQ    $32, DI
	DECQ    CX
	JNZ     loop
	VZEROUPPER
	RET

// func scaleInt16Q16AVX2(dst *int32, src *int16, gain int64, blocks int)
TEXT ·scaleInt16Q16AVX2(SB), NOSPLIT, $0-32
	MOVQ         dst+0(FP), DI
	MOVQ         src+8(FP), SI
	VPBROADCASTQ gain+16(FP), Y7
	MOVQ         blocks+24(FP), CX

loop:
	VPMOVSXWD (SI), Y0
	MULQ16
	VMOVDQU   Y0, (DI)
	ADDQ      $16, SI
	ADDQ      $32, DI
	DECQ      CX
	JNZ       loop
	VZEROUPPER
	RET
