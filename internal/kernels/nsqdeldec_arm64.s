//go:build arm64 && go1.27 && !purego

#include "go_asm.h"
#include "textflag.h"

// Constants, four lanes each.
#define cSame 0 // VTBL index that changes nothing
#define cSplat 16 // a lane number times this plus cBytes is its VTBL index
#define cBytes 32
#define cSplat8 48 // the same for lanes of 64 bits
#define cBytes8 64
#define cMul 80 // silk_RAND
#define cAdd 96
#define cLo 112 // limits of r_Q10
#define cHi 128
#define cAdj 144 // QUANT_LEVEL_ADJUST_Q10
#define cStep 160
#define cPenalty 176 // silk_int32_MAX >> 4

DATA nsqnConst<>+0(SB)/8, $0x0706050403020100
DATA nsqnConst<>+8(SB)/8, $0x0f0e0d0c0b0a0908
DATA nsqnConst<>+16(SB)/8, $0x0404040404040404
DATA nsqnConst<>+24(SB)/8, $0x0404040404040404
DATA nsqnConst<>+32(SB)/8, $0x0302010003020100
DATA nsqnConst<>+40(SB)/8, $0x0302010003020100
DATA nsqnConst<>+48(SB)/8, $0x0808080808080808
DATA nsqnConst<>+56(SB)/8, $0x0808080808080808
DATA nsqnConst<>+64(SB)/8, $0x0706050403020100
DATA nsqnConst<>+72(SB)/8, $0x0706050403020100
DATA nsqnConst<>+80(SB)/8, $0x0bb384350bb38435
DATA nsqnConst<>+88(SB)/8, $0x0bb384350bb38435
DATA nsqnConst<>+96(SB)/8, $0x3619636b3619636b
DATA nsqnConst<>+104(SB)/8, $0x3619636b3619636b
DATA nsqnConst<>+112(SB)/8, $0xffff8400ffff8400
DATA nsqnConst<>+120(SB)/8, $0xffff8400ffff8400
DATA nsqnConst<>+128(SB)/8, $0x0000780000007800
DATA nsqnConst<>+136(SB)/8, $0x0000780000007800
DATA nsqnConst<>+144(SB)/8, $0x0000005000000050
DATA nsqnConst<>+152(SB)/8, $0x0000005000000050
DATA nsqnConst<>+160(SB)/8, $0x0000040000000400
DATA nsqnConst<>+168(SB)/8, $0x0000040000000400
DATA nsqnConst<>+176(SB)/8, $0x07ffffff07ffffff
DATA nsqnConst<>+184(SB)/8, $0x07ffffff07ffffff
GLOBL nsqnConst<>(SB), RODATA|NOPTR, $192

// The kernel's working copies, from the first multiple of 16 bytes in
// NSQDelDec.work on. Coefficients are kept times 2^15: SQDMULH, twice the
// product shifted right by 32, is then silk_SMULWB or silk_SMULWT to the bit.
#define wAR 0        // shaping coefficients, one word each
#define wA 96        // 16 prediction coefficients, oldest sample first
#define wLPCHalf 160
#define wARHalf 176
#define wTilt 192
#define wLFLo 208
#define wLFHi 224
#define wB 240       // LTP coefficients 4 to 1
#define wLambda 256  // int16(Lambda_Q10)
#define wLanes 272   // scratch
#define wSave 288    // registers during warp2
#define wSrc 368     // where warp2 finds the filter state of each lane
#define wDst 400     // where it writes the next one
#define wWarp 408    // the warping
#define wBuf 416     // two times two filter states of 24 words

// func nsqDelDecNEON(d *NSQDelDec, c *nsqCall) (done int)
//
// Runs all samples of silk_noise_shape_quantizer_del_dec, one state per lane.
// The Go assembler has no SQDMULH, hence the WORDs. All arithmetic wraps or
// saturates in 32 bits as in the C code, so no input is out of range.
//
// R0 is d, R1 is c, R26 the working copies, R25 the constants, R2 the sample
// and R3 their number, R4 and R5 the byte offsets in the rings of the newest
// and the delayed sample, R6 the row of SLPC_Q14 of the oldest sample of the
// prediction, R7 the input, R8 and R9 the lagged signals or 0, R20 to R22,
// R24 parameters.
//
// Between samples, V19 is SeedInit, V20 the state each lane is a copy of, V21
// the newest sLTP_shp_Q14, V22 RD_Q10, V23 Diff_Q14, V24 LF_AR_Q14, V25 the
// seeds, V26 to V29 the paths, shifted so that the bit of the delayed sample
// is on top, and V30 the warping. A state that is replaced takes over its new
// values at once in these; V31 is the VTBL index that does the same to the
// rows of SAR2_Q14 and SLPC_Q14 (but the newest) when the next sample loads
// them.
//
// Rows of the warped filter need the row before, and that chain bounds the
// speed. With two states, integer instructions run it in half the time of
// vectors: R10 is 1 then, SAR2_Q14 is in wBuf, one state after the other, and
// a state that is replaced takes over the address in wSrc.
TEXT ·nsqDelDecNEON(SB), NOSPLIT, $0-24
	MOVD d+0(FP), R0
	MOVD c+8(FP), R1
	ADD  $(NSQDelDec_work+15), R0, R26
	AND  $~15, R26
	MOVD $nsqnConst<>(SB), R25

	// Coefficients
	MOVD nsqCall_order(R1), R11
	MOVD nsqCall_ar(R1), R12
	ADD  $wAR, R26, R13
	MOVD R11, R14

