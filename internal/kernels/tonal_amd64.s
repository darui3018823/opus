//go:build amd64 && !purego

#include "textflag.h"

DATA tonalRev<>+0(SB)/4, $7
DATA tonalRev<>+4(SB)/4, $6
DATA tonalRev<>+8(SB)/4, $5
DATA tonalRev<>+12(SB)/4, $4
DATA tonalRev<>+16(SB)/4, $3
DATA tonalRev<>+20(SB)/4, $2
DATA tonalRev<>+24(SB)/4, $1
DATA tonalRev<>+28(SB)/4, $0
GLOBL tonalRev<>(SB), RODATA|NOPTR, $32
DATA tonalSign<>+0(SB)/4, $0x80000000
GLOBL tonalSign<>(SB), RODATA|NOPTR, $4

// Fields of TonalBins at bin 1, and entries of tonalConst.
#define ANGLE 4
#define DANGLE 996
#define D2ANGLE 1988
#define NOISINESS 2980
#define TONALITY 3972
#define TONALITY2 4964
#define ENERGY 5956
#define SCALED 6948
#define TONAL 7940
#define NOISY 8932

#define K_ATANA ·tonalConst+0(SB)
#define K_ATANB ·tonalConst+4(SB)
#define K_ATANC ·tonalConst+8(SB)
#define K_ATANE ·tonalConst+12(SB)
#define K_ATANMIN ·tonalConst+16(SB)
#define K_HALFOVERPI ·tonalConst+20(SB)
#define K_SHARPNESS ·tonalConst+24(SB)
#define K_OFFSET ·tonalConst+28(SB)
#define K_QUARTER ·tonalConst+32(SB)
#define K_ONE ·tonalConst+36(SB)
#define K_SCALE ·tonalConst+40(SB)
#define K_DECAY ·tonalConst+44(SB)
#define K_MARGIN ·tonalConst+48(SB)
#define K_HALF ·tonalConst+52(SB)

// ATAN2 sets out to fast_atan2f(y, x) in eight lanes. With a the larger and
// b the smaller of x*x and y*y, both of its branches are
//
//	x*y * (a + A*b) / ((a + B*b) * (a + C*b)) + s - t
//
// with x*y negated and no t where x*x < y*y. s and t are +-pi/2 with the
// sign of y and of x*y. Y12 to Y14 hold pi/2, the sign bit and zero.
#define ATAN2(y, x, out) \
	VMULPS       x, x, Y4 \
	VMULPS       y, y, Y5 \
	VCMPPS       $1, Y5, Y4, Y6 \
	VBLENDVPS    Y6, Y5, Y4, Y7 \
	VBLENDVPS    Y6, Y4, Y5, Y8 \
	VADDPS       Y5, Y4, Y9 \
	VBROADCASTSS K_ATANMIN, Y4 \
	VCMPPS       $1, Y4, Y9, Y9 \
	VMULPS       y, x, Y10 \
	VBROADCASTSS K_ATANA, Y4 \
	VMULPS       Y8, Y4, Y4 \
	VADDPS       Y4, Y7, Y4 \
	VANDPS       Y13, Y6, Y5 \
	VXORPS       Y5, Y10, Y5 \
	VMULPS       Y4, Y5, Y4 \
	VBROADCASTSS K_ATANB, Y5 \
	VMULPS       Y8, Y5, Y5 \
	VADDPS       Y5, Y7, Y5 \
	VBROADCASTSS K_ATANC, Y11 \
	VMULPS       Y8, Y11, Y11 \
	VADDPS       Y11, Y7, Y11 \
	VMULPS       Y11, Y5, Y5 \
	VDIVPS       Y5, Y4, Y4 \
	VCMPPS       $1, Y14, y, Y11 \
	VANDPS       Y13, Y11, Y11 \
	VORPS        Y12, Y11, Y11 \
	VADDPS       Y11, Y4, Y4 \
	VCMPPS       $1, Y14, Y10, Y11 \
	VANDPS       Y13, Y11, Y11 \
	VORPS        Y12, Y11, Y11 \
	VANDNPS      Y11, Y6, Y11 \
	VSUBPS       Y11, Y4, Y4 \
	VANDNPS      Y4, Y9, out

