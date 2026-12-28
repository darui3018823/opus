//go:build arm64 && go1.27 && !purego

#include "go_asm.h"
#include "textflag.h"

// The Go assembler lacks these two.

// SQDMULH sets Vd to (2*Vn*Vm)>>32 in lanes of 32 bits, that is
// silk_SMULWB(Vn, a) where Vm is a<<15.
#define SQDMULH(m, n, d) WORD $(0x4ea0b400 | m<<16 | n<<5 | d)

// SQRSHRN8 sets Hd to silk_SAT16(silk_RSHIFT_ROUND(Sn, 8)).
#define SQRSHRN8(n, d) WORD $(0x5f189c00 | n<<5 | d)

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
#define cLane 192 // for each lane, the VTBL index that copies it to all
#define cLane8 256 // the same for lanes of 64 bits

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
DATA nsqnConst<>+192(SB)/8, $0x0302010003020100
DATA nsqnConst<>+200(SB)/8, $0x0302010003020100
DATA nsqnConst<>+208(SB)/8, $0x0706050407060504
DATA nsqnConst<>+216(SB)/8, $0x0706050407060504
DATA nsqnConst<>+224(SB)/8, $0x0b0a09080b0a0908
DATA nsqnConst<>+232(SB)/8, $0x0b0a09080b0a0908
DATA nsqnConst<>+240(SB)/8, $0x0f0e0d0c0f0e0d0c
DATA nsqnConst<>+248(SB)/8, $0x0f0e0d0c0f0e0d0c
DATA nsqnConst<>+256(SB)/8, $0x0706050403020100
DATA nsqnConst<>+264(SB)/8, $0x0706050403020100
DATA nsqnConst<>+272(SB)/8, $0x0f0e0d0c0b0a0908
DATA nsqnConst<>+280(SB)/8, $0x0f0e0d0c0b0a0908
DATA nsqnConst<>+288(SB)/8, $0x1716151413121110
DATA nsqnConst<>+296(SB)/8, $0x1716151413121110
DATA nsqnConst<>+304(SB)/8, $0x1f1e1d1c1b1a1918
DATA nsqnConst<>+312(SB)/8, $0x1f1e1d1c1b1a1918
GLOBL nsqnConst<>(SB), RODATA|NOPTR, $320

// The kernel's working copies, from the first multiple of 16 bytes in
// NSQDelDec.work on. Coefficients are kept times 2^15 for SQDMULH.
#define wAR 0        // shaping coefficients, one word each, at the end of quads
#define wA 96        // 16 prediction coefficients, oldest sample first
#define wLPCHalf 160
#define wOrder 176   // order>>1<<1, the rounding term of the filter's sum
#define wTilt 192
#define wLFLo 208
#define wLFHi 224
#define wB 240       // LTP coefficients 4 to 1
#define wLambda 256  // int16(Lambda_Q10)
#define wReal 272    // 16 bits set for each lane with a state of its own
#define wSrc 288     // where each state finds the prepared filter rows
#define wPad 328     // size of the padding before the coefficients: two words or 0
#define wQuads 336   // groups of four rows but the last
#define wWarp 344    // warping_Q16
#define wOut 352     // the four outputs of sample 0
#define wNewest 384  // scratch for V18 to V20 and V31
#define wLast 448    // the last two shaping coefficients again
#define wT 464       // four times: 16 bytes that end in s[-1] = 0, 24 rows of t
#define wP 912       // two times four times 24 prepared rows of 64 bits
#define wH 2448      // four times LPCRows words of SLPC_Q14

#define tStride 112
#define pStride 192
#define pBanks 768
#define hStride 544

// PREPARE makes the rows p of the next sample from four rows t (T) and the
// rows before them (V2):
//
//	p[j] = t[j-1]<<16 + t[j]*warping_Q16
#define PREPARE(T, base, offset) \
	VSSHLL2 $16, V2.S4, V8.D2   \
	VSSHLL  $16, V2.S2, V2.D2   \
	VSMLAL2 V30.S4, T.S4, V8.D2 \
	VSMLAL  V30.S2, T.S2, V2.D2 \
	FSTPQ   (F2, F8), offset(base)

// ROWS adds the products of four rows of a state in VT with the coefficients
// in V0 to sum, prepares the next sample's rows and stores these. VB has the
// four rows before, and gets VT. The rows do not go through memory, as a
// vector cannot be loaded from words just stored without a delay.
#define ROWS(t, FT, VT, VB, offset, sum, pOffset) \
	SQDMULH(0, t, 1)                  \
	VEXT  $12, VT.B16, VB.B16, V2.B16 \
	VADD  V1.S4, sum.S4, sum.S4       \
	VORR  VT.B16, VT.B16, VB.B16      \
	FMOVQ FT, offset(R21)             \
	PREPARE(VT, R6, pOffset)

// LASTROWS is ROWS for the last four. V0 has the coefficients of the first two
// only: LASTPAIR sees to the products of the last two.
#define LASTROWS(t, FT, VT, VB, offset, sum, pOffset) \
	SQDMULH(0, t, 1)                  \
	VEXT  $12, VT.B16, VB.B16, V2.B16 \
	VADD  V1.S4, sum.S4, sum.S4       \
	FMOVQ FT, offset(R21)             \
	PREPARE(VT, R6, pOffset)

// PAIR computes two rows of a state's warped filter, R16 and t, from t, the
// one before.
#define PAIR(rows, t) \
	LDP.P  16(rows), (R16, R17)  \
	SMSUBL R20, R16, t, R16   \
	ASR    $16, R16           \
	SMSUBL R20, R17, R16, R17 \
	ASR    $16, R17, t