fillar:
	MOVH.P 2(R12), R15
	LSLW   $15, R15
	MOVW.P R15, 4(R13)
	SUBS   $1, R14
	BNE    fillar

	VEOR  V0.B16, V0.B16, V0.B16
	FSTPQ (F0, F0), wA(R26)
	FSTPQ (F0, F0), (wA+32)(R26)
	MOVD  nsqCall_lpcOrder(R1), R14
	MOVD  R14, R21
	MOVD  nsqCall_aq12(R1), R12
	ADD   $(wA+60), R26, R13

filllpc:
	MOVH.P 2(R12), R15
	LSLW   $15, R15
	MOVW.P R15, -4(R13)
	SUBS   $1, R14
	BNE    filllpc

	LSR   $1, R21, R12
	VDUP  R12, V0.S4
	FMOVQ F0, wLPCHalf(R26)
	LSR   $1, R11, R12
	VDUP  R12, V0.S4
	FMOVQ F0, wARHalf(R26)
	MOVW  nsqCall_tilt(R1), R12
	ASRW  $1, R12
	VDUP  R12, V0.S4
	FMOVQ F0, wTilt(R26)
	MOVW  nsqCall_lfLo(R1), R12
	ASRW  $1, R12
	VDUP  R12, V0.S4
	FMOVQ F0, wLFLo(R26)
	MOVW  nsqCall_lfHi(R1), R12
	ASRW  $1, R12
	VDUP  R12, V0.S4
	FMOVQ F0, wLFHi(R26)
	FMOVQ nsqCall_b(R1), F0
	FMOVQ (nsqCall_b+16)(R1), F1
	VUZP1 V1.S4, V0.S4, V0.S4
	VSSHR $1, V0.S4, V0.S4
	FMOVQ F0, wB(R26)
	MOVH  nsqCall_lambda(R1), R12
	VDUP  R12, V0.S4
	FMOVQ F0, wLambda(R26)
	MOVD  nsqCall_negWarp(R1), R12
	NEG   R12, R12
	MOVD  R12, wWarp(R26)
	LSLW  $15, R12
	VDUP  R12, V30.S4
	LSR   $1, R11 // pairs of rows

	MOVD   nsqCall_length(R1), R3
	MOVD   nsqCall_x(R1), R7
	MOVD   nsqCall_predLag(R1), R8
	MOVD   nsqCall_shpLag(R1), R9
	MOVD   nsqCall_from(R1), R24
	MOVBU  nsqCall_rdoOn(R1), R22
	MOVD   nsqCall_delay(R1), R20
	MOVD   nsqCall_index(R1), R4
	ADD    R20, R4, R5
	SUB    $40, R5, R12
	CMP    $40, R5
	CSEL   GE, R12, R5, R5
	LSL    $4, R4
	LSL    $4, R5

	// The states. Lanes without one become copies.
	FMOVQ nsqCall_own(R1), F20
	FMOVQ cSplat(R25), F0
	FMOVQ cBytes(R25), F1
	VMUL  V0.S4, V20.S4, V31.S4
	VADD  V1.S4, V31.S4, V31.S4
	ADD   R4, R0, R12
	FMOVQ NSQStates_ShapeQ14(R12), F21
	FMOVQ NSQStates_RDQ10(R0), F22
	FMOVQ NSQStates_DiffQ14(R0), F23
	FMOVQ NSQStates_LFARQ14(R0), F24
	FMOVQ NSQStates_Seed(R0), F25
	FMOVQ NSQStates_SeedInit(R0), F19
	VTBL  V31.B16, [V21.B16], V21.B16
	VTBL  V31.B16, [V22.B16], V22.B16
	VTBL  V31.B16, [V23.B16], V23.B16
	VTBL  V31.B16, [V24.B16], V24.B16
	VTBL  V31.B16, [V25.B16], V25.B16
	VTBL  V31.B16, [V19.B16], V19.B16

	FMOVQ (NSQStates_Path+0)(R0), F28
	FMOVQ (NSQStates_Path+16)(R0), F29
	FMOVQ (NSQStates_Path+32)(R0), F26
	FMOVQ (NSQStates_Path+48)(R0), F27
	VORR  V20.B16, V20.B16, V9.B16
	// Permute the paths by the lanes in V9
	VZIP1 V9.S4, V9.S4, V8.S4
	VZIP2 V9.S4, V9.S4, V9.S4
	FMOVQ cSplat8(R25), F0
	FMOVQ cBytes8(R25), F4
	VMUL  V0.S4, V8.S4, V8.S4
	VMUL  V0.S4, V9.S4, V9.S4
	VADD  V4.S4, V8.S4, V8.S4
	VADD  V4.S4, V9.S4, V9.S4
	VTBL  V8.B16, [V28.B16, V29.B16], V0.B16
	VTBL  V9.B16, [V28.B16, V29.B16], V29.B16
	VORR  V0.B16, V0.B16, V28.B16
	VTBL  V8.B16, [V26.B16, V27.B16], V0.B16
	VTBL  V9.B16, [V26.B16, V27.B16], V27.B16
	VORR  V0.B16, V0.B16, V26.B16
	MOVD  $64, R12
	SUB   R20, R12
	VDUP  R12, V0.D2
	VUSHL V0.D2, V28.D2, V28.D2
	VUSHL V0.D2, V29.D2, V29.D2
	VUSHL V0.D2, V26.D2, V26.D2
	VUSHL V0.D2, V27.D2, V27.D2

	ADD  $NSQStates_SAR2Q14, R0, R12
	MOVD R11, R14

