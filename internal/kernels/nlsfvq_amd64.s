//go:build amd64 && !purego

#include "textflag.h"

DATA nlsfvqShift1<>+0(SB)/8, $0x0000000200000001
DATA nlsfvqShift1<>+8(SB)/8, $0x0000000400000003
DATA nlsfvqShift1<>+16(SB)/8, $0x0000000600000005
DATA nlsfvqShift1<>+24(SB)/8, $0x0000000000000007
GLOBL nlsfvqShift1<>(SB), RODATA|NOPTR, $32

DATA nlsfvqMaskHi<>+0(SB)/8, $0x0000000000000000
DATA nlsfvqMaskHi<>+8(SB)/8, $0x0000000000000000
DATA nlsfvqMaskHi<>+16(SB)/8, $0x0000000000000000
DATA nlsfvqMaskHi<>+24(SB)/8, $0xffffffff00000000
GLOBL nlsfvqMaskHi<>(SB), RODATA|NOPTR, $32

// func nlsfVQErrors16AVX2(errs *int64, target *int16, cb1Q8 *uint8, cb1WghtQ9 *int16, nEntries int)
TEXT ·nlsfVQErrors16AVX2(SB), NOSPLIT, $0-40
	MOVQ      errs+0(FP), DI
	MOVQ      target+8(FP), SI
	MOVQ      cb1Q8+16(FP), DX
	MOVQ      cb1WghtQ9+24(FP), R8
	MOVQ      nEntries+32(FP), CX
	VPMOVSXWD 0(SI), Y8
	VPMOVSXWD 16(SI), Y9
	VMOVDQU   nlsfvqShift1<>(SB), Y10
	VMOVDQU   nlsfvqMaskHi<>(SB), Y11
	VPXOR     Y12, Y12, Y12

loop16:
	VPMOVZXBD 0(DX), Y0
	VPMOVZXBD 8(DX), Y1
	VPSLLD    $7, Y0, Y0
	VPSLLD    $7, Y1, Y1
	VPSUBD    Y0, Y8, Y0
	VPSUBD    Y1, Y9, Y1
	VPMOVSXWD 0(R8), Y2
	VPMOVSXWD 16(R8), Y3
	VPMULLD   Y2, Y0, Y0
	VPMULLD   Y3, Y1, Y1

	// pred0 = [d1..d7, d8], pred1 = [d9..d15, 0]
	VPERMD    Y0, Y10, Y2
	VPERMD    Y1, Y10, Y3
	VPBROADCASTD X1, Y4       // Y4 has d8 in every lane
	VPBLENDVB Y11, Y4, Y2, Y2 // replace lane 7 of Y2 with d8
	VPANDN    Y3, Y11, Y3     // zero lane 7 of Y3
	VPSRAD    $1, Y2, Y2
	VPSRAD    $1, Y3, Y3
	VPSUBD    Y2, Y0, Y0
	VPSUBD    Y3, Y1, Y1
	VPABSD    Y0, Y0
	VPABSD    Y1, Y1

	// Sum pairs in uint32 (< 3*2^30 < 2^32), widen to uint64 and reduce.
	VPADDD       Y1, Y0, Y0
	VEXTRACTI128 $1, Y0, X1
	VPMOVZXDQ    X0, Y2
	VPMOVZXDQ    X1, Y3
	VPADDQ       Y3, Y2, Y2
	VEXTRACTI128 $1, Y2, X3
	VPADDQ       X3, X2, X2
	VPSRLDQ      $8, X2, X3
	VPADDQ       X3, X2, X2
	VMOVQ        X2, (DI)

	ADDQ $8, DI
	ADDQ $16, DX
	ADDQ $32, R8
	DECQ CX
	JNE  loop16
	VZEROUPPER
	RET

// func nlsfVQErrors10AVX2(errs *int64, target *int16, cb1Q8 *uint8, cb1WghtQ9 *int16, nEntries int)
TEXT ·nlsfVQErrors10AVX2(SB), NOSPLIT, $0-40
	MOVQ      errs+0(FP), DI
	MOVQ      target+8(FP), SI
	MOVQ      cb1Q8+16(FP), DX
	MOVQ      cb1WghtQ9+24(FP), R8
	MOVQ      nEntries+32(FP), CX
	VPMOVSXWD 0(SI), Y8
	MOVL      16(SI), AX
	VMOVD     AX, X9
	VPMOVSXWD X9, X9 // target[8..9] in lanes 0..1, 0 in lanes 2..3
	VMOVDQU   nlsfvqShift1<>(SB), Y10
	VMOVDQU   nlsfvqMaskHi<>(SB), Y11

loop10:
	VPMOVZXBD 0(DX), Y0
	MOVWLZX   8(DX), AX
	VMOVD     AX, X1
	VPMOVZXBD X1, X1 // cb1Q8[8..9] in lanes 0..1, 0 in lanes 2..3
	VPSLLD    $7, Y0, Y0
	VPSLLD    $7, X1, X1
	VPSUBD    Y0, Y8, Y0
	VPSUBD    X1, X9, X1
	VPMOVSXWD 0(R8), Y2
	MOVL      16(R8), AX
	VMOVD     AX, X3
	VPMOVSXWD X3, X3 // w[8..9] in lanes 0..1, 0 in lanes 2..3
	VPMULLD   Y2, Y0, Y0
	VPMULLD   X3, X1, X1

	// pred0 = [d1..d7, d8], pred1 = [d9, 0, 0, 0]
	VPERMD       Y0, Y10, Y2
	VPBROADCASTD X1, Y4
	VPBLENDVB    Y11, Y4, Y2, Y2
	VPSRLDQ      $4, X1, X3
	VPSRAD       $1, Y2, Y2
	VPSRAD       $1, X3, X3
	VPSUBD       Y2, Y0, Y0
	VPSUBD       X3, X1, X1
	VPABSD       Y0, Y0
	VPABSD       X1, X1

	VEXTRACTI128 $1, Y0, X2
	VPADDD       X2, X0, X0
	VPMOVZXDQ    X0, Y2
	VPMOVZXDQ    X1, Y3 // lanes 2..3 are 0
	VPADDQ       Y3, Y2, Y2
	VEXTRACTI128 $1, Y2, X3
	VPADDQ       X3, X2, X2
	VPSRLDQ      $8, X2, X3
	VPADDQ       X3, X2, X2
	VMOVQ        X2, (DI)

	ADDQ $8, DI
	ADDQ $10, DX
	ADDQ $20, R8
	DECQ CX
	JNE  loop10
	VZEROUPPER
	RET