// FIRSTPAIR does the same from t = Diff_Q14.
#define FIRSTPAIR(rows, t) \
	LDP.P  16(rows), (R16, R17)  \
	ADD    R16->16, t, R16    \
	SMSUBL R20, R17, R16, R17 \
	ASR    $16, R17, t

// PACK puts the last two results of PAIR into the low half of a vector.
#define PACK(t, F) \
	BFI   $32, t, $32, R16 \
	FMOVD R16, F

// LASTPAIR puts the last two results of PAIR into the high half of VT and
// their products with the coefficients in V0 into d. They are what the
// sample waits for.
#define LASTPAIR(t, VT, d, F, V) \
	PACK(t, F)               \
	VZIP1 V.D2, VT.D2, VT.D2 \
	SQDMULH(0, d, d)

// NEXTPAIR is the same without the products.
#define NEXTPAIR(rows, t, VT) \
	PAIR(rows, t)            \
	PACK(t, F2)              \
	VZIP1 V2.D2, VT.D2, VT.D2

// PREDICT sums the short-term prediction of a state into d. V12 to V15 are
// the coefficients, newest the last four samples, for which H has space.
#define PREDICT16(H, newest, d, F, V) \
	FLDPQ -48(H), (F0, F1)      \
	FMOVQ -16(H), F2            \
	SQDMULH(12, 0, 0)           \
	SQDMULH(13, 1, 1)           \
	SQDMULH(14, 2, 2)           \
	SQDMULH(15, newest, d)      \
	VADD  V0.S4, V1.S4, V1.S4   \
	VADD  V2.S4, V.S4, V.S4     \
	VADD  V1.S4, V.S4, V.S4
#define PREDICT10(H, newest, d, F, V) \
	FLDPQ -32(H), (F1, F2)      \
	SQDMULH(13, 1, 1)           \
	SQDMULH(14, 2, 2)           \
	SQDMULH(15, newest, d)      \
	VADD  V1.S4, V2.S4, V2.S4   \
	VADD  V2.S4, V.S4, V.S4

// PUSH appends lane k of V4 to a state's newest samples and stores them.
#define PUSH(H, F, V, k) \
	VEXT    $4, V.B16, V.B16, V.B16 \
	VMOV    V4.S[k], V.S[3]         \
	FMOVQ.W F, 4(H)

// TRANSPOSE exchanges rows and columns, with V8 to V11 as scratch.
#define TRANSPOSE(a, b, c, d) \
	VZIP1 b.S4, a.S4, V8.S4   \
	VZIP2 b.S4, a.S4, V9.S4   \
	VZIP1 d.S4, c.S4, V10.S4  \
	VZIP2 d.S4, c.S4, V11.S4  \
	VZIP1 V10.D2, V8.D2, a.D2 \
	VZIP2 V10.D2, V8.D2, b.D2 \
	VZIP1 V11.D2, V9.D2, c.D2 \
	VZIP2 V11.D2, V9.D2, d.D2

// func nsqDelDecNEON(d *NSQDelDec, c *nsqCall) (done int)
//
// Runs the samples of silk_noise_shape_quantizer_del_dec, one state per lane.
// All arithmetic wraps or saturates in 32 bits as in the C code, but for the
// warped filter, see warpedWarpMax. For it, the kernel starts only if the
// filter states and Diff_Q14 are in the range of 27-bit integers and stops
// after a sample whose Diff_Q14 is not.
//
// Every row of that filter needs the one before, so its chain bounds the
// speed. In the form of warpedWarpMax a row takes two integer instructions
// and three cycles. What does not wait for the row before runs in vectors
// across the rows of a state: the sum with the shaping coefficients and the
// rows p of the next sample. The samples for the short-term prediction are
// also kept state by state.
//
// R0 is d, R1 is c, R26 the working copies, R25 the constants (scratch during
// the filter), R2 the sample, R4 and R5 the byte offsets in the rings of the
// newest and the delayed sample, R6 the bank that gets the prepared rows, R10
// the number of states. R3, R19, R23 and R24 point to the last four words of
// each state's samples, which are also in V18, V19, V20 and V31.
//
// Between samples, V21 is the newest sLTP_shp_Q14, V22 RD_Q10, V23 Diff_Q14,
// V24 LF_AR_Q14, V25 the seeds, V26 to V29 the paths, shifted so that the bit
// of the delayed sample is on top, and V30 the warping.
TEXT ·nsqDelDecNEON(SB), NOSPLIT, $0-24
	MOVD d+0(FP), R0
	MOVD c+8(FP), R1
	ADD  $(NSQDelDec_work+15), R0, R26
	AND  $~15, R26
	MOVD $nsqnConst<>(SB), R25
	MOVD nsqCall_states(R1), R10

	// Coefficients, and zeros where there are none
	VEOR  V0.B16, V0.B16, V0.B16
	FSTPQ (F0, F0), wAR(R26)
	FSTPQ (F0, F0), wA(R26)
	FSTPQ (F0, F0), (wA+32)(R26)
	MOVD  nsqCall_order(R1), R11
	AND   $2, R11, R12
	LSL   $2, R12, R13
	MOVD  R13, wPad(R26)
	ADD   R12, R11, R14
	LSR   $2, R14
	SUB   $1, R14
	MOVD  R14, wQuads(R26)
	MOVD  nsqCall_ar(R1), R14
	ADD   $wAR, R26, R13
	ADD   R12<<2, R13
	MOVD  R11, R12

