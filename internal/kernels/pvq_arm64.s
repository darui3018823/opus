//go:build arm64 && go1.27 && !purego

#include "textflag.h"

DATA pvqIota<>+0(SB)/4, $0
DATA pvqIota<>+4(SB)/4, $1
DATA pvqIota<>+8(SB)/4, $2
DATA pvqIota<>+12(SB)/4, $3
GLOBL pvqIota<>(SB), RODATA|NOPTR, $16

// Four lanes loaded at offset 12-4*k hold 2.0 in lane k and zero elsewhere.
DATA pvqTwo<>+0(SB)/4, $0
DATA pvqTwo<>+4(SB)/4, $0
DATA pvqTwo<>+8(SB)/4, $0
DATA pvqTwo<>+12(SB)/4, $0x40000000
DATA pvqTwo<>+16(SB)/4, $0
DATA pvqTwo<>+20(SB)/4, $0
DATA pvqTwo<>+24(SB)/4, $0
GLOBL pvqTwo<>(SB), RODATA|NOPTR, $28

// Same scheme as pvq_amd64.s: scores by division, the bin number in the low
// byte of each score, an unsigned integer maximum, and a count of the bins
// within 256 ulp of the best that sends near ties to the scalar step.

// func pvqPlaceNEON(s *PVQSearch, blocks, pulses int, xy, yy float32) (left int, xyOut, yyOut float32)
TEXT ·pvqPlaceNEON(SB), NOSPLIT, $704-48
	MOVD  s+0(FP), R0
	ADD   $704, R0, R1
	MOVD  blocks+8(FP), R2
	MOVD  pulses+16(FP), R3
	FMOVS xy+24(FP), F0
	FMOVS yy+28(FP), F1
	FMOVS $1.0, F2
	MOVD  $pvqIota<>(SB), R4
	VLD1  (R4), [V28.S4]
	MOVD  $pvqTwo<>(SB), R5
	MOVW  $0xffffff00, R6
	VDUP  R6, V29.S4
	MOVD  $4, R6
	VDUP  R6, V30.S4
	MOVD  $0x1f800000, R15

pulse:
	FADDS F2, F1, F5 // yy + 1

	// The scalar step compares by cross-multiplication, which must neither
	// overflow nor leave the normal range. That holds for yy + 1 in
	// [2^-30, 2^30) and a best score in [2^-32, 2^31): the bins' y are pulse
	// counts of at most 2^25, so every denominator is below 2^31 and every
	// numerator below 2^62. Other values, and NaN, go to the scalar step.
	FMOVS F5, R11
	MOVW  $0x30800000, R12
	SUBW  R12, R11, R11
	MOVW  $0x1e000000, R12
	CMPW  R12, R11
	BHS   out
	VDUP  V0.S[0], V3.S4
	VDUP  V5.S[0], V4.S4
	VEOR  V7.B16, V7.B16, V7.B16
	VORR  V28.B16, V28.B16, V6.B16
	MOVD  R0, R7
	MOVD  R1, R8
	MOVD  RSP, R9
	ADD   $8, R9
	MOVD  R2, R10

score:
	VLD1.P  32(R7), [V16.S4, V17.S4]
	VLD1.P  32(R8), [V18.S4, V19.S4]
	VFADD   V16.S4, V3.S4, V16.S4
	VFADD   V17.S4, V3.S4, V17.S4
	VFADD   V18.S4, V4.S4, V18.S4
	VFADD   V19.S4, V4.S4, V19.S4
	VFMUL   V16.S4, V16.S4, V16.S4
	VFMUL   V17.S4, V17.S4, V17.S4
	VFDIV   V18.S4, V16.S4, V16.S4
	VFDIV   V19.S4, V17.S4, V17.S4
	VADD    V30.S4, V6.S4, V20.S4
	VST1.P  [V16.S4, V17.S4], 32(R9)
	VAND    V29.B16, V16.B16, V21.B16
	VAND    V29.B16, V17.B16, V22.B16
	VORR    V6.B16, V21.B16, V21.B16
	VORR    V20.B16, V22.B16, V22.B16
	VADD    V30.S4, V20.S4, V6.S4
	VUMAX   V21.S4, V7.S4, V7.S4
	VUMAX   V22.S4, V7.S4, V7.S4
	SUBS    $1, R10
	BNE     score
	VUMAXV  V7.S4, V7
	VMOV    V7.S[0], R11

	// Only a best score in [2^-32, 2^31) counts; see above.
	MOVW $0x2f800000, R12
	SUBW R12, R11, R12
	CMPW R15, R12
	BHS  out
	ANDW $0xffffff00, R11, R12
	SUBW $256, R12
	VDUP R12, V9.S4
	VEOR V10.B16, V10.B16, V10.B16
	MOVD RSP, R9
	ADD  $8, R9
	MOVD R2, R10

count:
	VLD1.P 32(R9), [V16.S4, V17.S4]
	VCMGT  V9.S4, V16.S4, V16.S4
	VCMGT  V9.S4, V17.S4, V17.S4
	VADD   V16.S4, V10.S4, V10.S4
	VADD   V17.S4, V10.S4, V10.S4
	SUBS   $1, R10
	BNE    count
	VADDV  V10.S4, V10
	VMOV   V10.S[0], R12
	CMNW   $1, R12
	BNE    out

	// Place the pulse on bin R11&255: xy += x, yy += y, y += 2.
	AND   $255, R11, R11
	ADD   R11<<2, R0, R7
	ADD   R11<<2, R1, R8
	FMOVS (R7), F16
	FMOVS (R8), F17
	FADDS F16, F0, F0
	FADDS F17, F5, F1
	AND   $3, R11, R12
	SUB   R12<<2, R8, R8
	SUB   R12<<2, R5, R9
	ADD   $12, R9
	VLD1  (R9), [V16.S4]
	VLD1  (R8), [V17.S4]
	VFADD V16.S4, V17.S4, V17.S4
	VST1  [V17.S4], (R8)
	SUBS  $1, R3
	BNE   pulse

out:
	MOVD  R3, left+32(FP)
	FMOVS F0, xyOut+40(FP)
	FMOVS F1, yyOut+44(FP)
	RET
