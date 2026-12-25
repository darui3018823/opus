//go:build amd64 && !purego

#include "textflag.h"

DATA cwrsiSignBit<>+0(SB)/8, $0x8000000080000000
DATA cwrsiSignBit<>+8(SB)/8, $0x8000000080000000
GLOBL cwrsiSignBit<>(SB), RODATA|NOPTR, $16

// func cwrsiSSE2(y *int32, n, k int, i uint32, rows *[256][16]uint32, wide *[16][256]uint32, quadMaxK int) (pos, remK int, remI uint32, yy int32)
//
// Searches PVQ U(n, k) rows 4 entries at a time using 128-bit SSE2 unsigned
// comparison (XOR 0x80000000 + PCMPGTD), avoiding branch mispredictions on
// per-bin pulse counts d in 0..3 with minimal GPR<->XMM latency and no
// VZEROUPPER overhead.
TEXT ·cwrsiSSE2(SB), NOSPLIT, $0-80
	MOVQ   y+0(FP), DI
	MOVQ   n+8(FP), R8
	MOVQ   k+16(FP), R9
	MOVL   i+24(FP), R10
	MOVQ   rows+32(FP), R11
	MOVQ   wide+40(FP), R12
	MOVQ   quadMaxK+48(FP), R13
	XORL   R14, R14 // yy
	XORQ   R15, R15 // pos
	MOVOU  cwrsiSignBit<>(SB), X15

	CMPQ R8, $16
	JL   loop2_prep
	MOVQ R8, SI
	SHLQ $6, SI
	ADDQ R11, SI // SI = &rows[n][0]

loop1:
	MOVL (SI)(R9*4), AX  // p = row[k]
	MOVL 4(SI)(R9*4), BX // q = row[k+1]
	MOVL R10, CX
	SUBL AX, CX          // i - p
	MOVL BX, DX
	SUBL AX, DX          // q - p
	CMPL CX, DX
	JAE  loop1_nz
	MOVL CX, R10
	MOVL $0, (DI)
	ADDQ $4, DI
	INCQ R15
	SUBQ $64, SI
	DECQ R8
	CMPQ R8, $16
	JGE  loop1
	JMP  loop2_prep

loop1_nz:
	MOVL    R10, CX
	SUBL    BX, CX
	CMPL    R10, BX
	MOVL    $0, BX
	MOVL    $-1, AX
	CMOVLCC AX, BX
	CMOVLCC CX, R10

	MOVL   R10, AX
	XORL   $0x80000000, AX
	MOVD   AX, X0
	PSHUFD $0x00, X0, X0

	LEAQ -1(R9), DX // limit = k - 1 (1..13)
	CMPQ DX, $3
	JL   loop1_small

loop1_wide:
	MOVOU    -12(SI)(DX*4), X1
	PXOR     X15, X1
	PCMPGTL  X0, X1
	MOVMSKPS X1, AX
	CMPL     AX, $0x0F
	JE       loop1_step4
	XORL     $0x0F, AX
	BSRL     AX, CX
	LEAL     -3(DX)(CX*1), DX
	JMP      loop1_found

loop1_step4:
	SUBQ $4, DX
	CMPQ DX, $3
	JGE  loop1_wide

loop1_small:
	MOVOU    (SI), X1
	PXOR     X15, X1
	PCMPGTL  X0, X1
	MOVMSKPS X1, AX
	MOVL     DX, CX
	MOVL     $-2, DX
	SHLL     CL, DX
	ORL      DX, AX
	NOTL     AX
	BSRL     AX, DX

loop1_found:
	MOVL  R9, AX
	SUBL  DX, AX
	MOVQ  DX, R9
	SUBL  (SI)(R9*4), R10
	MOVL  AX, CX
	XORL  BX, CX
	SUBL  BX, CX
	MOVL  CX, (DI)
	IMULL AX, AX
	ADDL  AX, R14
	ADDQ  $4, DI
	INCQ  R15
	SUBQ  $64, SI
	DECQ  R8
	CMPQ  R9, $1
	JLE   done
	CMPQ  R8, $16
	JGE   loop1

loop2_prep:
	CMPQ R9, $1
	JLE  done
	CMPQ R8, $4
	JL   done
	JG   loop2_start
	CMPQ R9, R13
	JLE  done

loop2_start:
	MOVQ R8, SI
	SHLQ $10, SI
	ADDQ R12, SI // SI = &wide[n][0]

loop2:
	MOVL    4(SI)(R9*4), BX // q = row[k+1]
	MOVL    R10, CX
	SUBL    BX, CX
	CMPL    R10, BX
	MOVL    $0, BX
	MOVL    $-1, AX
	CMOVLCC AX, BX
	CMOVLCC CX, R10

	MOVL   R10, AX
	XORL   $0x80000000, AX
	MOVD   AX, X0
	PSHUFD $0x00, X0, X0

	MOVQ R9, R11 // save old k
	CMPQ R9, $3
	JL   loop2_small

loop2_wide:
	MOVOU    -12(SI)(R9*4), X1
	PXOR     X15, X1
	PCMPGTL  X0, X1
	MOVMSKPS X1, AX
	CMPL     AX, $0x0F
	JE       loop2_step4
	XORL     $0x0F, AX
	BSRL     AX, DX
	LEAL     -3(R9)(DX*1), R9
	JMP      loop2_found

loop2_step4:
	SUBQ $4, R9
	CMPQ R9, $3
	JGE  loop2_wide

loop2_small:
	MOVOU    (SI), X1
	PXOR     X15, X1
	PCMPGTL  X0, X1
	MOVMSKPS X1, AX
	MOVL     R9, CX
	MOVL     $-2, DX
	SHLL     CL, DX
	ORL      DX, AX
	NOTL     AX
	BSRL     AX, R9

loop2_found:
	MOVL  R11, AX
	SUBL  R9, AX
	SUBL  (SI)(R9*4), R10
	MOVL  AX, CX
	XORL  BX, CX
	SUBL  BX, CX
	MOVL  CX, (DI)
	IMULL AX, AX
	ADDL  AX, R14
	ADDQ  $4, DI
	INCQ  R15
	SUBQ  $1024, SI
	DECQ  R8
	CMPQ  R9, $1
	JLE   done
	CMPQ  R8, $4
	JG    loop2
	JL    done
	CMPQ  R9, R13
	JG    loop2

done:
	MOVQ R15, pos+56(FP)
	MOVQ R9, remK+64(FP)
	MOVL R10, remI+72(FP)
	MOVL R14, yy+76(FP)
	RET