fillar:
	MOVH.P 2(R14), R15
	LSLW   $15, R15
	MOVW.P R15, 4(R13)
	SUBS   $1, R12
	BNE    fillar
	FMOVD  -8(R13), F0
	FMOVD  F0, wLast(R26)

	MOVD nsqCall_lpcOrder(R1), R14
	MOVD R14, R21
	MOVD nsqCall_aq12(R1), R12
	ADD  $(wA+60), R26, R13

filllpc:
	MOVH.P 2(R12), R15
	LSLW   $15, R15
	MOVW.P R15, -4(R13)
	SUBS   $1, R14
	BNE    filllpc

	LSR   $1, R21, R12
	VDUP  R12, V0.S4
	FMOVQ F0, wLPCHalf(R26)
	VDUP  R11, V0.S4
	FMOVQ F0, wOrder(R26)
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
	VDUP  R12, V30.S4
	LSL   $4, R10, R12
	MOVD  $64, R13
	SUB   R12, R13, R12
	MOVD  $-1, R13
	LSR   R12, R13, R12
	MOVD  R12, wReal(R26)

	// Where the outputs of sample 0 go or would go
	MOVD nsqCall_pulses(R1), R12
	MOVD nsqCall_pulsesBase(R1), R13
	ADD  R13<<1, R12
	MOVD nsqCall_xq(R1), R13
	MOVD nsqCall_xqBase(R1), R14
	ADD  R14<<1, R13
	STP  (R12, R13), wOut(R26)
	MOVD nsqCall_shp(R1), R12
	MOVD nsqCall_shpBase(R1), R13
	ADD  R13<<2, R12
	MOVD nsqCall_pred(R1), R13
	MOVD nsqCall_predBase(R1), R14
	ADD  R14<<2, R13
	STP  (R12, R13), (wOut+16)(R26)

	MOVD nsqCall_delay(R1), R20
	MOVD nsqCall_index(R1), R4
	ADD  R20, R4, R5
	SUB  $40, R5, R12
	CMP  $40, R5
	CSEL GE, R12, R5, R5
	LSL  $4, R4
	LSL  $4, R5

	// V7 is the VTBL index for the lanes; those without a state become copies.
	FMOVQ nsqCall_own(R1), F20
	FMOVQ cSplat(R25), F0
	FMOVQ cBytes(R25), F1
	VMUL  V0.S4, V20.S4, V7.S4
	VADD  V1.S4, V7.S4, V7.S4

	// Prepare the rows of the filter. V13 collects the magnitudes of the
	// states, V12 has the four last rows of the state before.
	FMOVQ   NSQStates_DiffQ14(R0), F23
	VTBL    V7.B16, [V23.B16], V23.B16
	VSSHR   $31, V23.S4, V13.S4
	VEOR    V23.B16, V13.B16, V13.B16
	MOVD    wPad(R26), R14
	ADD     $NSQStates_SAR2Q14, R0, R12
	SUB     R14<<2, R12
	ADD     $wP, R26, R13
	MOVD    wQuads(R26), R15
	VEOR    V14.B16, V14.B16, V14.B16
	VEOR    V15.B16, V15.B16, V15.B16
	VEOR    V16.B16, V16.B16, V16.B16
	VEOR    V17.B16, V17.B16, V17.B16
	FLDPQ.P 32(R12), (F0, F1)
	FLDPQ.P 32(R12), (F4, F5)
	CBZ     R14, initrows
	VEOR    V0.B16, V0.B16, V0.B16
	VEOR    V1.B16, V1.B16, V1.B16

initrows:
	VTBL V7.B16, [V0.B16], V0.B16
	VTBL V7.B16, [V1.B16], V1.B16
	VTBL V7.B16, [V4.B16], V4.B16
	VTBL V7.B16, [V5.B16], V5.B16
	VSSHR $31, V0.S4, V6.S4
	VEOR V0.B16, V6.B16, V6.B16
	VORR V6.B16, V13.B16, V13.B16
	VSSHR $31, V1.S4, V6.S4
	VEOR V1.B16, V6.B16, V6.B16
	VORR V6.B16, V13.B16, V13.B16
	VSSHR $31, V4.S4, V6.S4
	VEOR V4.B16, V6.B16, V6.B16
	VORR V6.B16, V13.B16, V13.B16
	VSSHR $31, V5.S4, V6.S4
	VEOR V5.B16, V6.B16, V6.B16
	VORR V6.B16, V13.B16, V13.B16
	TRANSPOSE(V0, V1, V4, V5)
	VEXT $12, V0.B16, V14.B16, V2.B16
	VORR V0.B16, V0.B16, V14.B16
	PREPARE(V0, R13, (0*pStride))
	VEXT $12, V1.B16, V15.B16, V2.B16
	VORR V1.B16, V1.B16, V15.B16
	PREPARE(V1, R13, (1*pStride))
	VEXT $12, V4.B16, V16.B16, V2.B16
	VORR V4.B16, V4.B16, V16.B16
	PREPARE(V4, R13, (2*pStride))
	VEXT $12, V5.B16, V17.B16, V2.B16
	VORR V5.B16, V5.B16, V17.B16
	PREPARE(V5, R13, (3*pStride))
	ADD     $32, R13
	CBZ     R15, initedrows
	SUB     $1, R15
	FLDPQ.P 32(R12), (F0, F1)
	FLDPQ.P 32(R12), (F4, F5)
	B       initrows

initedrows:
	VUSHR  $26, V13.S4, V13.S4
	VUMAXV V13.S4, V13
	VMOV   V13.S[0], R12
	CBNZ   R12, none

	ADD  $wP, R26, R6
	ADD  R14<<1, R6, R12
	ADD  $pStride, R12, R13
	STP  (R12, R13), wSrc(R26)
	ADD  $pStride, R13, R12
	ADD  $pStride, R12, R13
	STP  (R12, R13), (wSrc+16)(R26)
	ADD  $pBanks, R6
	VEOR V0.B16, V0.B16, V0.B16
	ADD  $wT, R26, R12
	MOVD $14, R13