initar:
	FLDPQ   (R12), (F0, F1)
	VTBL    V31.B16, [V0.B16], V0.B16
	VTBL    V31.B16, [V1.B16], V1.B16
	FSTPQ.P (F0, F1), 32(R12)
	SUBS    $1, R14
	BNE     initar

	VMOV V20.S[2], R12
	CMPW $0, R12
	CSET EQ, R10
	CBZ  R10, initslpc
	ADD  $NSQStates_SAR2Q14, R0, R12
	ADD  $wBuf, R26, R13
	MOVD R13, (wSrc+0)(R26)
	ADD  $96, R13, R14
	MOVD R14, (wSrc+8)(R26)
	ADD  $192, R13, R14
	MOVD R14, wDst(R26)
	LSL  $1, R11, R14

initbuf:
	LDPW   (R12), (R15, R16)
	ADD    $16, R12
	MOVW   R16, 96(R13)
	MOVW.P R15, 4(R13)
	SUBS   $1, R14
	BNE    initbuf

initslpc:
	ADD  $NSQDelDec_SLPCQ14, R0, R6
	MOVD R6, R12
	MOVD $8, R14

initlpc:
	FLDPQ   (R12), (F0, F1)
	VTBL    V31.B16, [V0.B16], V0.B16
	VTBL    V31.B16, [V1.B16], V1.B16
	FSTPQ.P (F0, F1), 32(R12)
	SUBS    $1, R14
	BNE     initlpc
	FMOVQ   cSame(R25), F31
	MOVD    ZR, R2

sample:
	// s.Index and the delayed sample
	SUBS $16, R4
	ADD  $640, R4, R12
	CSEL MI, R12, R4, R4
	SUBS $16, R5
	ADD  $640, R5, R12
	CSEL MI, R12, R5, R5

	// V10 = LPC_pred_Q14
	FMOVQ wLPCHalf(R26), F0
	CMP   $10, R21
	BLE   lpc10
	FMOVQ (wA+0)(R26), F1
	FLDPQ 0(R6), (F2, F3)
	VTBL V31.B16, [V2.B16], V2.B16
	VTBL V31.B16, [V3.B16], V3.B16
	FSTPQ (F2, F3), 0(R6)
	WORD $0x4f81c042 // SQDMULH V1.S[0], V2.S4, V2.S4
	VADD V2.S4, V0.S4, V0.S4
	WORD $0x4fa1c063 // SQDMULH V1.S[1], V3.S4, V3.S4
	VADD V3.S4, V0.S4, V0.S4
	FLDPQ 32(R6), (F2, F3)
	VTBL V31.B16, [V2.B16], V2.B16
	VTBL V31.B16, [V3.B16], V3.B16
	FSTPQ (F2, F3), 32(R6)
	WORD $0x4f81c842 // SQDMULH V1.S[2], V2.S4, V2.S4
	VADD V2.S4, V0.S4, V0.S4
	WORD $0x4fa1c863 // SQDMULH V1.S[3], V3.S4, V3.S4
	VADD V3.S4, V0.S4, V0.S4
	FMOVQ (wA+16)(R26), F1
	FLDPQ 64(R6), (F2, F3)
	VTBL V31.B16, [V2.B16], V2.B16
	VTBL V31.B16, [V3.B16], V3.B16
	FSTPQ (F2, F3), 64(R6)
	WORD $0x4f81c042 // SQDMULH V1.S[0], V2.S4, V2.S4
	VADD V2.S4, V0.S4, V0.S4
	WORD $0x4fa1c063 // SQDMULH V1.S[1], V3.S4, V3.S4
	VADD V3.S4, V0.S4, V0.S4
	FLDPQ 96(R6), (F2, F3)
	VTBL V31.B16, [V2.B16], V2.B16
	VTBL V31.B16, [V3.B16], V3.B16
	FSTPQ (F2, F3), 96(R6)
	WORD $0x4f81c842 // SQDMULH V1.S[2], V2.S4, V2.S4
	VADD V2.S4, V0.S4, V0.S4
	WORD $0x4fa1c863 // SQDMULH V1.S[3], V3.S4, V3.S4
	VADD V3.S4, V0.S4, V0.S4
	FMOVQ (wA+32)(R26), F1
	FLDPQ 128(R6), (F2, F3)
	VTBL V31.B16, [V2.B16], V2.B16
	VTBL V31.B16, [V3.B16], V3.B16
	FSTPQ (F2, F3), 128(R6)
	WORD $0x4f81c042 // SQDMULH V1.S[0], V2.S4, V2.S4
	VADD V2.S4, V0.S4, V0.S4
	WORD $0x4fa1c063 // SQDMULH V1.S[1], V3.S4, V3.S4
	VADD V3.S4, V0.S4, V0.S4
	FLDPQ 160(R6), (F2, F3)
	VTBL V31.B16, [V2.B16], V2.B16
	VTBL V31.B16, [V3.B16], V3.B16
	FSTPQ (F2, F3), 160(R6)
	WORD $0x4f81c842 // SQDMULH V1.S[2], V2.S4, V2.S4
	VADD V2.S4, V0.S4, V0.S4
	WORD $0x4fa1c863 // SQDMULH V1.S[3], V3.S4, V3.S4
	VADD V3.S4, V0.S4, V0.S4
	FMOVQ (wA+48)(R26), F1
	FLDPQ 192(R6), (F2, F3)
	VTBL V31.B16, [V2.B16], V2.B16
	VTBL V31.B16, [V3.B16], V3.B16
	FSTPQ (F2, F3), 192(R6)
	WORD $0x4f81c042 // SQDMULH V1.S[0], V2.S4, V2.S4
	VADD V2.S4, V0.S4, V0.S4
	WORD $0x4fa1c063 // SQDMULH V1.S[1], V3.S4, V3.S4
	VADD V3.S4, V0.S4, V0.S4
	FMOVQ 224(R6), F2
	VTBL V31.B16, [V2.B16], V2.B16
	FMOVQ F2, 224(R6)
	WORD $0x4f81c842 // SQDMULH V1.S[2], V2.S4, V2.S4
	VADD V2.S4, V0.S4, V0.S4
	B lpcnewest

