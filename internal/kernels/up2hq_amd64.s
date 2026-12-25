//go:build amd64 && !purego

#include "textflag.h"

// Coefficients of the sections, the even output's in the low half.
DATA up2HQC0<>+0(SB)/8, $1746
DATA up2HQC0<>+8(SB)/8, $6854
GLOBL up2HQC0<>(SB), RODATA|NOPTR, $16
DATA up2HQC1<>+0(SB)/8, $14986
DATA up2HQC1<>+8(SB)/8, $25769
GLOBL up2HQC1<>(SB), RODATA|NOPTR, $16
DATA up2HQC2<>+0(SB)/8, $39083
DATA up2HQC2<>+8(SB)/8, $55542
GLOBL up2HQC2<>(SB), RODATA|NOPTR, $16
DATA up2HQRound<>+0(SB)/8, $0x0000020000000200
DATA up2HQRound<>+8(SB)/8, $0x0000020000000200
GLOBL up2HQRound<>(SB), RODATA|NOPTR, $16

// SECTION runs one all-pass section on both outputs at once, in the low
// halves of two 64-bit lanes: y = ((x-s)*c)>>16, out = s+y, s = x+y. The
// high halves hold garbage, which VPMULDQ ignores.
#define SECTION(x, s, c, out) \
	VPSUBD  s, x, X8     \
	VPMULDQ c, X8, X8    \
	VPSRLQ  $16, X8, X8  \
	VPADDD  X8, s, out   \
	VPADDD  X8, x, s

// SAMPLE upsamples lane sel of X0 and leaves the two outputs in out.
#define SAMPLE(sel, out) \
	VPSHUFD $sel, X0, X9      \
	SECTION(X9, X1, X4, X10)  \
	SECTION(X10, X2, X5, X11) \
	SECTION(X11, X3, X6, out)

// func up2HQAVX(dst, in *int16, s *[6]int32, n int)
TEXT ·up2HQAVX(SB), NOSPLIT, $0-32
	MOVQ         dst+0(FP), DI
	MOVQ         in+8(FP), SI
	MOVQ         s+16(FP), R8
	MOVQ         n+24(FP), CX
	VMOVDQU      up2HQC0<>(SB), X4
	VMOVDQU      up2HQC1<>(SB), X5
	VMOVDQU      up2HQC2<>(SB), X6
	VMOVDQU      up2HQRound<>(SB), X7
	// Xk+1 = s[k], -, s[k+3], -
	VMOVDQU      0(R8), X0           // s0 s1 s2 s3
	VMOVDQU      8(R8), X12          // s2 s3 s4 s5
	VPSHUFD      $0xCC, X0, X1       // s0 s3 s0 s3
	VPSHUFD      $0xD8, X1, X1       // s0 s0 s3 s3
	VSHUFPS      $0xA5, X12, X0, X2  // s1 s1 s4 s4
	VPSHUFD      $0xF0, X12, X3      // s2 s2 s5 s5

up2loop:
	VPMOVSXWD (SI), X0
	VPSLLD    $10, X0, X0
	SAMPLE(0x00, X12)
	SAMPLE(0x55, X13)
	SAMPLE(0xAA, X14)
	SAMPLE(0xFF, X15)
	VSHUFPS   $0x88, X13, X12, X12
	VSHUFPS   $0x88, X15, X14, X14
	VPADDD    X7, X12, X12
	VPADDD    X7, X14, X14
	VPSRAD    $10, X12, X12
	VPSRAD    $10, X14, X14
	VPACKSSDW X14, X12, X12
	VMOVDQU   X12, (DI)
	ADDQ      $8, SI
	ADDQ      $16, DI
	SUBQ      $4, CX
	JNE       up2loop

	VMOVD     X1, 0(R8)
	VPEXTRD   $2, X1, 12(R8)
	VMOVD     X2, 4(R8)
	VPEXTRD   $2, X2, 16(R8)
	VMOVD     X3, 8(R8)
	VPEXTRD   $2, X3, 20(R8)
	VZEROUPPER
	RET