zerorows:
	FSTPQ.P (F0, F0), 32(R12)
	SUBS    $1, R13
	BNE     zerorows

	// The states
	ADD   R4, R0, R12
	FMOVQ NSQStates_ShapeQ14(R12), F21
	FMOVQ NSQStates_RDQ10(R0), F22
	FMOVQ NSQStates_LFARQ14(R0), F24
	FMOVQ NSQStates_Seed(R0), F25
	FMOVQ NSQStates_SeedInit(R0), F0
	VTBL  V7.B16, [V21.B16], V21.B16
	VTBL  V7.B16, [V22.B16], V22.B16
	VTBL  V7.B16, [V24.B16], V24.B16
	VTBL  V7.B16, [V25.B16], V25.B16
	VTBL  V7.B16, [V0.B16], V0.B16
	FMOVQ F0, NSQStates_SeedInit(R0)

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

	// The samples of the short-term prediction
	ADD  $NSQDelDec_SLPCQ14, R0, R12
	ADD  $wH, R26, R3
	MOVD $4, R13

initlpc:
	FLDPQ.P 32(R12), (F0, F1)
	FLDPQ.P 32(R12), (F4, F5)
	VTBL    V7.B16, [V0.B16], V0.B16
	VTBL    V7.B16, [V1.B16], V1.B16
	VTBL    V7.B16, [V4.B16], V4.B16
	VTBL    V7.B16, [V5.B16], V5.B16
	TRANSPOSE(V0, V1, V4, V5)
	FMOVQ   F0, 0(R3)
	FMOVQ   F1, hStride(R3)
	FMOVQ   F4, (2*hStride)(R3)
	FMOVQ   F5, (3*hStride)(R3)
	ADD     $16, R3
	SUBS    $1, R13
	BNE     initlpc
	SUB     $16, R3
	ADD     $hStride, R3, R19
	ADD     $hStride, R19, R23
	ADD     $hStride, R23, R24
	VORR    V0.B16, V0.B16, V18.B16
	VORR    V1.B16, V1.B16, V19.B16
	VORR    V4.B16, V4.B16, V20.B16
	VORR    V5.B16, V5.B16, V31.B16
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
	FLDPQ wA(R26), (F12, F13)
	FLDPQ (wA+32)(R26), (F14, F15)
	MOVD  nsqCall_lpcOrder(R1), R12
	CMP   $12, R12
	BLE   lpc10
	PREDICT16(R3, 18, 4, F4, V4)
	PREDICT16(R19, 19, 5, F5, V5)
	CMP   $2, R10
	BEQ   lpc2
	PREDICT16(R23, 20, 6, F6, V6)
	PREDICT16(R24, 31, 7, F7, V7)
	B     lpc4

lpc10:
	PREDICT10(R3, 18, 4, F4, V4)
	PREDICT10(R19, 19, 5, F5, V5)
	CMP   $2, R10
	BEQ   lpc2
	PREDICT10(R23, 20, 6, F6, V6)
	PREDICT10(R24, 31, 7, F7, V7)

lpc4:
	VADDP V5.S4, V4.S4, V4.S4
	VADDP V7.S4, V6.S4, V6.S4
	FMOVQ wLPCHalf(R26), F0
	VADDP V6.S4, V4.S4, V4.S4
	VADD  V0.S4, V4.S4, V4.S4
	VSHL  $4, V4.S4, V10.S4

	// The warped filter of four states
	VMOV V23.D[0], R12
	VMOV V23.D[1], R14
	LSR  $32, R12, R13
	LSR  $32, R14, R15
	MOVD (wSrc+0)(R26), R7
	MOVD (wSrc+8)(R26), R8
	MOVD (wSrc+16)(R26), R9
	MOVD (wSrc+24)(R26), R11
	MOVD wPad(R26), R25
	MOVD wWarp(R26), R20
	ADD  $(wT+16), R26, R21
	ADD  $wAR, R26, R22
	VEOR V4.B16, V4.B16, V4.B16
	VEOR V5.B16, V5.B16, V5.B16
	VEOR V6.B16, V6.B16, V6.B16
	VEOR V7.B16, V7.B16, V7.B16
	VEOR V9.B16, V9.B16, V9.B16
	VEOR V11.B16, V11.B16, V11.B16
	VEOR V12.B16, V12.B16, V12.B16
	VEOR V16.B16, V16.B16, V16.B16
	FIRSTPAIR(R7, R12)
	PACK(R12, F13)
	FIRSTPAIR(R8, R13)
	PACK(R13, F14)
	FIRSTPAIR(R9, R14)
	PACK(R14, F15)
	FIRSTPAIR(R11, R15)
	PACK(R15, F17)
	CBZ  R25, unpadded4
	VEXT $8, V13.B16, V4.B16, V13.B16
	VEXT $8, V14.B16, V5.B16, V14.B16
	VEXT $8, V15.B16, V6.B16, V15.B16
	VEXT $8, V17.B16, V7.B16, V17.B16
	MOVD wQuads(R26), R25
	B    rows4

unpadded4:
	NEXTPAIR(R7, R12, V13)
	NEXTPAIR(R8, R13, V14)
	NEXTPAIR(R9, R14, V15)
	NEXTPAIR(R11, R15, V17)
	MOVD wQuads(R26), R25

