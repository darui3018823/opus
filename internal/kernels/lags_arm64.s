//go:build arm64 && go1.27 && !purego

#include "textflag.h"
#include "funcdata.h"

// The kernels of lags_amd64.s. Multiplications and additions stay separate
// instructions: every product is rounded before it is added.

// TRANSPOSE turns four samples of four lags into four vectors of one sample
// each, with V20 to V23 as scratch.
#define TRANSPOSE(a, b, c, d) \
	VZIP1 b.S4, a.S4, V20.S4 \
	VZIP2 b.S4, a.S4, V21.S4 \
	VZIP1 d.S4, c.S4, V22.S4 \
	VZIP2 d.S4, c.S4, V23.S4 \
	VZIP1 V22.D2, V20.D2, a.D2 \
	VZIP2 V22.D2, V20.D2, b.D2 \
	VZIP1 V23.D2, V21.D2, c.D2 \
	VZIP2 V23.D2, V21.D2, d.D2

// func lag8NEON(x, y *float32, lags *int, blocks int, sums *float32)
TEXT ·lag8NEON(SB), NOSPLIT, $0-40
	MOVD x+0(FP), R0
	MOVD y+8(FP), R1
	MOVD lags+16(FP), R2
	MOVD blocks+24(FP), R3
	MOVD sums+32(FP), R4
	LDP  0(R2), (R5, R6)
	LDP  16(R2), (R7, R8)
	LDP  32(R2), (R9, R10)
	LDP  48(R2), (R11, R12)
	ADD  R5<<2, R1, R5
	ADD  R6<<2, R1, R6
	ADD  R7<<2, R1, R7
	ADD  R8<<2, R1, R8
	ADD  R9<<2, R1, R9
	ADD  R10<<2, R1, R10
	ADD  R11<<2, R1, R11
	ADD  R12<<2, R1, R12
	VLD1 (R4), [V30.S4, V31.S4]

lag8:
	VLD1.P  16(R5), [V0.S4]
	VLD1.P  16(R6), [V1.S4]
	VLD1.P  16(R7), [V2.S4]
	VLD1.P  16(R8), [V3.S4]
	VLD1.P  16(R9), [V4.S4]
	VLD1.P  16(R10), [V5.S4]
	VLD1.P  16(R11), [V6.S4]
	VLD1.P  16(R12), [V7.S4]
	TRANSPOSE(V0, V1, V2, V3)
	TRANSPOSE(V4, V5, V6, V7)
	VLD1R.P 4(R0), [V16.S4]
	VLD1R.P 4(R0), [V17.S4]
	VLD1R.P 4(R0), [V18.S4]
	VLD1R.P 4(R0), [V19.S4]
	VFMUL   V16.S4, V0.S4, V0.S4
	VFMUL   V16.S4, V4.S4, V4.S4
	VFMUL   V17.S4, V1.S4, V1.S4
	VFMUL   V17.S4, V5.S4, V5.S4
	VFMUL   V18.S4, V2.S4, V2.S4
	VFMUL   V18.S4, V6.S4, V6.S4
	VFMUL   V19.S4, V3.S4, V3.S4
	VFMUL   V19.S4, V7.S4, V7.S4
	VFADD   V0.S4, V30.S4, V30.S4
	VFADD   V4.S4, V31.S4, V31.S4
	VFADD   V1.S4, V30.S4, V30.S4
	VFADD   V5.S4, V31.S4, V31.S4
	VFADD   V2.S4, V30.S4, V30.S4
	VFADD   V6.S4, V31.S4, V31.S4
	VFADD   V3.S4, V30.S4, V30.S4
	VFADD   V7.S4, V31.S4, V31.S4
	SUBS    $1, R3
	BNE     lag8
	VST1    [V30.S4, V31.S4], (R4)
	RET

// PROD64 sets a and b to the products of the next sample of x with y at
// lags 0-1 and 2-3.
#define PROD64(a, b) \
	VLD1R.P 4(R0), [V2.S4] \
	VFCVTL  V2.S2, V2.D2 \
	VLD1    (R1), [V3.S4] \
	ADD     $4, R1 \
	VFCVTL2 V3.S4, b.D2 \
	VFCVTL  V3.S2, a.D2 \
	VFMUL   V2.D2, a.D2, a.D2 \
	VFMUL   V2.D2, b.D2, b.D2

// func lag64x4NEON(x, y *float32, groups int, sums *float64)
TEXT ·lag64x4NEON(SB), NOSPLIT, $0-32
	MOVD x+0(FP), R0
	MOVD y+8(FP), R1
	MOVD groups+16(FP), R2
	MOVD sums+24(FP), R3
	VLD1 (R3), [V0.D2, V1.D2]

group4:
	PROD64(V4, V5)
	PROD64(V6, V7)
	VFADD V6.D2, V4.D2, V4.D2
	VFADD V7.D2, V5.D2, V5.D2
	PROD64(V6, V7)
	VFADD V6.D2, V4.D2, V4.D2
	VFADD V7.D2, V5.D2, V5.D2
	PROD64(V6, V7)
	VFADD V6.D2, V4.D2, V4.D2
	VFADD V7.D2, V5.D2, V5.D2
	VFADD V4.D2, V0.D2, V0.D2
	VFADD V5.D2, V1.D2, V1.D2
	SUBS  $1, R2
	BNE   group4
	VST1  [V0.D2, V1.D2], (R3)
	RET

// FMULE multiplies the lanes of Vn by lane i of Vm.
#define FMULE(m, i, n, d) WORD $(0x4fc09000 | m<<16 | i<<11 | n<<5 | d)