// SECTION2 runs one all-pass section on two stereo channels (4 lanes in YMM).
#define SECTION2(x, s, c, out) \
	VPSUBD  s, x, Y8     \
	VPMULDQ c, Y8, Y8    \
	VPSRLQ  $16, Y8, Y8  \
	VPADDD  Y8, s, out   \
	VPADDD  Y8, x, s

// SAMPLE2 upsamples lane sel of Y0 on both channels in parallel.
#define SAMPLE2(sel, out) \
	VPSHUFD  $sel, Y0, Y9       \
	SECTION2(Y9, Y1, Y4, Y10)   \
	SECTION2(Y10, Y2, Y5, Y11)  \
	SECTION2(Y11, Y3, Y6, out)

// func up2HQ2AVX2(dst0, dst1, in0, in1 *int16, s0, s1 *[6]int32, n int)
TEXT ·up2HQ2AVX2(SB), NOSPLIT, $0-56
	MOVQ          dst0+0(FP), DI
	MOVQ          dst1+8(FP), R8
	MOVQ          in0+16(FP), SI
	MOVQ          in1+24(FP), R9
	MOVQ          s0+32(FP), R10
	MOVQ          s1+40(FP), R11
	MOVQ          n+48(FP), CX
	VBROADCASTI128 up2HQC0<>(SB), Y4
	VBROADCASTI128 up2HQC1<>(SB), Y5
	VBROADCASTI128 up2HQC2<>(SB), Y6
	VBROADCASTI128 up2HQRound<>(SB), Y7

	// Pack s0 into low 128 bits and s1 into high 128 bits of Y1, Y2, Y3.
	VMOVDQU      0(R10), X0
	VMOVDQU      8(R10), X12
	VPSHUFD      $0xCC, X0, X1
	VPSHUFD      $0xD8, X1, X1
	VSHUFPS      $0xA5, X12, X0, X2
	VPSHUFD      $0xF0, X12, X3

	VMOVDQU      0(R11), X0
	VMOVDQU      8(R11), X12
	VPSHUFD      $0xCC, X0, X13
	VPSHUFD      $0xD8, X13, X13
	VSHUFPS      $0xA5, X12, X0, X14
	VPSHUFD      $0xF0, X12, X15

	VINSERTI128  $1, X13, Y1, Y1
	VINSERTI128  $1, X14, Y2, Y2
	VINSERTI128  $1, X15, Y3, Y3

up2loop2:
	VPMOVSXWD    (SI), X0
	VPMOVSXWD    (R9), X8
	VINSERTI128  $1, X8, Y0, Y0
	VPSLLD       $10, Y0, Y0
	SAMPLE2(0x00, Y12)
	SAMPLE2(0x55, Y13)
	SAMPLE2(0xAA, Y14)
	SAMPLE2(0xFF, Y15)
	VSHUFPS      $0x88, Y13, Y12, Y12
	VSHUFPS      $0x88, Y15, Y14, Y14
	VPADDD       Y7, Y12, Y12
	VPADDD       Y7, Y14, Y14
	VPSRAD       $10, Y12, Y12
	VPSRAD       $10, Y14, Y14
	VPACKSSDW    Y14, Y12, Y12
	VMOVDQU      X12, (DI)
	VEXTRACTI128 $1, Y12, (R8)
	ADDQ         $8, SI
	ADDQ         $8, R9
	ADDQ         $16, DI
	ADDQ         $16, R8
	SUBQ         $4, CX
	JNE          up2loop2

	VMOVD        X1, 0(R10)
	VPEXTRD      $2, X1, 12(R10)
	VMOVD        X2, 4(R10)
	VPEXTRD      $2, X2, 16(R10)
	VMOVD        X3, 8(R10)
	VPEXTRD      $2, X3, 20(R10)

	VEXTRACTI128 $1, Y1, X1
	VEXTRACTI128 $1, Y2, X2
	VEXTRACTI128 $1, Y3, X3
	VMOVD        X1, 0(R11)
	VPEXTRD      $2, X1, 12(R11)
	VMOVD        X2, 4(R11)
	VPEXTRD      $2, X2, 16(R11)
	VMOVD        X3, 8(R11)
	VPEXTRD      $2, X3, 20(R11)
	VZEROUPPER
	RET