lpc10:
	FLDPQ 0(R6), (F2, F3)
	VTBL V31.B16, [V2.B16], V2.B16
	VTBL V31.B16, [V3.B16], V3.B16
	FSTPQ (F2, F3), 0(R6)
	FLDPQ 32(R6), (F2, F3)
	VTBL V31.B16, [V2.B16], V2.B16
	VTBL V31.B16, [V3.B16], V3.B16
	FSTPQ (F2, F3), 32(R6)
	FMOVQ (wA+16)(R26), F1
	FLDPQ 64(R6), (F2, F3)
	VTBL V31.B16, [V2.B16], V2.B16
	VTBL V31.B16, [V3.B16], V3.B16
	FSTPQ (F2, F3), 64(R6)
	FMOVQ (wA+16)(R26), F1
	FLDPQ 96(R6), (F2, F3)
	VTBL V31.B16, [V2.B16], V2.B16
	VTBL V31.B16, [V3.B16], V3.B16
	FSTPQ (F2, F3), 96(R6)
	WORD $0x4f81c842 // SQDMULH V1.S[2], V2.S4, V2.S4
	VADD V2.S4, V0.S4, V0.S4
	WORD $0x4fa1c863 // SQDMULH V1.S[3], V3.S4, V3.S4
	VADD V3.S4, V0.S4, V0.S4
	FMOVQ (wA+32)(R26), F1
	FLDPQ 128(R6), (F2, F3)
	VTBL V31.B16, [V2.B16], V2.B16
	VTBL V31.B16, [V3.B16], V3.B16
	FSTPQ (F2, F3), 128(R6)
	WORD $0x4f81c042 // SQDMULH V1.S[0], V2.S4, V2.S4
	VADD V2.S4, V0.S4, V0.S4
	WORD $0x4fa1c063 // SQDMULH V1.S[1], V3.S4, V3.S4
	VADD V3.S4, V0.S4, V0.S4
	FLDPQ 160(R6), (F2, F3)
	VTBL V31.B16, [V2.B16], V2.B16
	VTBL V31.B16, [V3.B16], V3.B16
	FSTPQ (F2, F3), 160(R6)
	WORD $0x4f81c842 // SQDMULH V1.S[2], V2.S4, V2.S4
	VADD V2.S4, V0.S4, V0.S4
	WORD $0x4fa1c863 // SQDMULH V1.S[3], V3.S4, V3.S4
	VADD V3.S4, V0.S4, V0.S4
	FMOVQ (wA+48)(R26), F1
	FLDPQ 192(R6), (F2, F3)
	VTBL V31.B16, [V2.B16], V2.B16
	VTBL V31.B16, [V3.B16], V3.B16
	FSTPQ (F2, F3), 192(R6)
	WORD $0x4f81c042 // SQDMULH V1.S[0], V2.S4, V2.S4
	VADD V2.S4, V0.S4, V0.S4
	WORD $0x4fa1c063 // SQDMULH V1.S[1], V3.S4, V3.S4
	VADD V3.S4, V0.S4, V0.S4
	FMOVQ 224(R6), F2
	VTBL V31.B16, [V2.B16], V2.B16
	FMOVQ F2, 224(R6)
	WORD $0x4f81c842 // SQDMULH V1.S[2], V2.S4, V2.S4
	VADD V2.S4, V0.S4, V0.S4

lpcnewest:
	FMOVQ 240(R6), F2
	WORD $0x4fa1c842 // SQDMULH V1.S[3], V2.S4, V2.S4
	VADD V2.S4, V0.S4, V0.S4
	VSHL $4, V0.S4, V10.S4

	CBNZ R10, warp2

	// The warped filter, see warpedWarpMax: V1 = t[j-1], V2 = s[j-1] or Diff
	VEOR  V1.B16, V1.B16, V1.B16
	VORR  V23.B16, V23.B16, V2.B16
	FMOVQ wARHalf(R26), F3
	ADD   $NSQStates_SAR2Q14, R0, R12
	ADD   $wAR, R26, R13
	MOVD  R11, R14

warp:
	FLDPQ   (R12), (F4, F5)
	VLD1.P  8(R13), [V6.S2]
	VTBL    V31.B16, [V4.B16], V4.B16
	VTBL    V31.B16, [V5.B16], V5.B16
	VSUB    V1.S4, V4.S4, V7.S4
	WORD $0x4ebeb4e7 // SQDMULH V30.S4, V7.S4, V7.S4
	VADD    V2.S4, V7.S4, V1.S4
	WORD $0x4f86c028 // SQDMULH V6.S[0], V1.S4, V8.S4
	VSUB    V1.S4, V5.S4, V7.S4
	WORD $0x4ebeb4e7 // SQDMULH V30.S4, V7.S4, V7.S4
	VADD    V4.S4, V7.S4, V9.S4
	VADD    V8.S4, V3.S4, V3.S4
	FSTPQ.P (F1, F9), 32(R12)
	WORD $0x4fa6c128 // SQDMULH V6.S[1], V9.S4, V8.S4
	VORR    V9.B16, V9.B16, V1.B16
	VORR    V5.B16, V5.B16, V2.B16
	VADD    V8.S4, V3.S4, V3.S4
	SUBS    $1, R14
	BNE     warp

