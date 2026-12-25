//go:build amd64 && !purego

#include "textflag.h"

DATA exp2C1<>+0(SB)/8, $0x3fe62e42fefa39ef // ln(2)**1/1!
GLOBL exp2C1<>(SB), RODATA|NOPTR, $8
DATA exp2C2<>+0(SB)/8, $0x3fcebfbdff82c58f // ln(2)**2/2!
GLOBL exp2C2<>(SB), RODATA|NOPTR, $8
DATA exp2C3<>+0(SB)/8, $0x3fac6b08d704a0c0 // ln(2)**3/3!
GLOBL exp2C3<>(SB), RODATA|NOPTR, $8
DATA exp2C4<>+0(SB)/8, $0x3f83b2ab6fba4e77 // ln(2)**4/4!
GLOBL exp2C4<>(SB), RODATA|NOPTR, $8
DATA exp2C5<>+0(SB)/8, $0x3f55d87fe78a6731 // ln(2)**5/5!
GLOBL exp2C5<>(SB), RODATA|NOPTR, $8
DATA exp2Bias<>+0(SB)/8, $0x4060000000000000 // 128.0
GLOBL exp2Bias<>(SB), RODATA|NOPTR, $8
DATA exp2Step<>+0(SB)/8, $0x4050000000000000 // 64.0
GLOBL exp2Step<>(SB), RODATA|NOPTR, $8
DATA exp2InvStep<>+0(SB)/8, $0x3f90000000000000 // 1.0/64
GLOBL exp2InvStep<>(SB), RODATA|NOPTR, $8
DATA exp2Low<>+0(SB)/8, $0x1fffffff1fffffff // the bits a float32 discards, per 32 bits
GLOBL exp2Low<>(SB), RODATA|NOPTR, $8
DATA exp2Edge<>+0(SB)/8, $0x0fffffc00fffffc0 // 1<<28 - 64, twice
GLOBL exp2Edge<>(SB), RODATA|NOPTR, $8
DATA exp2Width<>+0(SB)/8, $0x0000008000000080 // 128, twice
GLOBL exp2Width<>(SB), RODATA|NOPTR, $8
DATA exp2Abs<>+0(SB)/8, $0x7fffffff7fffffff // float32 magnitude masks
GLOBL exp2Abs<>(SB), RODATA|NOPTR, $8
DATA exp2Range<>+0(SB)/8, $0x42f0000042f00000 // float32(120), twice
GLOBL exp2Range<>(SB), RODATA|NOPTR, $8
DATA exp2ExpBias<>+0(SB)/8, $0x0800000000000000 // 128 in the exponent field
GLOBL exp2ExpBias<>(SB), RODATA|NOPTR, $8

// func exp2AVX2(dst, src *float32, blocks int, frac *[64]float64) int
TEXT ·exp2AVX2(SB), NOSPLIT, $0-40
	MOVQ         dst+0(FP), DI
	MOVQ         src+8(FP), SI
	MOVQ         blocks+16(FP), CX
	MOVQ         frac+24(FP), R8
	XORQ         AX, AX
	VBROADCASTSD exp2Bias<>(SB), Y15
	VBROADCASTSD exp2Step<>(SB), Y14
	VBROADCASTSD exp2InvStep<>(SB), Y13
	VBROADCASTSD exp2C1<>(SB), Y12
	VBROADCASTSD exp2C2<>(SB), Y11
	VBROADCASTSD exp2C3<>(SB), Y10
	VBROADCASTSD exp2C4<>(SB), Y9
	VBROADCASTSD exp2C5<>(SB), Y8

exp4:
	VMOVUPS      (SI), X0
	VPBROADCASTQ exp2Abs<>(SB), X1
	VPBROADCASTQ exp2Range<>(SB), X2
	VANDPS       X1, X0, X1
	VCMPPS       $1, X2, X1, X1        // |x| < 120, false for NaN
	VMOVMSKPS    X1, DX
	CMPL         DX, $15
	JNE          exp2done

	VCVTPS2PD  X0, Y0
	VADDPD     Y15, Y0, Y0             // x64
	VMULPD     Y14, Y0, Y1
	VCVTTPD2DQY Y1, X7                 // k
	VCVTDQ2PD  X7, Y1
	VMULPD     Y13, Y1, Y1
	VSUBPD     Y1, Y0, Y0              // r
	VMULPD     Y8, Y0, Y1
	VADDPD     Y9, Y1, Y1
	VMULPD     Y1, Y0, Y1
	VADDPD     Y10, Y1, Y1
	VMULPD     Y1, Y0, Y1
	VADDPD     Y11, Y1, Y1
	VMULPD     Y1, Y0, Y1
	VADDPD     Y12, Y1, Y1             // p
	VMULPD     Y1, Y0, Y1              // r*p

	VMOVQ       X7, R9
	VPEXTRQ     $1, X7, R10
	MOVQ        R9, R11
	MOVQ        R10, R12
	SHRQ        $32, R11
	SHRQ        $32, R12
	ANDL        $63, R9
	ANDL        $63, R10
	ANDL        $63, R11
	ANDL        $63, R12
	VMOVSD      (R8)(R9*8), X2
	VMOVHPD     (R8)(R11*8), X2, X2
	VMOVSD      (R8)(R10*8), X3
	VMOVHPD     (R8)(R12*8), X3, X3
	VINSERTF128 $1, X3, Y2, Y2         // t
	VMULPD      Y1, Y2, Y1
	VADDPD      Y1, Y2, Y1             // y

	// The low halves of the 64-bit lanes decide about the rounding.
	VPBROADCASTQ exp2Low<>(SB), Y3
	VPBROADCASTQ exp2Edge<>(SB), Y4
	VPBROADCASTQ exp2Width<>(SB), Y5
	VPAND        Y3, Y1, Y3
	VPSUBD       Y4, Y3, Y3
	VPMINUD      Y5, Y3, Y5
	VPCMPEQD     Y5, Y3, Y3            // within the undecided range
	VMOVMSKPS    Y3, DX
	TESTL        $0x55, DX
	JNE          exp2done

	VPSRLD       $6, X7, X7
	VPMOVZXDQ    X7, Y7
	VPSLLQ       $52, Y7, Y7
	VPBROADCASTQ exp2ExpBias<>(SB), Y3
	VPADDQ       Y7, Y1, Y1
	VPSUBQ       Y3, Y1, Y1
	VCVTPD2PSY   Y1, X1
	VMOVUPS      X1, (DI)
	ADDQ         $16, SI
	ADDQ         $16, DI
	INCQ         AX
	CMPQ         AX, CX
	JNE          exp4

exp2done:
	MOVQ AX, ret+32(FP)
	VZEROUPPER
	RET