rows4:
	FMOVQ.P 16(R22), F0
	ROWS(13, F13, V13, V4, 0, V9, 0)
	ROWS(14, F14, V14, V5, tStride, V11, pStride)
	ROWS(15, F15, V15, V6, (2*tStride), V12, (2*pStride))
	ROWS(17, F17, V17, V7, (3*tStride), V16, (3*pStride))
	ADD  $16, R21
	ADD  $32, R6
	PAIR(R7, R12)
	PACK(R12, F13)
	PAIR(R8, R13)
	PACK(R13, F14)
	PAIR(R9, R14)
	PACK(R14, F15)
	PAIR(R11, R15)
	PACK(R15, F17)
	SUBS $1, R25
	BEQ  last4
	NEXTPAIR(R7, R12, V13)
	NEXTPAIR(R8, R13, V14)
	NEXTPAIR(R9, R14, V15)
	NEXTPAIR(R11, R15, V17)
	B    rows4

last4:
	FMOVD 8(R22), F0
	PAIR(R7, R12)
	LASTPAIR(R12, V13, 1, F1, V1)
	PAIR(R8, R13)
	LASTPAIR(R13, V14, 2, F2, V2)
	PAIR(R9, R14)
	LASTPAIR(R14, V15, 3, F3, V3)
	PAIR(R11, R15)
	LASTPAIR(R15, V17, 8, F8, V8)
	VADDP V2.S4, V1.S4, V1.S4
	VADDP V8.S4, V3.S4, V3.S4
	VADDP V3.S4, V1.S4, V3.S4
	FMOVD (R22), F0
	LASTROWS(13, F13, V13, V4, 0, V9, 0)
	LASTROWS(14, F14, V14, V5, tStride, V11, pStride)
	LASTROWS(15, F15, V15, V6, (2*tStride), V12, (2*pStride))
	LASTROWS(17, F17, V17, V7, (3*tStride), V16, (3*pStride))
	VADDP V11.S4, V9.S4, V9.S4
	VADDP V16.S4, V12.S4, V12.S4
	VADDP V12.S4, V9.S4, V9.S4
	VADD  V9.S4, V3.S4, V3.S4
	B     shaped

lpc2:
	VADDP V5.S4, V4.S4, V4.S4
	FMOVQ wLPCHalf(R26), F0
	VADDP V4.S4, V4.S4, V4.S4
	VADD  V0.S4, V4.S4, V4.S4
	VSHL  $4, V4.S4, V10.S4

	// The same for two states
	VMOV V23.D[0], R12
	LSR  $32, R12, R13
	MOVD (wSrc+0)(R26), R7
	MOVD (wSrc+8)(R26), R8
	MOVD wPad(R26), R25
	MOVD wWarp(R26), R20
	ADD  $(wT+16), R26, R21
	ADD  $wAR, R26, R22
	VEOR V4.B16, V4.B16, V4.B16
	VEOR V5.B16, V5.B16, V5.B16
	VEOR V9.B16, V9.B16, V9.B16
	VEOR V11.B16, V11.B16, V11.B16
	FIRSTPAIR(R7, R12)
	PACK(R12, F13)
	FIRSTPAIR(R8, R13)
	PACK(R13, F14)
	CBZ  R25, unpadded2
	VEXT $8, V13.B16, V4.B16, V13.B16
	VEXT $8, V14.B16, V5.B16, V14.B16
	MOVD wQuads(R26), R25
	B    rows2

unpadded2:
	NEXTPAIR(R7, R12, V13)
	NEXTPAIR(R8, R13, V14)
	MOVD wQuads(R26), R25

rows2:
	FMOVQ.P 16(R22), F0
	ROWS(13, F13, V13, V4, 0, V9, 0)
	ROWS(14, F14, V14, V5, tStride, V11, pStride)
	ADD  $16, R21
	ADD  $32, R6
	PAIR(R7, R12)
	PACK(R12, F13)
	PAIR(R8, R13)
	PACK(R13, F14)
	SUBS $1, R25
	BEQ  last2
	NEXTPAIR(R7, R12, V13)
	NEXTPAIR(R8, R13, V14)
	B    rows2

last2:
	FMOVD 8(R22), F0
	PAIR(R7, R12)
	LASTPAIR(R12, V13, 1, F1, V1)
	PAIR(R8, R13)
	LASTPAIR(R13, V14, 2, F2, V2)
	VADDP V2.S4, V1.S4, V1.S4
	VADDP V1.S4, V1.S4, V3.S4
	FMOVD (R22), F0
	LASTROWS(13, F13, V13, V4, 0, V9, 0)
	LASTROWS(14, F14, V14, V5, tStride, V11, pStride)
	VADDP V11.S4, V9.S4, V9.S4
	VADDP V9.S4, V9.S4, V9.S4
	VADD  V9.S4, V3.S4, V3.S4