// func tonalPhaseAVX2(b *TonalBins, re, im *[480]float32)
TEXT ·tonalPhaseAVX2(SB), NOSPLIT, $0-24
	MOVQ         b+0(FP), DI
	MOVQ         re+8(FP), SI
	MOVQ         im+16(FP), R8
	LEAQ         1888(SI), R9  // re[472:], bins 480-i in reverse
	LEAQ         1888(R8), R10
	ADDQ         $4, SI
	ADDQ         $4, R8
	MOVQ         $30, CX
	VMOVUPS      tonalRev<>(SB), Y15
	VXORPS       Y14, Y14, Y14
	VBROADCASTSS tonalSign<>(SB), Y13
	VBROADCASTSS K_ATANE, Y12

phase:
	VMOVUPS (SI), Y4
	VPERMPS (R9), Y15, Y5
	VMOVUPS (R8), Y6
	VPERMPS (R10), Y15, Y7
	VADDPS  Y5, Y4, Y0 // X1r
	VSUBPS  Y7, Y6, Y1 // X1i
	VADDPS  Y7, Y6, Y2 // X2r
	VSUBPS  Y4, Y5, Y3 // X2i
	ATAN2(Y1, Y0, Y0)
	ATAN2(Y3, Y2, Y1)
	VBROADCASTSS K_HALFOVERPI, Y4
	VMULPS       Y0, Y4, Y0 // angle
	VMULPS       Y1, Y4, Y1 // angle2

	VSUBPS  ANGLE(DI), Y0, Y2  // dAngle
	VSUBPS  DANGLE(DI), Y2, Y3 // d2Angle
	VSUBPS  Y0, Y1, Y4         // dAngle2
	VSUBPS  Y2, Y4, Y5         // d2Angle2
	VMOVUPS Y1, ANGLE(DI)
	VMOVUPS Y4, DANGLE(DI)

	VCVTPS2DQ Y3, Y6
	VCVTDQ2PS Y6, Y6
	VSUBPS    Y6, Y3, Y3  // mod1
	VCVTPS2DQ Y5, Y7
	VCVTDQ2PS Y7, Y7
	VSUBPS    Y7, Y5, Y5  // mod2
	VANDNPS   Y3, Y13, Y6
	VANDNPS   Y5, Y13, Y7
	VADDPS    Y7, Y6, Y6
	VMOVUPS   Y6, NOISINESS(DI)
	VMULPS    Y3, Y3, Y3
	VMULPS    Y3, Y3, Y3
	VMULPS    Y5, Y5, Y5
	VMULPS    Y5, Y5, Y5

	VADDPS       D2ANGLE(DI), Y3, Y3
	VADDPS       Y5, Y5, Y6
	VADDPS       Y6, Y3, Y3
	VBROADCASTSS K_QUARTER, Y6
	VMULPS       Y6, Y3, Y3 // avgMod
	VMOVUPS      Y5, D2ANGLE(DI)

	VBROADCASTSS K_SHARPNESS, Y6
	VBROADCASTSS K_ONE, Y7
	VBROADCASTSS K_OFFSET, Y8
	VMULPS       Y3, Y6, Y3
	VMULPS       Y5, Y6, Y5
	VADDPS       Y3, Y7, Y3
	VADDPS       Y5, Y7, Y5
	VDIVPS       Y3, Y7, Y3
	VDIVPS       Y5, Y7, Y5
	VSUBPS       Y8, Y3, Y3
	VSUBPS       Y8, Y5, Y5
	VMOVUPS      Y3, TONALITY(DI)
	VMOVUPS      Y5, TONALITY2(DI)

	ADDQ $32, SI
	ADDQ $32, R8
	SUBQ $32, R9
	SUBQ $32, R10
	ADDQ $32, DI
	DECQ CX
	JNZ  phase
	VZEROUPPER
	RET

// func tonalEnergyAVX2(b *TonalBins, re, im *[480]float32)
TEXT ·tonalEnergyAVX2(SB), NOSPLIT, $0-24
	MOVQ         b+0(FP), DI
	MOVQ         re+8(FP), SI
	MOVQ         im+16(FP), R8
	LEAQ         1888(SI), R9
	LEAQ         1888(R8), R10
	ADDQ         $4, SI
	ADDQ         $4, R8
	MOVQ         $30, CX
	VMOVUPS      tonalRev<>(SB), Y15
	VXORPS       Y14, Y14, Y14
	VBROADCASTSS K_SCALE, Y13
	VBROADCASTSS K_DECAY, Y12
	VBROADCASTSS K_MARGIN, Y11
	VBROADCASTSS K_HALF, Y10

