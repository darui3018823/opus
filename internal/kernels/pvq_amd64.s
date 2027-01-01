//go:build amd64 && !purego

#include "textflag.h"

// Eight lanes loaded at offset 28-4*k hold 2.0 in lane k and zero elsewhere.
DATA pvqTwo<>+0(SB)/4, $0
DATA pvqTwo<>+4(SB)/4, $0
DATA pvqTwo<>+8(SB)/4, $0
DATA pvqTwo<>+12(SB)/4, $0
DATA pvqTwo<>+16(SB)/4, $0
DATA pvqTwo<>+20(SB)/4, $0
DATA pvqTwo<>+24(SB)/4, $0
DATA pvqTwo<>+28(SB)/4, $0x40000000
DATA pvqTwo<>+32(SB)/4, $0
DATA pvqTwo<>+36(SB)/4, $0
DATA pvqTwo<>+40(SB)/4, $0
DATA pvqTwo<>+44(SB)/4, $0
DATA pvqTwo<>+48(SB)/4, $0
DATA pvqTwo<>+52(SB)/4, $0
DATA pvqTwo<>+56(SB)/4, $0
GLOBL pvqTwo<>(SB), RODATA|NOPTR, $60

DATA pvqMask<>+0(SB)/4, $0xffffff00
GLOBL pvqMask<>(SB), RODATA|NOPTR, $4
DATA pvqOne<>+0(SB)/4, $0x3f800000
GLOBL pvqOne<>(SB), RODATA|NOPTR, $4
DATA pvqMaxVal<>+0(SB)/8, $0x5e8000005e800000 // 2^62: keeps s*t below 2^128
DATA pvqMaxVal<>+8(SB)/8, $0x5e8000005e800000
DATA pvqMaxVal<>+16(SB)/8, $0x5e8000005e800000
DATA pvqMaxVal<>+24(SB)/8, $0x5e8000005e800000
GLOBL pvqMaxVal<>(SB), RODATA|NOPTR, $32
DATA pvqMinT<>+0(SB)/8, $0x3080000030800000 // 2^-30: keeps best_s*t normal
DATA pvqMinT<>+8(SB)/8, $0x3080000030800000
DATA pvqMinT<>+16(SB)/8, $0x3080000030800000
DATA pvqMinT<>+24(SB)/8, $0x3080000030800000
GLOBL pvqMinT<>(SB), RODATA|NOPTR, $32
DATA pvqInf8<>+0(SB)/8, $0x7f8000007f800000 // +Inf (padding lanes in Y)
DATA pvqInf8<>+8(SB)/8, $0x7f8000007f800000
DATA pvqInf8<>+16(SB)/8, $0x7f8000007f800000
DATA pvqInf8<>+24(SB)/8, $0x7f8000007f800000
GLOBL pvqInf8<>(SB), RODATA|NOPTR, $32

// SCORE computes (xy+x)^2 / (yy+y) for eight bins into s, and records in Y6
// any lane whose numerator s or finite denominator t leaves the range where
// float32 cross-multiplication (bestDen*s vs t*bestNum) cannot overflow or
// underflow into subnormals (s < 2^62 and 2^-30 <= finite t < 2^62).
// Y3 and Y4 hold xy and yy (already incremented) in every lane.
#define SCORE(x, y, s, t) \
	VADDPS   x, Y3, s \
	VADDPS   y, Y4, t \
	VMULPS   s, s, s \
	VCMPPS   $5, pvqMaxVal<>(SB), s, Y8 \
	VDIVPS   t, s, s \
	VPOR     Y8, Y6, Y6 \
	VCMPPS   $9, pvqMinT<>(SB), t, Y8 \
	VPOR     Y8, Y6, Y6 \
	VCMPPS   $5, pvqMaxVal<>(SB), t, Y8 \
	VPCMPEQD pvqInf8<>(SB), t, Y9 \
	VPANDN   Y8, Y9, Y8 \
	VPOR     Y8, Y6, Y6

// PACK replaces the low byte of each score by its bin number, so that an
// unsigned integer maximum carries the bin along.
#define PACK(s, idx, p) \
	VPAND Y12, s, p \
	VPOR  idx, p, p

// REDUCE leaves the largest lane of Y7 in AX.
#define REDUCE \
	VEXTRACTI128 $1, Y7, X8 \
	VPMAXUD      X8, X7, X7 \
	VPSHUFD      $0x4E, X7, X8 \
	VPMAXUD      X8, X7, X7 \
	VPSHUFD      $0xB1, X7, X8 \
	VPMAXUD      X8, X7, X7 \
	VMOVD        X7, AX