shaped:
	MOVD $nsqnConst<>(SB), R25
	MOVD wQuads(R26), R12
	SUB  R12<<5, R6

	// Every state uses its own rows next, if it is not replaced.
	MOVD wPad(R26), R12
	ADD  R12<<1, R6, R12
	ADD  $pStride, R12, R13
	STP  (R12, R13), wSrc(R26)
	ADD  $pStride, R13, R12
	ADD  $pStride, R12, R13
	STP  (R12, R13), (wSrc+16)(R26)
	ADD  $(2*wP+pBanks), R26, R12
	ADD  R26, R12
	SUB  R6, R12, R6

	// V11 = n_AR_Q14, V12 = n_LF_Q14
	FMOVQ wOrder(R26), F5
	FMOVQ wTilt(R26), F4
	SQDMULH(4, 24, 4)
	VADD  V5.S4, V4.S4, V4.S4
	VSHL  $2, V4.S4, V4.S4
	VSHL  $3, V3.S4, V3.S4
	VADD  V4.S4, V3.S4, V11.S4
	FMOVQ wLFLo(R26), F4
	FMOVQ wLFHi(R26), F5
	SQDMULH(4, 21, 4)
	SQDMULH(5, 24, 5)
	VADD  V5.S4, V4.S4, V4.S4
	VSHL  $2, V4.S4, V12.S4

	// V13 = LTP_pred_Q14, V14 = n_LTP_Q14
	MOVD ZR, R14
	MOVD ZR, R15
	MOVD nsqCall_predLag(R1), R8
	CBZ  R8, noltp
	ADD  R2<<2, R8
	VLD1    (R8), [V4.S4]
	FMOVQ   wB(R26), F5
	SQDMULH(5, 4, 4)
	VADDV   V4.S4, V4
	MOVW    16(R8), R12
	MOVD    nsqCall_b0(R1), R13
	MUL     R13, R12
	ASR     $16, R12
	VMOV    V4.S[0], R13
	ADDW    R13, R12
	ADDW    $2, R12
	LSLW    $1, R12, R14

noltp:
	MOVD nsqCall_shpLag(R1), R9
	CBZ  R9, noharm
	ADD  R2<<2, R9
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
	MOVD   nsqCall_x(R1), R7
	MOVW   (R7)(R2<<2), R12
	VDUP   R12, V15.S4
	VSQADD V12.S4, V11.S4, V5.S4
	VADD   V10.S4, V14.S4, V6.S4
	VSQSUB V5.S4, V6.S4, V5.S4
	VSRSHR $4, V5.S4, V5.S4
	VSUB   V5.S4, V15.S4, V7.S4
	VSHL   $4, V15.S4, V15.S4
	VADD   V10.S4, V13.S4, V13.S4
	VSUB   V15.S4, V13.S4, V13.S4 // Diff_Q14 less the quantised excitation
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
	MOVBU nsqCall_rdoOn(R1), R12
	CBZ   R12, haveq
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
	// V9 = q1_Q10, V8 = q2_Q10. Masks are -1, so V0 is the opposite of the
	// sign of q1_Q0, and V2 is -1 where that is 0 or -1.
	FMOVQ cAdj(R25), F5
	FMOVQ cStep(R25), F6
	VCMGT $0, V3.S4, V0.S4
	VSSHR $31, V3.S4, V1.S4
	VSUB  V1.S4, V0.S4, V0.S4
	VEOR  V1.B16, V3.B16, V2.B16
	VCMEQ $0, V2.S4, V2.S4
	VSHL  $10, V3.S4, V9.S4
	VADD  V8.S4, V9.S4, V9.S4
	VMLA  V0.S4, V5.S4, V9.S4
	VADD  V6.S4, V9.S4, V8.S4
	VMLA  V2.S4, V5.S4, V8.S4

	// V0 = rd1_Q10, V4 = rd2_Q10. As offset_Q10 is from 0 to 400 (see Run)
	// and r_Q10 is limited, all factors but Lambda fit in 16 bits, and the
	// C code negates exactly the levels below 0.
	FMOVQ wLambda(R26), F17
	VABS  V9.S4, V0.S4
	VABS  V8.S4, V4.S4
	VMUL  V17.S4, V0.S4, V0.S4
	VMUL  V17.S4, V4.S4, V4.S4
	VSUB  V9.S4, V7.S4, V3.S4
	VSUB  V8.S4, V7.S4, V5.S4
	VMLA  V3.S4, V3.S4, V0.S4
	VMLA  V5.S4, V5.S4, V4.S4
	VSSHR $10, V0.S4, V0.S4
	VSSHR $10, V4.S4, V4.S4

	// Diff_Q14 of both candidates. The next sample waits for it, so it does
	// not wait for the choice between them.
	VSHL $4, V9.S4, V14.S4
	VSHL $4, V8.S4, V17.S4
	VEOR V16.B16, V14.B16, V14.B16
	VEOR V16.B16, V17.B16, V17.B16
	VSUB V16.S4, V14.S4, V14.S4
	VSUB V16.S4, V17.S4, V17.S4
	VADD V13.S4, V14.S4, V14.S4
	VADD V13.S4, V17.S4, V17.S4

	// The better candidate: V1 = Q_Q10, V3 = RD_Q10, V23 = Diff_Q14; the
	// other: V2, V5, V14
	VCMGT V0.S4, V4.S4, V2.S4
	VSMIN V0.S4, V4.S4, V3.S4
	VSMAX V0.S4, V4.S4, V5.S4
	VORR  V2.B16, V2.B16, V1.B16
	VORR  V2.B16, V2.B16, V23.B16
	VBSL  V17.B16, V14.B16, V23.B16
	VBIT  V2.B16, V17.B16, V14.B16
	VBSL  V8.B16, V9.B16, V1.B16
	VBSL  V9.B16, V8.B16, V2.B16
	VADD  V22.S4, V3.S4, V3.S4
	VADD  V22.S4, V5.S4, V5.S4

	// R20 = the lane with the delayed sample, if it is the same for all
	// states. Then none can have another RandState.
	VUZP2 V29.S4, V28.S4, V0.S4
	VUZP2 V27.S4, V26.S4, V4.S4
	VSSHR $31, V0.S4, V6.S4
	VSSHR $31, V4.S4, V8.S4
	VXTN  V6.S4, V6.H4
	VXTN  V8.S4, V8.H4
	VMOV  V6.D[0], R12
	VMOV  V8.D[0], R13
	MOVD  $-1, R22
	ADD   $1, R12, R14
	CMP   $1, R14
	BHI   diverged
	ADD   $1, R13, R14
	CMP   $1, R14
	BHI   diverged
	AND   $1, R12
	AND   $2, R13
	ORR   R12, R13, R20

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
	VCMEQ  V3.S4, V0.S4, V6.S4 // the state to replace and its copies
	VCMEQ  V5.S4, V4.S4, V8.S4 // the one to copy, likewise
	VXTN   V6.S4, V0.H4
	VXTN   V8.S4, V9.H4
	VMOV   V0.D[0], R12
	VMOV   V9.D[0], R13
	MOVD   wReal(R26), R14
	AND    R14, R12
	AND    R14, R13
	RBIT   R12, R14
	RBIT   R13, R15
	CLZ    R14, R14 // 16 times the lane
	CLZ    R15, R15
	LSR    R14, R12, R12
	LSR    R15, R13, R13
	ORR    R12, R13
	EOR    $0xffff, R13
	LSR    $4, R14, R12
	CBNZ   R13, equals // more than one

