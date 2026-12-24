//go:build amd64 && !purego

#include "textflag.h"

DATA countLimits<>+0(SB)/4, $0x3e800000  // 1/4
DATA countLimits<>+4(SB)/4, $0x3d800000  // 1/16
DATA countLimits<>+8(SB)/4, $0x3c800000  // 1/64
GLOBL countLimits<>(SB), RODATA|NOPTR, $12

// SUMD leaves the sum of the dwords of y in AX.
#define SUMD(y, x, t) \
	VEXTRACTI128 $1, y, t; \
	VPADDD       t, x, x; \
	VPSHUFD      $0xee, x, t; \
	VPADDD       t, x, x; \
	VPSHUFD      $0x55, x, t; \
	VPADDD       t, x, x; \
	VMOVD        x, AX

// func countBelowAVX2(x *float32, scale float32, blocks int, n *[3]int)
TEXT ·countBelowAVX2(SB), NOSPLIT, $0-32
	MOVQ         x+0(FP), SI
	VBROADCASTSS scale+8(FP), Y8
	MOVQ         blocks+16(FP), CX
	MOVQ         n+24(FP), DI
	VBROADCASTSS countLimits<>+0(SB), Y9
	VBROADCASTSS countLimits<>+4(SB), Y10
	VBROADCASTSS countLimits<>+8(SB), Y11
	VPXOR        Y0, Y0, Y0
	VPXOR        Y1, Y1, Y1
	VPXOR        Y2, Y2, Y2

count:
	VMOVUPS (SI), Y3
	VMULPS  Y3, Y3, Y3
	VMULPS  Y8, Y3, Y3
	VCMPPS  $1, Y9, Y3, Y4
	VCMPPS  $1, Y10, Y3, Y5
	VCMPPS  $1, Y11, Y3, Y6
	VPSUBD  Y4, Y0, Y0
	VPSUBD  Y5, Y1, Y1
	VPSUBD  Y6, Y2, Y2
	ADDQ    $32, SI
	DECQ    CX
	JNE     count
	SUMD(Y0, X0, X3)
	MOVQ    AX, 0(DI)
	SUMD(Y1, X1, X3)
	MOVQ    AX, 8(DI)
	SUMD(Y2, X2, X3)
	MOVQ    AX, 16(DI)
	VZEROUPPER
	RET

DATA mixConst<>+0(SB)/4, $0x47000000  // 32768
DATA mixConst<>+4(SB)/4, $0x47800000  // 65536
DATA mixConst<>+8(SB)/4, $0xc7800000  // -65536
DATA mixConst<>+12(SB)/4, $0x3f000000 // 0.5
GLOBL mixConst<>(SB), RODATA|NOPTR, $16

#define MIXCONST \
	VBROADCASTSS mixConst<>+0(SB), Y12; \
	VBROADCASTSS mixConst<>+4(SB), Y13; \
	VBROADCASTSS mixConst<>+8(SB), Y14; \
	VBROADCASTSS mixConst<>+12(SB), Y15

// CLAMP limits v, with NaN becoming zero.
#define CLAMP(v, t) \
	VCMPPS $7, v, v, t; \
	VMINPS Y13, v, v; \
	VMAXPS Y14, v, v; \
	VANDPS t, v, v

// func downmixMonoAVX(dst *float32, src *float64, blocks int)
TEXT ·downmixMonoAVX(SB), NOSPLIT, $0-24
	MOVQ dst+0(FP), DI
	MOVQ src+8(FP), SI
	MOVQ blocks+16(FP), CX
	MIXCONST

mono:
	VCVTPD2PSY  (SI), X0
	VCVTPD2PSY  32(SI), X1
	VINSERTF128 $1, X1, Y0, Y0
	VMULPS      Y12, Y0, Y0
	CLAMP(Y0, Y1)
	VMOVUPS     Y0, (DI)
	ADDQ        $64, SI
	ADDQ        $32, DI
	DECQ        CX
	JNE         mono
	VZEROUPPER
	RET

// func downmixStereoAVX(dst *float32, src *float64, blocks int)
TEXT ·downmixStereoAVX(SB), NOSPLIT, $0-24
	MOVQ dst+0(FP), DI
	MOVQ src+8(FP), SI
	MOVQ blocks+16(FP), CX
	MIXCONST

stereo:
	VCVTPD2PSY  (SI), X0
	VCVTPD2PSY  32(SI), X1
	VCVTPD2PSY  64(SI), X2
	VCVTPD2PSY  96(SI), X3
	VINSERTF128 $1, X2, Y0, Y0
	VINSERTF128 $1, X3, Y1, Y1
	VSHUFPS     $0x88, Y1, Y0, Y2 // left
	VSHUFPS     $0xdd, Y1, Y0, Y3 // right
	VMULPS      Y12, Y2, Y2
	VMULPS      Y12, Y3, Y3
	VADDPS      Y3, Y2, Y0
	CLAMP(Y0, Y1)
	VMULPS      Y15, Y0, Y0
	VMOVUPS     Y0, (DI)
	ADDQ        $128, SI
	ADDQ        $32, DI
	DECQ        CX
	JNE         stereo
	VZEROUPPER
	RET