shaped:
	// V11 = n_AR_Q14, V12 = n_LF_Q14
	FMOVQ   wTilt(R26), F4
	WORD $0x4ea4b704 // SQDMULH V4.S4, V24.S4, V4.S4
	VSHL    $1, V3.S4, V3.S4
	VADD    V4.S4, V3.S4, V3.S4
	VSHL    $2, V3.S4, V11.S4
	FMOVQ   wLFLo(R26), F4
	FMOVQ   wLFHi(R26), F5
	WORD $0x4ea4b6a4 // SQDMULH V4.S4, V21.S4, V4.S4
	WORD $0x4ea5b705 // SQDMULH V5.S4, V24.S4, V5.S4
	VADD    V5.S4, V4.S4, V4.S4
	VSHL    $2, V4.S4, V12.S4

	// V13 = LTP_pred_Q14, V14 = n_LTP_Q14
	MOVD    ZR, R14
	MOVD    ZR, R15
	CBZ     R8, noltp
	VLD1    (R8), [V4.S4]
	FMOVQ   wB(R26), F5
	WORD $0x4ea5b484 // SQDMULH V5.S4, V4.S4, V4.S4
	VADDV   V4.S4, V4
	MOVW    16(R8), R12
	MOVD    nsqCall_b0(R1), R13
	MUL     R13, R12
	ASR     $16, R12
	VMOV    V4.S[0], R13
	ADDW    R13, R12
	ADDW    $2, R12
	LSLW    $1, R12, R14
	ADD     $4, R8

noltp:
	CBZ  R9, noharm
	MOVW (R9), R12
	MOVW 8(R9), R13
	ADD  R13, R12
	SXTW R12, R13
	ASR  $63, R12, R16
	EOR  $0x7fffffff, R16
	CMP  R12, R13
	CSEL EQ, R13, R16, R12 // the saturated sum
	SXTW R12, R12
	MOVD nsqCall_harmLo(R1), R13
	MUL  R13, R12
	ASR  $16, R12
	MOVW 4(R9), R13
	MOVD nsqCall_harmHi(R1), R16
	MUL  R16, R13
	ASR  $16, R13
	ADDW R13, R12
	LSLW $2, R12
	SUBW R12, R14, R15
	ADD  $4, R9

noharm:
	VDUP R14, V13.S4
	VDUP R15, V14.S4

	// Seed = silk_RAND(Seed); V16 = -1 where it is negative
	FMOVQ cMul(R25), F0
	FMOVQ cAdd(R25), F1
	VMUL  V0.S4, V25.S4, V25.S4
	VADD  V1.S4, V25.S4, V25.S4
	VSSHR $31, V25.S4, V16.S4

	// V7 = r_Q10: x - silk_RSHIFT_ROUND(silk_SUB_SAT32(n_LTP + LPC_pred,
	// silk_ADD_SAT32(n_AR, n_LF)), 4), negated for negative seeds, limited
	MOVW.P 4(R7), R12
	VDUP   R12, V15.S4
	VSQADD V12.S4, V11.S4, V5.S4
	VADD   V10.S4, V14.S4, V6.S4
	VSQSUB V5.S4, V6.S4, V5.S4
	VSRSHR $4, V5.S4, V5.S4
	VSUB   V5.S4, V15.S4, V7.S4
	VEOR   V16.B16, V7.B16, V7.B16
	VSUB   V16.S4, V7.S4, V7.S4
	FMOVQ  cLo(R25), F0
	FMOVQ  cHi(R25), F1
	VSMAX  V0.S4, V7.S4, V7.S4
	VSMIN  V1.S4, V7.S4, V7.S4

	// V3 = q1_Q0
	FMOVQ nsqCall_offset(R1), F8
	VSUB  V8.S4, V7.S4, V9.S4
	VSSHR $10, V9.S4, V3.S4
	CBZ   R22, haveq
	FMOVQ nsqCall_rdo(R1), F0
	FMOVQ nsqCall_negRdo(R1), F4
	VSUB  V0.S4, V9.S4, V1.S4
	VSSHR $10, V1.S4, V1.S4
	VADD  V0.S4, V9.S4, V2.S4
	VSSHR $10, V2.S4, V2.S4
	VSSHR $31, V9.S4, V3.S4
	VCMGT V9.S4, V4.S4, V4.S4 // d < -rdo
	VBSL  V3.B16, V2.B16, V4.B16
	VCMGT V0.S4, V9.S4, V3.S4 // d > rdo
	VBSL  V4.B16, V1.B16, V3.B16

