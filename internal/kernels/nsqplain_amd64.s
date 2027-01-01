//go:build amd64 && !purego

#include "go_asm.h"
#include "textflag.h"

DATA nsqpHalf<>+0(SB)/4, $1
GLOBL nsqpHalf<>(SB), RODATA|NOPTR, $4

// DOT leaves the sum of a filter's products with the samples 3 to 18 back in
// the eight lanes of out, each product shifted right by 16.
#define DOT(buf, even, odd, out, t0, t1, t2) \
	VMOVDQU  (buf+0)(R11)(CX*4), out   \
	VMOVDQU  (buf+32)(R11)(CX*4), t0   \
	VPSRLQ   $32, out, t1              \
	VPSRLQ   $32, t0, t2               \
	VPMULDQ  (even+0)(R11), out, out   \
	VPMULDQ  (even+32)(R11), t0, t0    \
	VPMULDQ  (odd+0)(R11), t1, t1      \
	VPMULDQ  (odd+32)(R11), t2, t2     \
	VPADDD   t0, out, out              \
	VPADDD   t2, t1, t1                \
	VPSRLQ   $32, out, out             \
	VPBLENDD $0xAA, t1, out, out

// func nsqPlainAVX2(s *NSQPlain)
//
// R11 is s, CX the sample. The values of the last sample are in R14 (sLPC_Q14),
// R9 (sDiff_shp_Q14), R8 (sLF_AR_shp_Q14) and R15 (sLTP_shp_Q14), all with 64
// bits; R13 is the seed. SI and DI are where sLTP_shp_Q14 and sLTP_Q15 of
// sample 0 go, R10 and R12 what it takes of them one lag back.
//
// The last two samples are not part of the vectors, as a load that needs a
// store that is not in the cache yet has to wait for it.
TEXT ·nsqPlainAVX2(SB), NOSPLIT, $0-8
	MOVQ    s+0(FP), R11
	MOVQ    NSQPlain_shp(R11), SI
	MOVQ    NSQPlain_pred(R11), DI
	MOVQ    NSQPlain_shpLag(R11), R10
	MOVQ    NSQPlain_predLag(R11), R12
	MOVL    NSQPlain_Seed(R11), R13
	MOVLQSX NSQPlain_LFAR(R11), R8
	MOVLQSX (NSQPlain_SLPC+68)(R11), R14
	MOVLQSX (NSQPlain_Diff+68)(R11), R9
	MOVLQSX -4(SI), R15
	MOVL    $0, NSQPlain_ltp(R11)
	MOVL    $0, NSQPlain_ltp2(R11)
	XORL    CX, CX

loop:
	DOT(NSQPlain_SLPC, NSQPlain_lpcEven, NSQPlain_lpcOdd, Y0, Y2, Y3, Y4)
	DOT(NSQPlain_Diff, NSQPlain_arEven, NSQPlain_arOdd, Y1, Y5, Y6, Y7)
	VPHADDD      Y1, Y0, Y0
	VEXTRACTI128 $1, Y0, X1
	VPADDD       X1, X0, X0
	VPHADDD      X0, X0, X0

	// ltp = LTP_pred_Q13, ltp2 twice that
	XORL         AX, AX
	TESTQ        R12, R12
	JZ           noltp
	VPMOVSXDQ    -16(R12)(CX*4), Y6
	VPMULDQ      NSQPlain_b(R11), Y6, Y6
	VEXTRACTI128 $1, Y6, X7
	VPADDD       X7, X6, X6
	VPSHUFD      $0xEE, X6, X7
	VPADDD       X7, X6, X6
	VPEXTRD      $1, X6, AX
	MOVLQSX      (R12)(CX*4), DX
	IMULQ        NSQPlain_b0(R11), DX
	SARQ         $16, DX
	LEAL         2(AX)(DX*1), AX
	LEAL         (AX)(AX*1), BX
	MOVL         BX, NSQPlain_ltp2(R11)

noltp:
	// ltp less n_LTP_Q13
	TESTQ   R10, R10
	JZ      noharm
	MOVLQSX (R10)(CX*4), BX
	MOVLQSX -8(R10)(CX*4), DX
	ADDQ    DX, BX
	MOVLQSX BX, DX
	CMPQ    BX, DX
	JNE     harmsat

harm:
	IMULQ   NSQPlain_harmLo(R11), BX
	SARQ    $16, BX
	MOVLQSX -4(R10)(CX*4), DX
	IMULQ   NSQPlain_harmHi(R11), DX
	SARQ    $16, DX
	ADDL    DX, BX
	ADDL    BX, BX
	SUBL    BX, AX
	MOVL    AX, NSQPlain_ltp(R11)

