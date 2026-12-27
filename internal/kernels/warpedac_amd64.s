//go:build amd64 && !purego

#include "textflag.h"

// func warpedAutocorr4AVX(c, s *[MaxShapeOrder + 1][4]float64, x *[4]float64, n, order int, warping float64)
// The filter is a chain of order stages of 12 cycles each, so 5 samples go
// through it at once, each one stage behind the sample before. In stage d of
// a block, for its samples k = 0, ..., 4 with i = d-k and
//   t[k]: warped value i of sample k, starting with x[k]
//   p[k]: value i of sample k-1, which was t[k-1] in stage d-1
//   s[i]: value i of the last sample of the block before
// do
//   c[i] += x[k]*t[k]
//   t[k] = p[k] + w*(t[k-1]-t[k])
//   p[k] = t[k-1], before its change
// with s[i] and s[i+1] for p[0] and t[-1]. Each c[i] gets the samples in
// their order, and on the way from one to the next is in a register.
//
// Y0-Y4 t[0]-t[4], Y5-Y8 p[1]-p[4], Y9-Y12 sums, Y15 w.
//
// The samples left over go one by one, with t the running warped value (Y0),
// x the input (Y14) and w the warping (Y15), for i = 0, 2, ..., order-2:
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
	CMPQ         R11, $5
	JL           single
	SUBQ         $4, R11
	SUBQ         $5, CX
	JL           rest

block:
	// Stage 0
	VMOVUPD (SI), Y0
	VMOVAPD Y0, Y5
	VMULPD  (SI), Y0, Y14
	VADDPD  (DI), Y14, Y9
	VMOVUPD 32(BX), Y14
	VSUBPD  Y0, Y14, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  (BX), Y14, Y0

	// Stage 1
	VMOVUPD 32(SI), Y1
	VMOVAPD Y1, Y6
	VMULPD  32(SI), Y1, Y14
	VADDPD  Y14, Y9, Y10
	VSUBPD  Y1, Y0, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  Y14, Y5, Y1
	VMOVAPD Y0, Y5
	VMULPD  (SI), Y0, Y14
	VADDPD  32(DI), Y14, Y9
	VMOVUPD 64(BX), Y14
	VSUBPD  Y0, Y14, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  32(BX), Y14, Y0

	// Stage 2
	VMOVUPD 64(SI), Y2
	VMOVAPD Y2, Y7
	VMULPD  64(SI), Y2, Y14
	VADDPD  Y14, Y10, Y11
	VSUBPD  Y2, Y1, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  Y14, Y6, Y2
	VMOVAPD Y1, Y6
	VMULPD  32(SI), Y1, Y14
	VADDPD  Y14, Y9, Y10
	VSUBPD  Y1, Y0, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  Y14, Y5, Y1
	VMOVAPD Y0, Y5
	VMULPD  (SI), Y0, Y14
	VADDPD  64(DI), Y14, Y9
	VMOVUPD 96(BX), Y14
	VSUBPD  Y0, Y14, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  64(BX), Y14, Y0

	// Stage 3
	VMOVUPD 96(SI), Y3
	VMOVAPD Y3, Y8
	VMULPD  96(SI), Y3, Y14
	VADDPD  Y14, Y11, Y12
	VSUBPD  Y3, Y2, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  Y14, Y7, Y3
	VMOVAPD Y2, Y7
	VMULPD  64(SI), Y2, Y14
	VADDPD  Y14, Y10, Y11
	VSUBPD  Y2, Y1, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  Y14, Y6, Y2
	VMOVAPD Y1, Y6
	VMULPD  32(SI), Y1, Y14
	VADDPD  Y14, Y9, Y10
	VSUBPD  Y1, Y0, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  Y14, Y5, Y1
	VMOVAPD Y0, Y5
	VMULPD  (SI), Y0, Y14
	VADDPD  96(DI), Y14, Y9
	VMOVUPD 128(BX), Y14
	VSUBPD  Y0, Y14, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  96(BX), Y14, Y0

	VMOVUPD 128(SI), Y4
	LEAQ    128(BX), R8
	LEAQ    128(DI), R9
	MOVQ    R11, R12 // order-4