energy:
	VMOVUPS (SI), Y0
	VPERMPS (R9), Y15, Y1
	VMOVUPS (R8), Y2
	VPERMPS (R10), Y15, Y3
	VMULPS  Y0, Y0, Y0
	VMULPS  Y1, Y1, Y1
	VADDPS  Y1, Y0, Y0
	VMULPS  Y2, Y2, Y2
	VADDPS  Y2, Y0, Y0
	VMULPS  Y3, Y3, Y3
	VADDPS  Y3, Y0, Y0
	VMOVUPS Y0, ENERGY(DI)
	VMULPS  Y13, Y0, Y0
	VMOVUPS Y0, SCALED(DI)

	// VMAXPS and VMINPS return the first Go operand when the comparison
	// fails.
	VMOVUPS (TONALITY2-4)(DI), Y1
	VMAXPS  (TONALITY2+4)(DI), Y1, Y1
	VMINPS  TONALITY2(DI), Y1, Y1
	VSUBPS  Y11, Y1, Y1
	VMOVUPS TONALITY(DI), Y2
	VMAXPS  Y1, Y2, Y2
	VMULPS  Y12, Y2, Y2
	VMAXPS  Y2, Y14, Y2
	VMULPS  Y2, Y0, Y2
	VMOVUPS Y2, TONAL(DI)

	VSUBPS  NOISINESS(DI), Y10, Y3
	VADDPS  Y0, Y0, Y0
	VMULPS  Y3, Y0, Y0
	VMOVUPS Y0, NOISY(DI)

	ADDQ $32, SI
	ADDQ $32, R8
	SUBQ $32, R9
	SUBQ $32, R10
	ADDQ $32, DI
	DECQ CX
	JNZ  energy
	VZEROUPPER
	RET

// func gemm24AVX2(out *float32, w *int8, stride int, x *float32, cols int)
TEXT ·gemm24AVX2(SB), NOSPLIT, $0-40
	MOVQ    out+0(FP), DI
	MOVQ    w+8(FP), SI
	MOVQ    stride+16(FP), DX
	MOVQ    x+24(FP), R8
	MOVQ    cols+32(FP), CX
	VMOVUPS 0(DI), Y0
	VMOVUPS 32(DI), Y1
	VMOVUPS 64(DI), Y2

col24:
	VBROADCASTSS (R8), Y3
	VPMOVSXBD    0(SI), Y4
	VPMOVSXBD    8(SI), Y5
	VPMOVSXBD    16(SI), Y6
	VCVTDQ2PS    Y4, Y4
	VCVTDQ2PS    Y5, Y5
	VCVTDQ2PS    Y6, Y6
	VMULPS       Y3, Y4, Y4
	VMULPS       Y3, Y5, Y5
	VMULPS       Y3, Y6, Y6
	VADDPS       Y4, Y0, Y0
	VADDPS       Y5, Y1, Y1
	VADDPS       Y6, Y2, Y2
	ADDQ         $4, R8
	ADDQ         DX, SI
	DECQ         CX
	JNZ          col24
	VMOVUPS      Y0, 0(DI)
	VMOVUPS      Y1, 32(DI)
	VMOVUPS      Y2, 64(DI)
	VZEROUPPER
	RET

// func gemm8AVX2(out *float32, w *int8, stride int, x *float32, cols int)
TEXT ·gemm8AVX2(SB), NOSPLIT, $0-40
	MOVQ    out+0(FP), DI
	MOVQ    w+8(FP), SI
	MOVQ    stride+16(FP), DX
	MOVQ    x+24(FP), R8
	MOVQ    cols+32(FP), CX
	VMOVUPS 0(DI), Y0

col8:
	VBROADCASTSS (R8), Y3
	VPMOVSXBD    0(SI), Y4
	VCVTDQ2PS    Y4, Y4
	VMULPS       Y3, Y4, Y4
	VADDPS       Y4, Y0, Y0
	ADDQ         $4, R8
	ADDQ         DX, SI
	DECQ         CX
	JNZ          col8
	VMOVUPS      Y0, 0(DI)
	VZEROUPPER
	RET
