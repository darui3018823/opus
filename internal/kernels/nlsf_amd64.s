//go:build amd64 && !purego

#include "textflag.h"
#include "go_asm.h"

DATA nlsfUp<>+0(SB)/8, $0x0000000000000000
DATA nlsfUp<>+8(SB)/8, $0x0001000100010001
GLOBL nlsfUp<>(SB), RODATA|NOPTR, $16

DATA nlsfCand<>+0(SB)/8, $0x0003000200010000
DATA nlsfCand<>+8(SB)/8, $0x0007000600050004
GLOBL nlsfCand<>(SB), RODATA|NOPTR, $16

DATA nlsfLo<>+0(SB)/8, $0xfff6fff6fff6fff6
DATA nlsfLo<>+8(SB)/8, $0xfff6fff6fff6fff6
GLOBL nlsfLo<>(SB), RODATA|NOPTR, $16

DATA nlsfHi<>+0(SB)/8, $0x0009000900090009
DATA nlsfHi<>+8(SB)/8, $0x0009000900090009
GLOBL nlsfHi<>(SB), RODATA|NOPTR, $16

DATA nlsfAdj<>+0(SB)/8, $0x0066006600660066
DATA nlsfAdj<>+8(SB)/8, $0x0066006600660066
GLOBL nlsfAdj<>(SB), RODATA|NOPTR, $16

DATA nlsfThree<>+0(SB)/8, $0x0003000300030003
DATA nlsfThree<>+8(SB)/8, $0x0003000300030003
GLOBL nlsfThree<>(SB), RODATA|NOPTR, $16

DATA nlsfRate<>+0(SB)/8, $0x002b002b002b002b
DATA nlsfRate<>+8(SB)/8, $0x002b002b002b002b
GLOBL nlsfRate<>(SB), RODATA|NOPTR, $16

DATA nlsfRate0<>+0(SB)/8, $0x006c006c006c006c
DATA nlsfRate0<>+8(SB)/8, $0x006c006c006c006c
GLOBL nlsfRate0<>(SB), RODATA|NOPTR, $16

DATA nlsfLook<>+0(SB)/8, $0x8004800480048004
DATA nlsfLook<>+8(SB)/8, $0x8004800480048004
GLOBL nlsfLook<>(SB), RODATA|NOPTR, $16

DATA nlsfLane<>+0(SB)/8, $0x00000000ffffffff
DATA nlsfLane<>+8(SB)/8, $0x0000000000000000
DATA nlsfLane<>+16(SB)/8, $0xffffffff00000000
DATA nlsfLane<>+24(SB)/8, $0x0000000000000000
DATA nlsfLane<>+32(SB)/8, $0x0000000000000000
DATA nlsfLane<>+40(SB)/8, $0x00000000ffffffff
DATA nlsfLane<>+48(SB)/8, $0x0000000000000000
DATA nlsfLane<>+56(SB)/8, $0xffffffff00000000
GLOBL nlsfLane<>(SB), RODATA|NOPTR, $64

DATA nlsfDup<>+0(SB)/8, $0x0302010003020100
DATA nlsfDup<>+8(SB)/8, $0x0302010003020100
DATA nlsfDup<>+16(SB)/8, $0x0706050407060504
DATA nlsfDup<>+24(SB)/8, $0x0706050407060504
DATA nlsfDup<>+32(SB)/8, $0x0b0a09080b0a0908
DATA nlsfDup<>+40(SB)/8, $0x0b0a09080b0a0908
DATA nlsfDup<>+48(SB)/8, $0x0f0e0d0c0f0e0d0c
DATA nlsfDup<>+56(SB)/8, $0x0f0e0d0c0f0e0d0c
GLOBL nlsfDup<>(SB), RODATA|NOPTR, $64

// func nlsfSearchAVX2(s *NLSFSearch, shape *NLSFShape, order int) (rd int32, best int)
//
// X0 holds the states, X1 their costs, X12 the OR of all costs, X13 the rate
// weight, X14 the step and X15 its inverse. X11 is zero.
TEXT ·nlsfSearchAVX2(SB), NOSPLIT, $0-40
	MOVQ         s+0(FP), DI
	MOVQ         shape+8(FP), SI
	MOVQ         order+16(FP), CX
	MOVLQSX      NLSFSearch_MuQ20(DI), R8
	MOVQ         NLSFSearch_Limit(DI), R9
	LEAQ         nlsfLane<>(SB), R10
	LEAQ         nlsfDup<>(SB), R11
	LEAQ         -1(CX), R12
	LEAQ         -2(CX), R13
	VPBROADCASTD NLSFSearch_MuQ20(DI), X13
	VPBROADCASTW NLSFSearch_StepQ16(DI), X14
	VPBROADCASTW NLSFSearch_InvStepQ6(DI), X15
	VPXOR        X11, X11, X11
	VPXOR        X0, X0, X0
	VPXOR        X1, X1, X1
	VPXOR        X12, X12, X12
	DECQ         CX

