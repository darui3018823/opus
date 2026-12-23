//go:build amd64 && !purego

#include "textflag.h"

// func warpedAutocorr4AVX(c, s *[MaxShapeOrder + 1][4]float64, x *[4]float64, n, order int, warping float64)
// Per sample, with t the running warped value (Y0), x the input (Y14) and
// w the warping (Y15), for i = 0, 2, ..., order-2:
//   u = s[i] + w*(s[i+1]-t); s[i] = t; c[i] += x*t
//   t = s[i+1] + w*(s[i+2]-u); s[i+1] = u; c[i+1] += x*u
// then s[order] = t; c[order] += x*t.
TEXT ·warpedAutocorr4AVX(SB), NOSPLIT, $0-48
	MOVQ         c+0(FP), DI
	MOVQ         s+8(FP), BX
	MOVQ         x+16(FP), SI
	MOVQ         n+24(FP), CX
	MOVQ         order+32(FP), R11
	VBROADCASTSD warping+40(FP), Y15
	SHRQ         $1, R11 // pairs

sample:
	VMOVUPD (SI), Y0
	VMOVAPD Y0, Y14
	ADDQ    $32, SI
	XORQ    R13, R13
	MOVQ    R11, R12

pair:
	VMOVUPD 32(BX)(R13*1), Y1
	VSUBPD  Y0, Y1, Y2
	VMULPD  Y15, Y2, Y2
	VADDPD  (BX)(R13*1), Y2, Y3
	VMOVUPD Y0, (BX)(R13*1)
	VMULPD  Y14, Y0, Y4
	VADDPD  (DI)(R13*1), Y4, Y4
	VMOVUPD Y4, (DI)(R13*1)

	VMOVUPD 64(BX)(R13*1), Y5
	VSUBPD  Y3, Y5, Y5
	VMULPD  Y15, Y5, Y5
	VADDPD  Y1, Y5, Y0
	VMOVUPD Y3, 32(BX)(R13*1)
	VMULPD  Y14, Y3, Y4
	VADDPD  32(DI)(R13*1), Y4, Y4
	VMOVUPD Y4, 32(DI)(R13*1)

	ADDQ $64, R13
	DECQ R12
	JNZ  pair

	VMOVUPD Y0, (BX)(R13*1)
	VMULPD  Y14, Y0, Y4
	VADDPD  (DI)(R13*1), Y4, Y4
	VMOVUPD Y4, (DI)(R13*1)

	DECQ CX
	JNZ  sample
	VZEROUPPER
	RET