// CHECK leaves for the scalar step if any lane's numerator/denominator left
// the safe cross-multiplication range (Y6 != 0) or if the best score AX is
// outside [2^-32, +Inf) (keeping best_s >= 2^-62 so best_s*t >= 2^-92 is
// normal), and sets Y9 to that score less 256 ulp, the bound the other bins
// must respect.
#define CHECK \
	VPTEST       Y6, Y6 \
	JNZ          out \
	LEAL         -0x2f800000(AX), R9 \
	CMPL         R9, $0x50000000 \
	JAE          out \
	MOVL         AX, R10 \
	ANDL         $0xffffff00, R10 \
	SUBL         $256, R10 \
	VMOVD        R10, X9 \
	VPBROADCASTD X9, Y9

// COMMIT places the pulse on bin AX&255: xy += x, yy += y, y += 2. The
// eight-lane read-modify-write keeps the next pass's load of y forwardable.
#define COMMIT \
	MOVBLZX AX, AX \
	VADDSS  (SI)(AX*4), X0, X0 \
	VADDSS  (DI)(AX*4), X5, X1 \
	MOVL    AX, R10 \
	ANDL    $7, AX \
	SUBL    AX, R10 \
	NEGQ    AX \
	VMOVUPS 28(R12)(AX*4), Y8 \
	VADDPS  (DI)(R10*4), Y8, Y8 \
	VMOVUPS Y8, (DI)(R10*4)

// START broadcasts xy and yy+1 for the next pulse; X5 keeps yy+1, Y6 clears
// the out-of-range lane accumulator.
#define START \
	VADDSS       X2, X1, X5 \
	VBROADCASTSS X0, Y3 \
	VBROADCASTSS X5, Y4 \
	VPXOR        Y6, Y6, Y6

// func pvqPlaceAVX2(s *PVQSearch, blocks, pulses int, xy, yy float32) (left int, xyOut, yyOut float32)
TEXT ·pvqPlaceAVX2(SB), NOSPLIT, $704-48
	MOVQ         s+0(FP), SI
	LEAQ         704(SI), DI
	MOVQ         blocks+8(FP), CX
	MOVQ         pulses+16(FP), R8
	VMOVSS       xy+24(FP), X0
	VMOVSS       yy+28(FP), X1
	VMOVSS       pvqOne<>(SB), X2
	VPBROADCASTD pvqMask<>(SB), Y12
	LEAQ         pvqTwo<>(SB), R12
	LEAQ         ·pvqIndex(SB), R11
	CMPQ         CX, $2
	JEQ          two
	JLT          one
	SHLQ         $5, CX

pulse:
	START
	VPXOR Y7, Y7, Y7
	XORQ  BX, BX

score:
	SCORE((SI)(BX*1), (DI)(BX*1), Y10, Y11)
	VMOVDQU Y10, (SP)(BX*1)
	PACK(Y10, (R11)(BX*1), Y10)
	VPMAXUD Y10, Y7, Y7
	ADDQ    $32, BX
	CMPQ    BX, CX
	JLT     score
	REDUCE
	CHECK
	XORQ    BX, BX
	XORL    R13, R13

count:
	VMOVDQU   (SP)(BX*1), Y10
	VPCMPGTD  Y9, Y10, Y10
	VMOVMSKPS Y10, R9
	POPCNTL   R9, R9
	ADDL      R9, R13
	ADDQ      $32, BX
	CMPQ      BX, CX
	JLT       count
	CMPL      R13, $1
	JNE       out
	COMMIT
	DECQ      R8
	JNZ       pulse
	JMP       out

one:
	START
	SCORE((SI), (DI), Y10, Y11)
	PACK(Y10, (R11), Y7)
	REDUCE
	CHECK
	VPCMPGTD  Y9, Y10, Y10
	VMOVMSKPS Y10, R9
	LEAL      -1(R9), R10
	TESTL     R10, R9
	JNZ       out
	COMMIT
	DECQ      R8
	JNZ       one
	JMP       out