noharm:
	// The seed, and in R13's sign bit what flips the residual
	IMUL3L $196314165, R13, R13
	ADDL   $907633515, R13

	// AX = LPC_pred_Q10
	VMOVD   X0, AX
	ADDL    NSQPlain_lpcHalf(R11), AX
	MOVLQSX (NSQPlain_SLPC+64)(R11)(CX*4), DX
	IMULQ   NSQPlain_lpc1(R11), DX
	SARQ    $16, DX
	ADDL    DX, AX
	IMULQ   NSQPlain_lpc0(R11), R14
	SARQ    $16, R14
	ADDL    R14, AX

	// BX = n_AR_Q12
	VPEXTRD $1, X0, BX
	ADDL    NSQPlain_arHalf(R11), BX
	MOVLQSX (NSQPlain_Diff+64)(R11)(CX*4), DX
	IMULQ   NSQPlain_ar1(R11), DX
	SARQ    $16, DX
	ADDL    DX, BX
	IMULQ   NSQPlain_ar0(R11), R9
	SARQ    $16, R9
	ADDL    R9, BX
	MOVQ    NSQPlain_tilt(R11), DX
	IMULQ   R8, DX
	SARQ    $16, DX
	LEAL    (DX)(BX*2), BX

	// R15 = n_LF_Q12
	IMULQ NSQPlain_lfLo(R11), R15
	SARQ  $16, R15
	IMULQ NSQPlain_lfHi(R11), R8
	SARQ  $16, R8
	ADDL  R8, R15

	// DX = the prediction less the noise shaping, in Q10
	LEAL    (AX*4), DX
	SUBL    BX, DX
	SUBL    R15, DX
	TESTQ   R10, R10
	JZ      nolag
	ADDL    DX, DX
	ADDL    NSQPlain_ltp(R11), DX
	MOVLQSX DX, DX
	ADDQ    $4, DX
	SARQ    $3, DX

residual:
	// R9 = r_Q10, with the sign flipped if R14 is -1
	MOVL NSQPlain_X(R11)(CX*4), R9
	SUBL DX, R9
	MOVL R13, R14
	SARL $31, R14
	XORL R14, R9
	SUBL R14, R9
	LEAL 31744(R9), DX
	CMPL DX, $62464
	JHI  clamp

clamped:
	// R9 = level of the pulse DX
	MOVL    R9, DX
	SUBL    NSQPlain_offsetQ10(R11), DX
	CMPL    NSQPlain_rdo(R11), $0
	JNE     rdo

level:
	SARL    $10, DX
	MOVLQSX DX, DX
	ADDL    R9, R9
	LEAQ    1(DX), R8
	CMPL    R9, (NSQPlain_above+128)(R11)(DX*4)
	MOVL    (NSQPlain_level+128)(R11)(DX*4), R9
	CMOVLGT (NSQPlain_level+132)(R11)(DX*4), R9
	CMOVQGT R8, DX
	MOVW    DX, NSQPlain_pulse(R11)(CX*2)
	ADDL    DX, R13

	// R9 = LPC_exc_Q14, R14 = xq_Q14
	XORL    R14, R9
	SUBL    R14, R9
	ADDL    NSQPlain_ltp2(R11), R9
	LEAL    (R9)(R9*1), DX
	MOVL    DX, (DI)(CX*4)
	SHLL    $4, AX
	ADDL    R9, AX
	MOVLQSX AX, R14
	MOVL    AX, (NSQPlain_SLPC+72)(R11)(CX*4)

	// The states of the noise shaping
	MOVL    NSQPlain_X(R11)(CX*4), DX
	SHLL    $4, DX
	SUBL    DX, AX
	MOVLQSX AX, R9
	MOVL    AX, (NSQPlain_Diff+72)(R11)(CX*4)
	SHLL    $2, BX
	SUBL    BX, AX
	MOVLQSX AX, R8
	SHLL    $2, R15
	SUBL    R15, AX
	MOVLQSX AX, R15
	MOVL    AX, (SI)(CX*4)

	INCQ CX
	CMPQ CX, NSQPlain_length(R11)
	JLT  loop

	MOVL R13, NSQPlain_Seed(R11)
	MOVL R8, NSQPlain_LFAR(R11)

	// xq: eight samples at a time, the last eight if fewer are left
	MOVQ         NSQPlain_xq(R11), DI
	VMOVDQU      NSQPlain_gain(R11), Y7
	VPBROADCASTD nsqpHalf<>(SB), Y6
	XORL         BX, BX
	SUBQ         $8, CX

output:
	VMOVDQU      (NSQPlain_SLPC+72)(R11)(BX*4), Y0
	VPSRLQ       $32, Y0, Y1
	VPMULDQ      Y7, Y0, Y0
	VPMULDQ      Y7, Y1, Y1
	VPSRLQ       $16, Y0, Y0
	VPSLLQ       $16, Y1, Y1
	VPBLENDD     $0xAA, Y1, Y0, Y0
	VPSRAD       $7, Y0, Y0
	VPADDD       Y6, Y0, Y0
	VPSRAD       $1, Y0, Y0
	VEXTRACTI128 $1, Y0, X1
	VPACKSSDW    X1, X0, X0
	VMOVDQU      X0, (DI)(BX*2)
	CMPQ         BX, CX
	JGE          done
	ADDQ         $8, BX
	CMPQ         BX, CX
	CMOVQGT      CX, BX
	JMP          output

done:
	VZEROUPPER
	RET

harmsat:
	SARQ    $63, BX
	XORL    $0x7fffffff, BX
	MOVLQSX BX, BX
	JMP     harm

nolag:
	MOVLQSX DX, DX
	ADDQ    $2, DX
	SARQ    $2, DX
	JMP     residual

clamp:
	MOVL    $-31744, DX
	CMPL    R9, DX
	CMOVLLT DX, R9
	MOVL    $30720, DX
	CMPL    R9, DX
	CMOVLGT DX, R9
	JMP     clamped

rdo:
	// Pull it towards zero by at most rdo.
	MOVL    DX, R8
	SARL    $31, R8
	NEGL    R8
	ADDL    DX, R8
	CMPL    R8, NSQPlain_rdo(R11)
	CMOVLGT NSQPlain_rdo(R11), R8
	NEGL    R8
	CMPL    R8, NSQPlain_rdo(R11)
	CMOVLGT NSQPlain_rdo(R11), R8
	ADDL    R8, DX
	JMP     level