chosen:
	// Diff_Q14 first, as the next sample waits for it
	VAND   V8.B16, V14.B16, V14.B16
	VUMAXV V14.S4, V14
	VBIT   V6.B16, V4.B16, V3.B16
	VDUP   V14.S[0], V14.S4
	VBIT   V6.B16, V14.B16, V23.B16
	ADD    R25, R15, R16
	FMOVQ  cLane(R16), F8
	FMOVQ  cLane8(R16), F9
	LSR    $4, R15, R13

	// The state copies the other's samples but the newest four, which follow
	// below, and shares its prepared rows of the filter.
	FSTPQ (F18, F19), wNewest(R26)
	FMOVQ F20, (wNewest+32)(R26)
	FMOVQ F31, (wNewest+48)(R26)
	MOVD  $hStride, R14
	MADD  R14, R3, R13, R16
	ADD   R13<<3, R26, R17
	MOVD  wSrc(R17), R17
	FLDPQ -44(R16), (F13, F14)
	FMOVQ -12(R16), F5
	ADD   R13<<4, R26, R15
	FMOVQ wNewest(R15), F0
	MOVD  R12, R15

copystate:
	MADD  R14, R3, R15, R16
	FMOVQ F0, (R16)
	FSTPQ (F13, F14), -44(R16)
	FMOVQ F5, -12(R16)
	ADD   R15<<3, R26, R16
	MOVD  R17, wSrc(R16)
	ADD   R15<<4, R26, R16
	FMOVQ F0, wNewest(R16)
	CMP   $3, R10
	BNE   copied
	CBNZ  R15, copied
	MOVD  $3, R15 // lane 3 is a copy of lane 0
	B     copystate

copied:
	FMOVQ (wNewest+0)(R26), F18
	FMOVQ (wNewest+16)(R26), F19
	FMOVQ (wNewest+32)(R26), F20
	FMOVQ (wNewest+48)(R26), F31
	FMOVQ cSame(R25), F7
	VTBL  V8.B16, [V2.B16], V2.B16
	VBIT  V6.B16, V8.B16, V7.B16 // where each lane comes from
	VBIT  V6.B16, V2.B16, V1.B16
	FMOVQ NSQStates_SeedInit(R0), F0
	VTBL  V7.B16, [V10.B16], V10.B16
	VTBL  V7.B16, [V11.B16], V11.B16
	VTBL  V7.B16, [V12.B16], V12.B16
	VTBL  V7.B16, [V16.B16], V16.B16
	VTBL  V7.B16, [V17.B16], V17.B16
	VTBL  V7.B16, [V25.B16], V25.B16
	VTBL  V7.B16, [V0.B16], V0.B16
	FMOVQ F0, NSQStates_SeedInit(R0)
	VZIP1 V6.S4, V6.S4, V4.S4
	VZIP2 V6.S4, V6.S4, V6.S4
	VTBL  V9.B16, [V28.B16, V29.B16], V0.B16
	VTBL  V9.B16, [V26.B16, V27.B16], V2.B16
	VBIT  V4.B16, V0.B16, V28.B16
	VBIT  V6.B16, V0.B16, V29.B16
	VBIT  V4.B16, V2.B16, V26.B16
	VBIT  V6.B16, V2.B16, V27.B16

keep:
	VORR V3.B16, V3.B16, V22.B16

	// Everything else follows: V4 = xq_Q14, V0 = LPC_exc_Q14
	VADD   V15.S4, V23.S4, V4.S4
	VSUB   V10.S4, V4.S4, V0.S4
	VSUB   V11.S4, V23.S4, V24.S4
	VSQSUB V12.S4, V24.S4, V21.S4
	VSRSHR $10, V1.S4, V5.S4
	VADD   V5.S4, V25.S4, V25.S4

	// The delayed outputs of the winner
	TBZ  $63, R22, winner

output:
	MOVD nsqCall_from(R1), R12
	CMP  R12, R2
	BLT  store
	ADD  R5, R0, R12
	ADD  R20<<2, R12
	LDP  wOut(R26), (R13, R14)
	LDP  (wOut+16)(R26), (R15, R16)
	MOVD nsqCall_delay(R1), R17
	CMP  R17, R2
	MOVW nsqCall_gain(R1), R17
	MOVW nsqCall_prevGain(R1), R20
	CSEL LT, R20, R17, R17
	MOVW NSQStates_Pulse(R12), R20
	MOVH R20, (R13)(R2<<1)
	MOVW NSQStates_XQQ14(R12), R20
	MUL  R17, R20
	LSR  $16, R20
	FMOVS R20, F6
	SQRSHRN8(6, 6)
	VMOV V6.H[0], R20
	MOVH R20, (R14)(R2<<1)
	MOVW NSQStates_ShapeQ14(R12), R20
	MOVW R20, (R15)(R2<<2)
	MOVW NSQStates_PredQ15(R12), R20
	MOVW R20, (R16)(R2<<2)