step:
	VPBROADCASTD NLSFShape_pred(SI)(CX*4), X2
	VPBROADCASTW NLSFSearch_XQ10(DI)(CX*2), X3
	VPMADDWD     X2, X0, X2
	VPSRAD       $8, X2, X2
	VPSRAD       $16, X3, X4
	VPSUBD       X2, X4, X4
	VPACKSSDW    X2, X2, X2 // prediction
	VPACKSSDW    X4, X4, X4
	VPMULHW      X15, X4, X4
	VPMAXSW      nlsfLo<>(SB), X4, X4
	VPMINSW      nlsfHi<>(SB), X4, X4
	VMOVQ        X4, NLSFSearch_ind(DI)(CX*8)
	VPADDW       nlsfUp<>(SB), X4, X4 // indices of the eight candidates

	// Quantised values and errors
	VMOVDQU  nlsfAdj<>(SB), X5
	VPSIGNW  X4, X5, X5
	VPSLLW   $10, X4, X6
	VPSUBW   X5, X6, X6
	VPMULHW  X14, X6, X6
	VPADDW   X2, X6, X6
	VPSUBW   X6, X3, X3

	// Rates
	VPABSW    X4, X5
	VPMULLW   nlsfRate<>(SB), X5, X7
	VPADDW    nlsfRate0<>(SB), X7, X7
	VPCMPGTW  nlsfThree<>(SB), X5, X5
	VPADDW    nlsfLook<>(SB), X4, X4
	VMOVQ     NLSFShape_rates(SI)(CX*8), X8
	VPSHUFB   X4, X8, X8
	VPBLENDVB X5, X7, X8, X8

	// Costs X4 (rounded down) and X5 (up), states X2 and X3
	VPBROADCASTD NLSFSearch_WQ5(DI)(CX*4), X7
	VPUNPCKLWD   X11, X3, X4
	VPUNPCKHWD   X11, X3, X5
	VPMADDWD     X4, X4, X4
	VPMADDWD     X5, X5, X5
	VPMULLD      X7, X4, X4
	VPMULLD      X7, X5, X5
	VPUNPCKLWD   X11, X8, X9
	VPUNPCKHWD   X11, X8, X10
	VPMADDWD     X13, X9, X9
	VPMADDWD     X13, X10, X10
	VPADDD       X9, X1, X9
	VPADDD       X10, X1, X10
	VPADDD       X9, X4, X4
	VPADDD       X10, X5, X5
	VPOR         X4, X12, X12
	VPOR         X5, X12, X12
	VMOVDQU      nlsfCand<>(SB), X7
	VPUNPCKLWD   X6, X7, X2
	VPUNPCKHWD   X6, X7, X3
	CMPQ         CX, R13
	JGE          first

	// Better candidates X0, X1; the others X6, X7
	VPCMPGTD  X5, X4, X8
	VPMINSD   X5, X4, X1
	VPMAXSD   X5, X4, X7
	VPBLENDVB X8, X3, X2, X0
	VPBLENDVB X8, X2, X3, X6
	VMOVDQA   X1, X8 // costs of the kept candidates still replaceable

replace:
	VPSHUFD  $0x4E, X7, X2
	VPSHUFD  $0x4E, X8, X3
	VPMINSD  X2, X7, X2
	VPMAXSD  X3, X8, X3
	VPSHUFD  $0xB1, X2, X4
	VPSHUFD  $0xB1, X3, X5
	VPMINSD  X4, X2, X2 // least dropped cost
	VPMAXSD  X5, X3, X3 // greatest kept cost
	VPCMPGTD X2, X3, X4
	VMOVMSKPS X4, AX
	TESTL    AX, AX
	JZ       replaced

	VPCMPEQD  X2, X7, X4
	VPCMPEQD  X3, X8, X5
	VMOVMSKPS X4, AX
	VMOVMSKPS X5, DX
	BSFL      AX, AX
	BSFL      DX, DX
	SHLQ      $4, AX
	SHLQ      $4, DX
	VMOVDQU   (R10)(DX*1), X5
	VPSHUFB   (R11)(AX*1), X6, X9
	VPBLENDVB X5, X2, X1, X1
	VPBLENDVB X5, X9, X0, X0
	VPANDN    X8, X5, X8
	VMOVDQU   (R10)(AX*1), X4
	VPANDN    X7, X4, X7
	VPSRLD    $1, X4, X4
	VPOR      X4, X7, X7 // the largest int32: used up
	JMP       replace

replaced:
	MOVQ    CX, AX
	SHLQ    $4, AX
	VMOVDQU X0, NLSFSearch_sel(DI)(AX*1)

	// Give up once the limit is out of reach.
	VPSHUFD $0x4E, X1, X2
	VPMINSD X2, X1, X2
	VPSHUFD $0xB1, X2, X3
	VPMINSD X3, X2, X2
	VMOVD   X2, AX
	MOVLQSX AX, AX
	MOVLQSX NLSFShape_rest(SI)(CX*4), DX
	IMULQ   R8, DX
	ADDQ    AX, DX
	CMPQ    DX, R9
	JGE     abandon
	DECQ    CX
	JGE     step

	VMOVMSKPS X12, DX
	TESTL     DX, DX
	JNZ       overflow
	VPBROADCASTD X2, X2
	VPCMPEQD  X2, X1, X3
	VMOVMSKPS X3, DX
	BSFL      DX, DX
	MOVL      AX, rd+24(FP)
	MOVQ      DX, best+32(FP)
	RET

first:
	// The first two steps start from one and two states.
	CMPQ        CX, R12
	JNE         second
	VPUNPCKLDQ  X3, X2, X0
	VPUNPCKLDQ  X5, X4, X1
	JMP         stored

second:
	VPUNPCKLQDQ X3, X2, X0
	VPUNPCKLQDQ X5, X4, X1

stored:
	MOVQ    CX, AX
	SHLQ    $4, AX
	VMOVDQU X0, NLSFSearch_sel(DI)(AX*1)
	DECQ    CX
	JMP     step

abandon:
	MOVL $0, rd+24(FP)
	MOVQ $-1, best+32(FP)
	RET

overflow:
	MOVL $0, rd+24(FP)
	MOVQ $-2, best+32(FP)
	RET