haveq:
	// V0 = q > 0, V1 = q < 0, V2 = q < -1
	VCMGT $0, V3.S4, V0.S4
	VSSHR $31, V3.S4, V1.S4
	VEOR  V4.B16, V4.B16, V4.B16
	VNOT  V4.B16, V4.B16
	VCMGT V3.S4, V4.S4, V2.S4

	// V9 = q1_Q10, V8 = q2_Q10
	FMOVQ cAdj(R25), F5
	VAND  V1.B16, V5.B16, V4.B16
	VNEG  V5.S4, V6.S4
	VAND  V0.B16, V6.B16, V6.B16
	VORR  V6.B16, V4.B16, V4.B16
	VSHL  $10, V3.S4, V9.S4
	VADD  V8.S4, V9.S4, V9.S4
	VADD  V4.S4, V9.S4, V9.S4
	VORR  V2.B16, V0.B16, V6.B16
	VBIC  V6.B16, V5.B16, V6.B16
	FMOVQ cStep(R25), F8
	VADD  V8.S4, V9.S4, V8.S4
	VSUB  V6.S4, V8.S4, V8.S4

	// V0 = rd1_Q10, V4 = rd2_Q10
	FMOVQ wLambda(R26), F17
	VEOR  V1.B16, V9.B16, V0.B16
	VSUB  V1.S4, V0.S4, V0.S4
	VSHL  $16, V0.S4, V0.S4
	VSSHR $16, V0.S4, V0.S4
	VMUL  V17.S4, V0.S4, V0.S4
	VSUB  V9.S4, V7.S4, V3.S4
	VSHL  $16, V3.S4, V3.S4
	VSSHR $16, V3.S4, V3.S4
	VMUL  V3.S4, V3.S4, V3.S4
	VADD  V3.S4, V0.S4, V0.S4
	VSSHR $10, V0.S4, V0.S4
	VEOR  V2.B16, V8.B16, V4.B16
	VSUB  V2.S4, V4.S4, V4.S4
	VSHL  $16, V4.S4, V4.S4
	VSSHR $16, V4.S4, V4.S4
	VMUL  V17.S4, V4.S4, V4.S4
	VSUB  V8.S4, V7.S4, V3.S4
	VSHL  $16, V3.S4, V3.S4
	VSSHR $16, V3.S4, V3.S4
	VMUL  V3.S4, V3.S4, V3.S4
	VADD  V3.S4, V4.S4, V4.S4
	VSSHR $10, V4.S4, V4.S4

	// The better candidate: V1 = Q_Q10, V3 = RD_Q10; the other: V2, V5
	VCMGT V0.S4, V4.S4, V5.S4
	VORR  V5.B16, V5.B16, V1.B16
	VORR  V5.B16, V5.B16, V2.B16
	VORR  V5.B16, V5.B16, V3.B16
	VBSL  V8.B16, V9.B16, V1.B16
	VBSL  V9.B16, V8.B16, V2.B16
	VBSL  V4.B16, V0.B16, V3.B16
	VBSL  V0.B16, V4.B16, V5.B16
	VADD  V22.S4, V3.S4, V3.S4
	VADD  V22.S4, V5.S4, V5.S4

	// R19 = the lane with the delayed sample, if it is the same for all
	// states. Then none can have another RandState.
	VUZP2 V29.S4, V28.S4, V0.S4
	VUZP2 V27.S4, V26.S4, V4.S4
	VSSHR $31, V0.S4, V6.S4
	VSSHR $31, V4.S4, V8.S4
	VXTN  V6.S4, V6.H4
	VXTN  V8.S4, V8.H4
	VMOV  V6.D[0], R12
	VMOV  V8.D[0], R13
	MOVD  $-1, R23
	ADD   $1, R12, R14
	CMP   $1, R14
	BHI   diverged
	ADD   $1, R13, R14
	CMP   $1, R14
	BHI   diverged
	AND   $1, R12
	AND   $2, R13
	ORR   R12, R13, R19

ranked:
	// Replace the state with the largest RD_Q10 if another's second
	// candidate is better. The first one counts if there are equals.
	VSMAXV V3.S4, V0
	VSMINV V5.S4, V4
	VMOV   V0.S[0], R12
	VMOV   V4.S[0], R13
	CMPW   R12, R13
	BGE    keep
	VDUP   V0.S[0], V0.S4
	VDUP   V4.S[0], V4.S4
	VCMEQ  V3.S4, V0.S4, V0.S4
	VCMEQ  V5.S4, V4.S4, V4.S4
	VXTN   V0.S4, V0.H4
	VXTN   V4.S4, V4.H4
	VMOV   V0.D[0], R12
	VMOV   V4.D[0], R13
	RBIT   R12, R12
	CLZ    R12, R12
	LSR    $4, R12
	RBIT   R13, R13
	CLZ    R13, R13
	LSR    $4, R13
	ADD    R13<<3, R26, R16
	ADD    R12<<3, R26, R17
	MOVD   wSrc(R16), R16
	MOVD   R16, wSrc(R17)
	VDUP   R12, V6.S4
	VDUP   R13, V8.S4
	VCMEQ  V20.S4, V6.S4, V6.S4 // the lanes to replace
	VORR   V6.B16, V6.B16, V9.B16
	VBSL   V20.B16, V8.B16, V9.B16 // where each lane comes from
	FMOVQ  cSplat(R25), F0
	FMOVQ  cBytes(R25), F4
	VMUL   V0.S4, V9.S4, V31.S4
	VADD   V4.S4, V31.S4, V31.S4
	VMUL   V0.S4, V8.S4, V8.S4
	VADD   V4.S4, V8.S4, V8.S4
	VTBL   V8.B16, [V2.B16], V2.B16
	VTBL   V8.B16, [V5.B16], V5.B16
	VORR   V6.B16, V6.B16, V0.B16
	VBSL   V1.B16, V2.B16, V0.B16
	VORR   V0.B16, V0.B16, V1.B16
	VBSL   V3.B16, V5.B16, V6.B16
	VORR   V6.B16, V6.B16, V3.B16
	VTBL   V31.B16, [V10.B16], V10.B16
	VTBL   V31.B16, [V11.B16], V11.B16
	VTBL   V31.B16, [V12.B16], V12.B16
	VTBL   V31.B16, [V16.B16], V16.B16
	VTBL   V31.B16, [V25.B16], V25.B16
	VTBL   V31.B16, [V19.B16], V19.B16
	// Permute the paths by the lanes in V9
	VZIP1 V9.S4, V9.S4, V8.S4
	VZIP2 V9.S4, V9.S4, V9.S4
	FMOVQ cSplat8(R25), F0
	FMOVQ cBytes8(R25), F4
	VMUL  V0.S4, V8.S4, V8.S4
	VMUL  V0.S4, V9.S4, V9.S4
	VADD  V4.S4, V8.S4, V8.S4
	VADD  V4.S4, V9.S4, V9.S4
	VTBL  V8.B16, [V28.B16, V29.B16], V0.B16
	VTBL  V9.B16, [V28.B16, V29.B16], V29.B16
	VORR  V0.B16, V0.B16, V28.B16
	VTBL  V8.B16, [V26.B16, V27.B16], V0.B16
	VTBL  V9.B16, [V26.B16, V27.B16], V27.B16
	VORR  V0.B16, V0.B16, V26.B16
	B replaced