store:
	ADD   R4, R0, R12
	VSHL  $1, V0.S4, V0.S4
	FMOVQ F25, NSQStates_RandState(R12)
	FMOVQ F5, NSQStates_Pulse(R12)
	FMOVQ F4, NSQStates_XQQ14(R12)
	FMOVQ F0, NSQStates_PredQ15(R12)
	FMOVQ F21, NSQStates_ShapeQ14(R12)
	PUSH(R3, F18, V18, 0)
	PUSH(R19, F19, V19, 1)
	CMP   $2, R10
	BEQ   pushed
	PUSH(R23, F20, V20, 2)
	PUSH(R24, F31, V31, 3)

pushed:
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

	// Leave the rest if Diff_Q14 has more than 27 bits.
	VSSHR  $31, V23.S4, V0.S4
	VEOR   V23.B16, V0.B16, V0.B16
	VUSHR  $26, V0.S4, V0.S4
	VUMAXV V0.S4, V0
	VMOV   V0.S[0], R12
	CBNZ   R12, finish
	MOVD   nsqCall_length(R1), R12
	CMP    R12, R2
	BLT    sample

finish:
	FMOVQ F22, NSQStates_RDQ10(R0)
	FMOVQ F23, NSQStates_DiffQ14(R0)
	FMOVQ F24, NSQStates_LFARQ14(R0)
	FMOVQ F25, NSQStates_Seed(R0)
	MOVD  nsqCall_delay(R1), R20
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

	// SAR2_Q14 from the last sample's t, which a replaced state has where its
	// prepared rows are.
	ADD  $(2*wP+pBanks), R26, R12
	ADD  R26, R12
	SUB  R6, R12
	MOVD wPad(R26), R13
	ADD  R13<<1, R12 // the prepared rows of state 0
	ADD  R13, R26, R14
	ADD  $(wT+16), R14
	MOVD $((65536*tStride+pStride-1)/pStride), R15
	MOVD (wSrc+0)(R26), R7
	MOVD (wSrc+8)(R26), R8
	MOVD (wSrc+16)(R26), R9
	MOVD (wSrc+24)(R26), R11
	SUB  R12, R7
	SUB  R12, R8
	SUB  R12, R9
	SUB  R12, R11
	MUL  R15, R7
	MUL  R15, R8
	MUL  R15, R9
	MUL  R15, R11
	ADD  R7>>16, R14, R7
	ADD  R8>>16, R14, R8
	ADD  R9>>16, R14, R9
	ADD  R11>>16, R14, R11
	ADD  $NSQStates_SAR2Q14, R0, R12
	MOVD nsqCall_order(R1), R13

lastar:
	FMOVD.P 8(R7), F0
	FMOVD.P 8(R8), F1
	FMOVD.P 8(R9), F2
	FMOVD.P 8(R11), F3
	VZIP1   V1.S4, V0.S4, V0.S4
	VZIP1   V3.S4, V2.S4, V2.S4
	VZIP1   V2.D2, V0.D2, V1.D2
	VZIP2   V2.D2, V0.D2, V3.D2
	FMOVQ.P F1, 16(R12)
	FMOVQ.P F3, 16(R12)
	SUBS    $2, R13
	BNE     lastar

	ADD  $NSQDelDec_SLPCQ14, R0, R12
	ADD  R2<<4, R12
	MOVD $4, R13

lastlpc:
	FMOVQ   -48(R3), F0
	FMOVQ   -48(R19), F1
	FMOVQ   -48(R23), F4
	FMOVQ   -48(R24), F5
	ADD     $16, R3
	ADD     $16, R19
	ADD     $16, R23
	ADD     $16, R24
	TRANSPOSE(V0, V1, V4, V5)
	FSTPQ.P (F0, F1), 32(R12)
	FSTPQ.P (F4, F5), 32(R12)
	SUBS    $1, R13
	BNE     lastlpc
	MOVD    R2, done+16(FP)
	RET

none:
	MOVD ZR, done+16(FP)
	RET

diverged:
	// V17 = the lane of each state's delayed sample; states whose RandState
	// is not the winner's get a penalty. R22 = 16 times the winner's lane.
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
	VMOV  V4.D[0], R22
	RBIT  R22, R22
	CLZ   R22, R22
	ADD   R25, R22, R12
	FMOVQ cLane(R12), F4
	VTBL  V4.B16, [V8.B16], V4.B16
	VCMEQ V8.S4, V4.S4, V4.S4
	FMOVQ cPenalty(R25), F0
	VBIC  V4.B16, V0.B16, V0.B16
	VADD  V0.S4, V3.S4, V3.S4
	VADD  V0.S4, V5.S4, V5.S4
	B     ranked

winner:
	ADD   R25, R22, R12
	FMOVQ cLane(R12), F6
	VTBL  V6.B16, [V17.B16], V6.B16
	VMOV  V6.S[0], R20
	B     output

equals:
	// The first ones count.
	FMOVQ nsqCall_own(R1), F9
	VDUP  R12, V6.S4
	LSR   $4, R15, R13
	VDUP  R13, V8.S4
	VCMEQ V9.S4, V6.S4, V6.S4
	VCMEQ V9.S4, V8.S4, V8.S4
	B     chosen
