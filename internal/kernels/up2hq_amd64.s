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