stage:
	VMULPD  128(SI), Y4, Y14
	VADDPD  Y14, Y12, Y14
	VMOVUPD Y14, -128(R9)
	VMOVUPD Y4, -128(R8)
	VSUBPD  Y4, Y3, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  Y14, Y8, Y4
	VMOVAPD Y3, Y8
	VMULPD  96(SI), Y3, Y14
	VADDPD  Y14, Y11, Y12
	VSUBPD  Y3, Y2, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  Y14, Y7, Y3
	VMOVAPD Y2, Y7
	VMULPD  64(SI), Y2, Y14
	VADDPD  Y14, Y10, Y11
	VSUBPD  Y2, Y1, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  Y14, Y6, Y2
	VMOVAPD Y1, Y6
	VMULPD  32(SI), Y1, Y14
	VADDPD  Y14, Y9, Y10
	VSUBPD  Y1, Y0, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  Y14, Y5, Y1
	VMOVAPD Y0, Y5
	VMULPD  (SI), Y0, Y14
	VADDPD  (R9), Y14, Y9
	VMOVUPD 32(R8), Y14
	VSUBPD  Y0, Y14, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  (R8), Y14, Y0
	ADDQ    $32, R8
	ADDQ    $32, R9
	DECQ    R12
	JNZ     stage

	// Stage order
	VMULPD  128(SI), Y4, Y14
	VADDPD  Y14, Y12, Y14
	VMOVUPD Y14, -128(R9)
	VMOVUPD Y4, -128(R8)
	VSUBPD  Y4, Y3, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  Y14, Y8, Y4
	VMOVAPD Y3, Y8
	VMULPD  96(SI), Y3, Y14
	VADDPD  Y14, Y11, Y12
	VSUBPD  Y3, Y2, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  Y14, Y7, Y3
	VMOVAPD Y2, Y7
	VMULPD  64(SI), Y2, Y14
	VADDPD  Y14, Y10, Y11
	VSUBPD  Y2, Y1, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  Y14, Y6, Y2
	VMOVAPD Y1, Y6
	VMULPD  32(SI), Y1, Y14
	VADDPD  Y14, Y9, Y10
	VSUBPD  Y1, Y0, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  Y14, Y5, Y1
	VMOVAPD Y0, Y5
	VMULPD  (SI), Y0, Y14
	VADDPD  (R9), Y14, Y9

	// Stage order+1
	VMULPD  128(SI), Y4, Y14
	VADDPD  Y14, Y12, Y14
	VMOVUPD Y14, -96(R9)
	VMOVUPD Y4, -96(R8)
	VSUBPD  Y4, Y3, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  Y14, Y8, Y4
	VMOVAPD Y3, Y8
	VMULPD  96(SI), Y3, Y14
	VADDPD  Y14, Y11, Y12
	VSUBPD  Y3, Y2, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  Y14, Y7, Y3
	VMOVAPD Y2, Y7
	VMULPD  64(SI), Y2, Y14
	VADDPD  Y14, Y10, Y11
	VSUBPD  Y2, Y1, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  Y14, Y6, Y2
	VMOVAPD Y1, Y6
	VMULPD  32(SI), Y1, Y14
	VADDPD  Y14, Y9, Y10

	// Stage order+2
	VMULPD  128(SI), Y4, Y14
	VADDPD  Y14, Y12, Y14
	VMOVUPD Y14, -64(R9)
	VMOVUPD Y4, -64(R8)
	VSUBPD  Y4, Y3, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  Y14, Y8, Y4
	VMOVAPD Y3, Y8
	VMULPD  96(SI), Y3, Y14
	VADDPD  Y14, Y11, Y12
	VSUBPD  Y3, Y2, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  Y14, Y7, Y3
	VMOVAPD Y2, Y7
	VMULPD  64(SI), Y2, Y14
	VADDPD  Y14, Y10, Y11

	// Stage order+3
	VMULPD  128(SI), Y4, Y14
	VADDPD  Y14, Y12, Y14
	VMOVUPD Y14, -32(R9)
	VMOVUPD Y4, -32(R8)
	VSUBPD  Y4, Y3, Y14
	VMULPD  Y15, Y14, Y14
	VADDPD  Y14, Y8, Y4
	VMOVAPD Y3, Y8
	VMULPD  96(SI), Y3, Y14
	VADDPD  Y14, Y11, Y12

	// Stage order+4
	VMULPD  128(SI), Y4, Y14
	VADDPD  Y14, Y12, Y14
	VMOVUPD Y14, (R9)
	VMOVUPD Y4, (R8)

	ADDQ $160, SI
	SUBQ $5, CX
	JGE  block

rest:
	ADDQ $5, CX
	JZ   done
	ADDQ $4, R11

single:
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

done:
	VZEROUPPER
	RET