// PRODS64 sets V20 to V23 to the products of sample V(m).D[i] with V24 to V27.
#define PRODS64(m, i) \
	FMULE(m, i, 24, 20) \
	FMULE(m, i, 25, 21) \
	FMULE(m, i, 26, 22) \
	FMULE(m, i, 27, 23)

// ADDS64 adds V20 to V23 to the sums of a group.
#define ADDS64 \
	VFADD V20.D2, V4.D2, V4.D2 \
	VFADD V21.D2, V5.D2, V5.D2 \
	VFADD V22.D2, V6.D2, V6.D2 \
	VFADD V23.D2, V7.D2, V7.D2

// func lag64x8NEON(x, y *float32, groups int, sums *float64)
// y is widened into the frame first, as each of its samples meets 8 of x: 32
// groups at a time, and the 8 lags.
TEXT ·lag64x8NEON(SB), 0, $1088-32
	NO_LOCAL_POINTERS
	MOVD x+0(FP), R0
	MOVD y+8(FP), R1
	MOVD groups+16(FP), R2
	MOVD sums+24(FP), R3
	VLD1 (R3), [V0.D2, V1.D2, V2.D2, V3.D2]

block32:
	MOVD $32, R4
	CMP  R4, R2
	CSEL LT, R2, R4, R4
	SUB  R4, R2
	MOVD $buf-1088(SP), R5
	MOVD R5, R6
	MOVD R4, R7

	// 4 samples a group and 7 more; the last of those is not read, as it may
	// not be there.
widen4:
	VLD1.P  16(R1), [V16.S4]
	SUBS    $1, R7
	VFCVTL  V16.S2, V17.D2
	VFCVTL2 V16.S4, V18.D2
	VST1.P  [V17.D2, V18.D2], 32(R6)
	BNE     widen4
	VLD1    (R1), [V16.S4]
	ADD     $12, R1, R7
	VLD1    (R7), [V19.S4]
	VFCVTL  V16.S2, V17.D2
	VFCVTL2 V16.S4, V18.D2
	VFCVTL  V19.S2, V20.D2
	VFCVTL2 V19.S4, V21.D2
	VST1    [V17.D2, V18.D2], (R6)
	ADD     $24, R6
	VST1    [V20.D2, V21.D2], (R6)
	ADD     $8, R5, R6
	ADD     $16, R5, R7
	ADD     $24, R5, R8

group8:
	VLD1.P  16(R0), [V16.S4]
	VLD1.P  32(R5), [V24.D2, V25.D2]
	VLD1    (R5), [V26.D2, V27.D2]
	VFCVTL  V16.S2, V17.D2
	VFCVTL2 V16.S4, V18.D2
	FMULE(17, 0, 24, 4)
	FMULE(17, 0, 25, 5)
	FMULE(17, 0, 26, 6)
	FMULE(17, 0, 27, 7)
	VLD1.P  32(R6), [V24.D2, V25.D2]
	VLD1    (R6), [V26.D2, V27.D2]
	PRODS64(17, 1)
	ADDS64
	VLD1.P  32(R7), [V24.D2, V25.D2]
	VLD1    (R7), [V26.D2, V27.D2]
	PRODS64(18, 0)
	ADDS64
	VLD1.P  32(R8), [V24.D2, V25.D2]
	VLD1    (R8), [V26.D2, V27.D2]
	PRODS64(18, 1)
	ADDS64
	VFADD   V4.D2, V0.D2, V0.D2
	VFADD   V5.D2, V1.D2, V1.D2
	VFADD   V6.D2, V2.D2, V2.D2
	VFADD   V7.D2, V3.D2, V3.D2
	SUBS    $1, R4
	BNE     group8
	CBNZ    R2, block32
	VST1    [V0.D2, V1.D2, V2.D2, V3.D2], (R3)
	RET

// func lpcRes16NEON(dst, s, coef *float32, order, blocks int)
TEXT ·lpcRes16NEON(SB), NOSPLIT, $0-40
	MOVD dst+0(FP), R0
	MOVD s+8(FP), R1
	MOVD coef+16(FP), R2
	MOVD order+24(FP), R3
	MOVD blocks+32(FP), R4

resblock:
	VEOR V0.B16, V0.B16, V0.B16
	VEOR V1.B16, V1.B16, V1.B16
	VEOR V2.B16, V2.B16, V2.B16
	VEOR V3.B16, V3.B16, V3.B16
	SUB  $4, R1, R5 // the samples coef[0] multiplies
	MOVD R2, R6
	MOVD R3, R7

restap:
	VLD1R.P 4(R6), [V4.S4]
	VLD1    (R5), [V16.S4, V17.S4, V18.S4, V19.S4]
	SUB     $4, R5
	VFMUL   V4.S4, V16.S4, V16.S4
	VFMUL   V4.S4, V17.S4, V17.S4
	VFMUL   V4.S4, V18.S4, V18.S4
	VFMUL   V4.S4, V19.S4, V19.S4
	VFADD   V16.S4, V0.S4, V0.S4
	VFADD   V17.S4, V1.S4, V1.S4
	VFADD   V18.S4, V2.S4, V2.S4
	VFADD   V19.S4, V3.S4, V3.S4
	SUBS    $1, R7
	BNE     restap

	VLD1.P 64(R1), [V16.S4, V17.S4, V18.S4, V19.S4]
	VFSUB  V0.S4, V16.S4, V16.S4
	VFSUB  V1.S4, V17.S4, V17.S4
	VFSUB  V2.S4, V18.S4, V18.S4
	VFSUB  V3.S4, V19.S4, V19.S4
	VST1.P [V16.S4, V17.S4, V18.S4, V19.S4], 64(R0)
	SUBS   $1, R4
	BNE    resblock
	RET
