//go:build amd64 && !purego

#include "textflag.h"

DATA deemphCoefs<>+0(SB)/4, $0x3f599a00 // 27853/32768
GLOBL deemphCoefs<>(SB), RODATA|NOPTR, $4
DATA deemphSmalls<>+0(SB)/4, $0x0da24260 // 1e-30
GLOBL deemphSmalls<>(SB), RODATA|NOPTR, $4
DATA deemphScales<>+0(SB)/4, $0x38000000 // 1/32768
GLOBL deemphScales<>(SB), RODATA|NOPTR, $4

// Lanes of a step's vectors: segments 0 1 0 1 of channels 0 0 1 1 in the low
// half, segments 2 3 2 3 in the high half.

// LOAD2 fetches two time steps of all segments, the first into Y4 and the
// second into Y5. Lane 0 reads from s0 and t0; the others are R9 bytes apart.
#define LOAD2(s0, t0) \
	VMOVSD      s0, X0                    \
	VMOVSD      t0, X2                    \
	VMOVHPS     (R8)(R9*1), X0, X0        \
	VMOVHPS     (SI)(R9*1), X2, X2        \
	VMOVSD      (R8)(R9*2), X1            \
	VMOVSD      (SI)(R9*2), X3            \
	VMOVHPS     (R8)(R10*1), X1, X1       \
	VMOVHPS     (SI)(R10*1), X3, X3       \
	VINSERTF128 $1, X1, Y0, Y0            \
	VINSERTF128 $1, X3, Y2, Y2            \
	VSHUFPS     $0x88, Y2, Y0, Y4         \
	VSHUFPS     $0xDD, Y2, Y0, Y5

// The two orders of the additions; Y12 is the state, Y13 the coefficient and
// Y14 VERY_SMALL. y is the input and then the output.
#define STEP(y) \
	VADDPS Y14, y, y   \
	VADDPS Y12, y, y   \
	VMULPS Y13, y, Y12
#define STEPACCUM(y) \
	VADDPS Y12, y, y   \
	VADDPS Y14, y, y   \
	VMULPS Y13, y, Y12

#define STORE2 \
	VMULPS       Y15, Y4, Y4             \
	VMULPS       Y15, Y5, Y5             \
	VSHUFPS      $0x88, Y5, Y4, Y0       \
	VSHUFPS      $0xDD, Y5, Y4, Y1       \
	VMOVUPS      X0, (DI)                \
	VMOVUPS      X1, (DI)(R11*1)         \
	VEXTRACTF128 $1, Y0, (DI)(R11*2)     \
	VEXTRACTF128 $1, Y1, (DI)(R12*1)

// The states are stored per segment, [4][2]float32: PERM swaps the middle
// elements of both halves.
#define PERM $0xD8

// func deemphasis2AVX(out, x0, x1 *float32, seg, warm int, accum bool, start, end *[4][2]float32)
TEXT ·deemphasis2AVX(SB), NOSPLIT, $0-64
	MOVQ         out+0(FP), DI
	MOVQ         x0+8(FP), R8
	MOVQ         x1+16(FP), SI
	MOVQ         seg+24(FP), CX
	MOVQ         warm+32(FP), DX
	MOVBLZX      accum+40(FP), R13
	MOVQ         start+48(FP), AX
	MOVQ         end+56(FP), BX
	LEAQ         (CX*4), R9
	LEAQ         (R9)(R9*2), R10
	LEAQ         (CX*8), R11
	LEAQ         (R11)(R11*2), R12
	VBROADCASTSS deemphCoefs<>(SB), Y13
	VBROADCASTSS deemphSmalls<>(SB), Y14
	VBROADCASTSS deemphScales<>(SB), Y15
	VPERMILPS    PERM, (AX), Y12
	VMOVAPS      Y12, Y11
	SHLQ         $2, DX
	SUBQ         DX, R8                  // the warm-ups end at the segments
	SUBQ         DX, SI
	SHRQ         $3, DX
	SHRQ         $1, CX
	TESTL        R13, R13
	JNE          warmaccum

warmloop:
	// Lane 0 has no warm-up and follows lane 1's input.
	LOAD2((R8)(R9*1), (SI)(R9*1))
	STEP(Y4)
	STEP(Y5)
	ADDQ $8, R8
	ADDQ $8, SI
	DECQ DX
	JNE  warmloop
	VBLENDPS  $0x05, Y11, Y12, Y12       // segment 0 starts now
	VPERMILPS PERM, Y12, Y0
	VMOVUPS   Y0, (AX)

mainloop:
	LOAD2((R8), (SI))
	STEP(Y4)
	STEP(Y5)
	STORE2
	ADDQ $8, R8
	ADDQ $8, SI
	ADDQ $16, DI
	DECQ CX
	JNE  mainloop
	JMP  deemphdone

warmaccum:
	LOAD2((R8)(R9*1), (SI)(R9*1))
	STEPACCUM(Y4)
	STEPACCUM(Y5)
	ADDQ $8, R8
	ADDQ $8, SI
	DECQ DX
	JNE  warmaccum
	VBLENDPS  $0x05, Y11, Y12, Y12
	VPERMILPS PERM, Y12, Y0
	VMOVUPS   Y0, (AX)

mainaccum:
	LOAD2((R8), (SI))
	STEPACCUM(Y4)
	STEPACCUM(Y5)
	STORE2
	ADDQ $8, R8
	ADDQ $8, SI
	ADDQ $16, DI
	DECQ CX
	JNE  mainaccum

deemphdone:
	VPERMILPS PERM, Y12, Y12
	VMOVUPS   Y12, (BX)
	VZEROUPPER
	RET