two:
	START
	SCORE((SI), (DI), Y10, Y11)
	SCORE(32(SI), 32(DI), Y13, Y14)
	PACK(Y10, (R11), Y7)
	PACK(Y13, 32(R11), Y15)
	VPMAXUD   Y15, Y7, Y7
	REDUCE
	CHECK
	VPCMPGTD  Y9, Y10, Y10
	VPCMPGTD  Y9, Y13, Y13
	VMOVMSKPS Y10, R9
	VMOVMSKPS Y13, R13
	SHLL      $8, R13
	ORL       R13, R9
	LEAL      -1(R9), R10
	TESTL     R10, R9
	JNZ       out
	COMMIT
	DECQ      R8
	JNZ       two

out:
	MOVQ   R8, left+32(FP)
	VMOVSS X0, xyOut+40(FP)
	VMOVSS X1, yyOut+44(FP)
	VZEROUPPER
	RET

// Eight lanes loaded at offset 32-4*k have the first k set.
DATA pvqLanes<>+0(SB)/8, $-1
DATA pvqLanes<>+8(SB)/8, $-1
DATA pvqLanes<>+16(SB)/8, $-1
DATA pvqLanes<>+24(SB)/8, $-1
DATA pvqLanes<>+32(SB)/8, $0
DATA pvqLanes<>+40(SB)/8, $0
DATA pvqLanes<>+48(SB)/8, $0
DATA pvqLanes<>+56(SB)/8, $0
GLOBL pvqLanes<>(SB), RODATA|NOPTR, $64

DATA pvqInf<>+0(SB)/4, $0x7f800000
GLOBL pvqInf<>(SB), RODATA|NOPTR, $4

// func pvqLoadAVX2(s *PVQSearch, x *float32, n int)
TEXT ·pvqLoadAVX2(SB), NOSPLIT, $0-24
	MOVQ   s+0(FP), DI
	MOVQ   x+8(FP), SI
	MOVQ   n+16(FP), CX
	VXORPS Y7, Y7, Y7
	SUBQ   $8, CX
	JLT    loadtail

loadblock:
	VMOVUPS (SI), Y0
	VCMPPS  $1, Y7, Y0, Y1  // x < 0
	VPSLLD  $31, Y1, Y2
	VXORPS  Y2, Y0, Y0
	VMOVUPS Y0, (DI)
	VMOVUPS Y7, 704(DI)
	VMOVDQU Y1, 1408(DI)
	ADDQ    $32, SI
	ADDQ    $32, DI
	SUBQ    $8, CX
	JGE     loadblock

loadtail:
	ADDQ         $8, CX
	JEQ          loaddone
	LEAQ         pvqLanes<>+32(SB), R8
	SHLQ         $2, CX
	SUBQ         CX, R8
	VMOVDQU      (R8), Y3
	VBROADCASTSS pvqInf<>(SB), Y4
	VMASKMOVPS   (SI), Y3, Y0
	VCMPPS       $1, Y7, Y0, Y1
	VPSLLD       $31, Y1, Y2
	VXORPS       Y2, Y0, Y0
	VANDNPS      Y4, Y3, Y4      // infinity in the lanes after x
	VMOVUPS      Y0, (DI)
	VMOVUPS      Y4, 704(DI)
	VMOVDQU      Y1, 1408(DI)

loaddone:
	VZEROUPPER
	RET

// func pvqPulsesAVX2(s *PVQSearch, iy *int32, n int)
TEXT ·pvqPulsesAVX2(SB), NOSPLIT, $0-24
	MOVQ s+0(FP), SI
	MOVQ iy+8(FP), DI
	MOVQ n+16(FP), CX
	SUBQ $8, CX
	JLT  pulsetail

pulseblock:
	VCVTTPS2DQ 704(SI), Y0
	VMOVDQU    1408(SI), Y1
	VPSRAD     $1, Y0, Y0
	VPXOR      Y1, Y0, Y0
	VPSUBD     Y1, Y0, Y0
	VMOVDQU    Y0, (DI)
	ADDQ       $32, SI
	ADDQ       $32, DI
	SUBQ       $8, CX
	JGE        pulseblock

pulsetail:
	ADDQ       $8, CX
	JEQ        pulsedone
	LEAQ       pvqLanes<>+32(SB), R8
	SHLQ       $2, CX
	SUBQ       CX, R8
	VMOVDQU    (R8), Y3
	VCVTTPS2DQ 704(SI), Y0
	VMOVDQU    1408(SI), Y1
	VPSRAD     $1, Y0, Y0
	VPXOR      Y1, Y0, Y0
	VPSUBD     Y1, Y0, Y0
	VPMASKMOVD Y0, Y3, (DI)

pulsedone:
	VZEROUPPER
	RET