keep:
	FMOVQ cSame(R25), F31

replaced:
	VORR V3.B16, V3.B16, V22.B16

	// Everything else follows from Q_Q10: V0 = LPC_exc_Q14, V4 = xq_Q14
	VSHL   $4, V1.S4, V0.S4
	VEOR   V16.B16, V0.B16, V0.B16
	VSUB   V16.S4, V0.S4, V0.S4
	VADD   V13.S4, V0.S4, V0.S4
	VADD   V10.S4, V0.S4, V4.S4
	VSHL   $4, V15.S4, V15.S4
	VSUB   V15.S4, V4.S4, V23.S4
	VSUB   V11.S4, V23.S4, V24.S4
	VSQSUB V12.S4, V24.S4, V21.S4
	VSRSHR $10, V1.S4, V5.S4
	VADD   V5.S4, V25.S4, V25.S4

	// The delayed outputs of the winner
	TBZ   $63, R23, winner

output:
	CMP   R24, R2
	BLT   store
	ADD   R5, R0, R12
	ADD   R19<<2, R12
	MOVD  nsqCall_pulses(R1), R13
	MOVD  nsqCall_pulsesBase(R1), R14
	ADD   R2, R14
	ADD   R14<<1, R13
	MOVW  NSQStates_Pulse(R12), R15
	MOVH  R15, (R13)
	MOVW  NSQStates_XQQ14(R12), R15
	MOVW  nsqCall_gain(R1), R16
	MOVW  nsqCall_prevGain(R1), R17
	CMP   R20, R2
	CSEL  LT, R17, R16, R16
	MUL   R16, R15
	ASR   $16, R15
	SXTW  R15, R15
	ADD   $128, R15
	ASR   $8, R15
	MOVD  $32767, R16
	CMP   R16, R15
	CSEL  GT, R16, R15, R15
	MOVD  $-32768, R16
	CMP   R16, R15
	CSEL  LT, R16, R15, R15
	MOVD  nsqCall_xq(R1), R13
	MOVD  nsqCall_xqBase(R1), R14
	ADD   R2, R14
	ADD   R14<<1, R13
	MOVH  R15, (R13)
	MOVW  NSQStates_ShapeQ14(R12), R15
	MOVD  nsqCall_shp(R1), R13
	MOVD  nsqCall_shpBase(R1), R14
	ADD   R2, R14
	ADD   R14<<2, R13
	MOVW  R15, (R13)
	MOVW  NSQStates_PredQ15(R12), R15
	MOVD  nsqCall_pred(R1), R13
	MOVD  nsqCall_predBase(R1), R14
	ADD   R2, R14
	ADD   R14<<2, R13
	MOVW  R15, (R13)

store:
	ADD   R4, R0, R12
	VSHL  $1, V0.S4, V0.S4
	FMOVQ F25, NSQStates_RandState(R12)
	FMOVQ F5, NSQStates_Pulse(R12)
	FMOVQ F4, NSQStates_XQQ14(R12)
	FMOVQ F0, NSQStates_PredQ15(R12)
	FMOVQ F21, NSQStates_ShapeQ14(R12)
	FMOVQ F4, 256(R6)
	ADD   $16, R6

	FMOVQ (nsqCall_ownLow+0)(R1), F0
	FMOVQ (nsqCall_ownLow+16)(R1), F1
	FMOVQ (nsqCall_ownHigh+0)(R1), F2
	FMOVQ (nsqCall_ownHigh+16)(R1), F3
	VSHL  $1, V28.D2, V28.D2
	VSHL  $1, V29.D2, V29.D2
	VSHL  $1, V26.D2, V26.D2
	VSHL  $1, V27.D2, V27.D2
	VORR  V0.B16, V28.B16, V28.B16
	VORR  V1.B16, V29.B16, V29.B16
	VORR  V2.B16, V26.B16, V26.B16
	VORR  V3.B16, V27.B16, V27.B16
	ADD   $1, R2
	CMP   R3, R2
	BLT   sample

	// Store the states
	FMOVQ F22, NSQStates_RDQ10(R0)
	FMOVQ F23, NSQStates_DiffQ14(R0)
	FMOVQ F24, NSQStates_LFARQ14(R0)
	FMOVQ F25, NSQStates_Seed(R0)
	FMOVQ F19, NSQStates_SeedInit(R0)
	SUB   $64, R20, R12
	VDUP  R12, V0.D2
	VUSHL V0.D2, V28.D2, V28.D2
	VUSHL V0.D2, V29.D2, V29.D2
	VUSHL V0.D2, V26.D2, V26.D2
	VUSHL V0.D2, V27.D2, V27.D2
	FMOVQ F28, (NSQStates_Path+0)(R0)
	FMOVQ F29, (NSQStates_Path+16)(R0)
	FMOVQ F26, (NSQStates_Path+32)(R0)
	FMOVQ F27, (NSQStates_Path+48)(R0)
	LSR   $4, R4
	MOVD  R4, nsqCall_index(R1)

	ADD  $NSQStates_SAR2Q14, R0, R12
	CBNZ R10, lastbuf

lastar:
	FLDPQ   (R12), (F0, F1)
	VTBL    V31.B16, [V0.B16], V0.B16
	VTBL    V31.B16, [V1.B16], V1.B16
	FSTPQ.P (F0, F1), 32(R12)
	SUBS    $1, R11
	BNE     lastar

lastrows:
	MOVD $15, R14

lastlpc:
	FMOVQ   (R6), F0
	VTBL    V31.B16, [V0.B16], V0.B16
	FMOVQ.P F0, 16(R6)
	SUBS    $1, R14
	BNE     lastlpc
	MOVD    R2, done+16(FP)
	RET

diverged:
	// V17 = the lane of each state's delayed sample; states whose RandState
	// is not the winner's (R23) get a penalty.
	VUSHR $31, V0.S4, V0.S4
	VUSHR $31, V4.S4, V4.S4
	VSHL  $1, V4.S4, V4.S4
	VORR  V4.B16, V0.B16, V17.B16
	FMOVQ cSplat(R25), F0
	FMOVQ cBytes(R25), F4
	VMUL  V0.S4, V17.S4, V6.S4
	VADD  V4.S4, V6.S4, V6.S4
	ADD   R5, R0, R12
	FMOVQ NSQStates_RandState(R12), F8
	VTBL  V6.B16, [V8.B16], V8.B16
	VSMINV V3.S4, V4
	VDUP  V4.S[0], V4.S4
	VCMEQ V3.S4, V4.S4, V4.S4
	VXTN  V4.S4, V4.H4
	VMOV  V4.D[0], R23
	RBIT  R23, R23
	CLZ   R23, R23
	LSR   $4, R23
	FMOVQ F8, wLanes(R26)
	ADD   R23<<2, R26, R12
	MOVW  wLanes(R12), R12
	VDUP  R12, V4.S4
	VCMEQ V8.S4, V4.S4, V4.S4
	FMOVQ cPenalty(R25), F0
	VBIC  V4.B16, V0.B16, V0.B16
	VADD  V0.S4, V3.S4, V3.S4
	VADD  V0.S4, V5.S4, V5.S4
	B     ranked

winner:
	VTBL  V31.B16, [V17.B16], V17.B16
	FMOVQ F17, wLanes(R26)
	ADD   R23<<2, R26, R12
	MOVWU wLanes(R12), R19
	B     output

warp2:
	// The same for two states: R7 and R12 are s[j-1] or Diff, R8 and R15
	// t[j-1], R19 and R23 the sums. Words in 64-bit registers, whose upper
	// halves do not matter.
	STP   (R2, R3), (wSave+0)(R26)
	STP   (R4, R5), (wSave+16)(R26)
	STP   (R7, R8), (wSave+32)(R26)
	STP   (R9, R20), (wSave+48)(R26)
	STP   (R21, R22), (wSave+64)(R26)
	MOVD  (wSrc+0)(R26), R2
	MOVD  (wSrc+8)(R26), R3
	MOVD  wDst(R26), R4
	MOVD  wWarp(R26), R5
	ADD   $(2*wBuf+192), R26, R13
	ADD   R26, R13
	SUB   R4, R13
	MOVD  R13, wDst(R26)
	MOVD  R4, (wSrc+0)(R26)
	ADD   $96, R4, R13
	MOVD  R13, (wSrc+8)(R26)
	ADD   $wAR, R26, R13
	MOVD  R11, R14
	MOVD  R11, R19 // half the order
	MOVD  R11, R23
	VMOV  V23.D[0], R7
	LSR   $32, R7, R12
	MOVD  ZR, R8
	MOVD  ZR, R15

pair:
	LDPW.P 8(R13), (R20, R21)
	LDPW.P 8(R2), (R9, R10)
	SUBW   R8, R9, R22
	LSL    $16, R7
	SMADDL R5, R7, R22, R8
	ASR    $16, R8
	SMULL  R20, R8, R22
	ASR    $31, R22
	ADDW   R22, R19
	SUBW   R8, R10, R22
	LSL    $16, R9
	SMADDL R5, R9, R22, R7
	ASR    $16, R7
	SMULL  R21, R7, R22
	ASR    $31, R22
	ADDW   R22, R19
	STPW   (R8, R7), 0(R4)
	MOVD   R7, R8
	MOVD   R10, R7
	LDPW.P 8(R3), (R16, R17)
	SUBW   R15, R16, R22
	LSL    $16, R12
	SMADDL R5, R12, R22, R15
	ASR    $16, R15
	SMULL  R20, R15, R22
	ASR    $31, R22
	ADDW   R22, R23
	SUBW   R15, R17, R22
	LSL    $16, R16
	SMADDL R5, R16, R22, R12
	ASR    $16, R12
	SMULL  R21, R12, R22
	ASR    $31, R22
	ADDW   R22, R23
	STPW   (R15, R12), 96(R4)
	MOVD   R12, R15
	MOVD   R17, R12
	ADD    $8, R4
	SUBS   $1, R14
	BNE    pair

	MOVWU R19, R19
	ORR   R23<<32, R19
	VDUP  R19, V3.D2
	MOVD  $1, R10
	LDP   (wSave+0)(R26), (R2, R3)
	LDP   (wSave+16)(R26), (R4, R5)
	LDP   (wSave+32)(R26), (R7, R8)
	LDP   (wSave+48)(R26), (R9, R20)
	LDP   (wSave+64)(R26), (R21, R22)
	B     shaped

lastbuf:
	MOVD (wSrc+0)(R26), R13
	MOVD (wSrc+8)(R26), R14
	LSL  $1, R11, R17

lastpair:
	MOVWU.P 4(R13), R15
	MOVWU.P 4(R14), R16
	ORR     R16<<32, R15
	VDUP    R15, V0.D2
	FMOVQ.P F0, 16(R12)
	SUBS    $1, R17
	BNE     lastpair
	B       lastrows
