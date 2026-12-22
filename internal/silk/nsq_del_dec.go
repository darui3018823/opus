package silk

import (
	"math"

	"github.com/darui3018823/opus/internal/kernels"
)

type silkNSQState struct {
	xq            []int16
	sLTPShpQ14    []int32
	sLPCQ14       [silkDecisionDelay + silkMaxLPCOrder]int32
	sAR2Q14       [silkMaxShapeLPCOrder]int32
	sLFARShpQ14   int32
	sDiffShpQ14   int32
	lagPrev       int
	sLTPBufIdx    int
	sLTPShpBufIdx int
	prevGainQ16   int32
	rewhiteFlag   bool
}

type nsqDelayedDecision struct {
	sLPCQ14   [120 + silkMaxLPCOrder]int32
	randState [silkDecisionDelay]int32
	qQ10      [silkDecisionDelay]int32
	xqQ14     [silkDecisionDelay]int32
	predQ15   [silkDecisionDelay]int32
	shapeQ14  [silkDecisionDelay]int32
	sAR2Q14   [silkMaxShapeLPCOrder]int32
	lfARQ14   int32
	diffQ14   int32
	seed      int32
	seedInit  int32
	rdQ10     int32
}

func newSilkNSQState(frameSize, ltpMemLen int) silkNSQState {
	return silkNSQState{
		xq:          make([]int16, ltpMemLen+frameSize),
		sLTPShpQ14:  make([]int32, ltpMemLen+frameSize),
		lagPrev:     100,
		prevGainQ16: 65536,
	}
}

func (s silkNSQState) clone() silkNSQState {
	c := s
	c.xq = append([]int16(nil), s.xq...)
	c.sLTPShpQ14 = append([]int32(nil), s.sLTPShpQ14...)
	return c
}

// cloneInto stores a clone of s in dst, reusing dst's slices.
func (s *silkNSQState) cloneInto(dst *silkNSQState) {
	xq, sLTPShpQ14 := dst.xq, dst.sLTPShpQ14
	*dst = *s
	dst.xq = append(xq[:0], s.xq...)
	dst.sLTPShpQ14 = append(sLTPShpQ14[:0], s.sLTPShpQ14...)
}

func (s *silkNSQState) copyFrom(src silkNSQState) {
	xq := s.xq
	sLTPShpQ14 := s.sLTPShpQ14
	*s = src
	if len(src.xq) == 0 {
		s.xq = nil
	} else {
		if cap(xq) < len(src.xq) {
			xq = make([]int16, len(src.xq))
		} else {
			xq = xq[:len(src.xq)]
		}
		copy(xq, src.xq)
		s.xq = xq
	}
	if len(src.sLTPShpQ14) == 0 {
		s.sLTPShpQ14 = nil
	} else {
		if cap(sLTPShpQ14) < len(src.sLTPShpQ14) {
			sLTPShpQ14 = make([]int32, len(src.sLTPShpQ14))
		} else {
			sLTPShpQ14 = sLTPShpQ14[:len(src.sLTPShpQ14)]
		}
		copy(sLTPShpQ14, src.sLTPShpQ14)
		s.sLTPShpQ14 = sLTPShpQ14
	}
}

func silkRAND(seed int32) int32 {
	return int32(uint32(907633515) + uint32(seed)*uint32(196314165))
}

func silkADD32Ovflw(a, b int32) int32 { return int32(uint32(a) + uint32(b)) }
func silkSUB32Ovflw(a, b int32) int32 { return int32(uint32(a) - uint32(b)) }
func silkADD32(a, b int32) int32      { return a + b }
func silkSUB32(a, b int32) int32      { return a - b }
func silkLSHIFT32(a int32, shift int) int32 {
	return int32(uint32(a) << shift)
}
func silkRSHIFT32(a int32, shift int) int32 { return a >> shift }
func silkSUBLSHIFT32(a, b int32, shift int) int32 {
	return a - silkLSHIFT32(b, shift)
}
func silkLIMIT32(a, lo, hi int32) int32 {
	if lo > hi {
		lo, hi = hi, lo
	}
	if a < lo {
		return lo
	}
	if a > hi {
		return hi
	}
	return a
}
func silkADDSAT32(a, b int32) int32 { return silkAddSat32(a, b) }
func silkSUBSAT32(a, b int32) int32 {
	diff := int64(a) - int64(b)
	if diff > math.MaxInt32 {
		return math.MaxInt32
	}
	if diff < math.MinInt32 {
		return math.MinInt32
	}
	return int32(diff)
}
func silkSMLAWT(a, b, c int32) int32 {
	return a + int32((int64(b)*int64(c>>16))>>16)
}

func silkNoiseShapeQuantizerShortPrediction(buf []int32, ptr int, aQ12 []int16, order int) int32 {
	// Fast path: the whole window buf[ptr-order+1 : ptr+1] is in range, so
	// no tap is skipped. The taps are accumulated in the same order.
	if order > 0 && ptr-order+1 >= 0 && ptr < len(buf) && order <= len(aQ12) {
		w := buf[ptr-order+1 : ptr+1] // w[order-1-i] is buf[ptr-i]
		a := aQ12[:order]
		out := int32(order >> 1)
		switch order {
		case 16:
			w, a := w[:16:16], a[:16:16]
			out = silkSMLAWB(out, w[15], a[0])
			out = silkSMLAWB(out, w[14], a[1])
			out = silkSMLAWB(out, w[13], a[2])
			out = silkSMLAWB(out, w[12], a[3])
			out = silkSMLAWB(out, w[11], a[4])
			out = silkSMLAWB(out, w[10], a[5])
			out = silkSMLAWB(out, w[9], a[6])
			out = silkSMLAWB(out, w[8], a[7])
			out = silkSMLAWB(out, w[7], a[8])
			out = silkSMLAWB(out, w[6], a[9])
			out = silkSMLAWB(out, w[5], a[10])
			out = silkSMLAWB(out, w[4], a[11])
			out = silkSMLAWB(out, w[3], a[12])
			out = silkSMLAWB(out, w[2], a[13])
			out = silkSMLAWB(out, w[1], a[14])
			out = silkSMLAWB(out, w[0], a[15])
		case 10:
			w, a := w[:10:10], a[:10:10]
			out = silkSMLAWB(out, w[9], a[0])
			out = silkSMLAWB(out, w[8], a[1])
			out = silkSMLAWB(out, w[7], a[2])
			out = silkSMLAWB(out, w[6], a[3])
			out = silkSMLAWB(out, w[5], a[4])
			out = silkSMLAWB(out, w[4], a[5])
			out = silkSMLAWB(out, w[3], a[6])
			out = silkSMLAWB(out, w[2], a[7])
			out = silkSMLAWB(out, w[1], a[8])
			out = silkSMLAWB(out, w[0], a[9])
		default:
			for i := range a {
				out = silkSMLAWB(out, w[order-1-i], a[i])
			}
		}
		return out
	}
	out := int32(order >> 1)
	for i := 0; i < order; i++ {
		idx := ptr - i
		if idx >= 0 && idx < len(buf) {
			out = silkSMLAWB(out, buf[idx], aQ12[i])
		}
	}
	return out
}

func (e *Encoder) silkNSQDelDec(
	x16 []int16,
	lpcQ12 []int16,
	lpcQ12Interp []int16,
	ltpCoefQ14 [][5]int16,
	shape silkNoiseShapeAnalysis,
	gainsQ16 [silkMaxNBSubframes]int32,
	pitchL [silkMaxNBSubframes]int,
	lambdaQ10 int32,
	ltpScaleQ14 int16,
	signalType, quantOffsetType int,
	seed int32,
) []int16 {
	// The pulses are copied by every caller that keeps them past the next
	// NSQ run (the rate loop's "lower" snapshot, LBRR, traces).
	pulses := scratchSlice(&e.frameScratch.nsqPulses, e.frameSize)
	// NLSF interpolation (silk_NSQ_del_dec, LSF_interpolation_flag==1): subframes
	// 0,1 use the interpolated LPC set, subframes 2,3 the current set. When
	// inactive (nil interp set) every subframe uses the current LPC.
	interpActive := len(lpcQ12Interp) >= e.lpcOrder
	lpcForSubframe := func(sf int) []int16 {
		if interpActive && sf < 2 {
			return lpcQ12Interp
		}
		return lpcQ12
	}
	if e.nsq.prevGainQ16 == 0 {
		e.nsq.prevGainQ16 = 65536
	}
	lag := e.nsq.lagPrev
	offsetQ10 := int32(silkQuantizationOffsetsQ10[signalType>>1][quantOffsetType])
	cfg := e.silkComplexityConfig()
	nStates := cfg.nStatesDelayedDecision
	if nStates < 1 {
		nStates = 1
	}
	if nStates > 4 {
		nStates = 4
	}

	delDec := e.nsqDelDec[:nStates]
	for k := 0; k < nStates; k++ {
		dd := &delDec[k]
		*dd = nsqDelayedDecision{}
		dd.seed = int32((k + int(seed)) & 3)
		dd.seedInit = dd.seed
		dd.lfARQ14 = e.nsq.sLFARShpQ14
		dd.diffQ14 = e.nsq.sDiffShpQ14
		if len(e.nsq.sLTPShpQ14) > 0 {
			idx := silkLTPMemLengthMs*(e.sampleRate/1000) - 1
			if idx >= 0 && idx < len(e.nsq.sLTPShpQ14) {
				dd.shapeQ14[0] = e.nsq.sLTPShpQ14[idx]
			}
		}
		copy(dd.sLPCQ14[:silkMaxLPCOrder], e.nsq.sLPCQ14[:])
		copy(dd.sAR2Q14[:], e.nsq.sAR2Q14[:])
	}

	decisionDelay := silkDecisionDelay
	subframeLen := e.frameSize / e.nSubframes
	if decisionDelay > subframeLen {
		decisionDelay = subframeLen
	}
	if signalType == SignalTypeVoiced {
		for k := 0; k < e.nSubframes; k++ {
			limit := pitchL[k] - 5/2 - 1
			if limit < decisionDelay {
				decisionDelay = limit
			}
		}
	} else if lag > 0 {
		limit := lag - 5/2 - 1
		if limit < decisionDelay {
			decisionDelay = limit
		}
	}
	if decisionDelay < 1 {
		decisionDelay = 1
	}

	ltpMemLen := silkLTPMemLengthMs * (e.sampleRate / 1000)
	if len(e.nsq.xq) != ltpMemLen+e.frameSize {
		e.nsq = newSilkNSQState(e.frameSize, ltpMemLen)
	}
	sLTPQ15 := zeroedInt32(&e.nsqScratch.sLTPQ15, ltpMemLen+e.frameSize)
	sLTP := zeroedInt16(&e.nsqScratch.sLTP, ltpMemLen+e.frameSize)
	xScQ10 := zeroedInt32(&e.nsqScratch.xScQ10, subframeLen)
	delayedGainQ10 := zeroedInt32(&e.nsqScratch.delayedGainQ10, silkDecisionDelay)

	e.nsq.sLTPShpBufIdx = ltpMemLen
	e.nsq.sLTPBufIdx = ltpMemLen
	smplBufIdx := 0
	subfrCount := 0
	for sf := 0; sf < e.nSubframes; sf++ {
		aQ12 := lpcForSubframe(sf)
		if len(aQ12) < e.lpcOrder {
			tmp := make([]int16, e.lpcOrder)
			copy(tmp, aQ12)
			aQ12 = tmp
		}
		var bQ14 [5]int16
		if sf < len(ltpCoefQ14) {
			bQ14 = ltpCoefQ14[sf]
		}
		harmShapeFIRPackedQ14 := silkRSHIFT32(shape.HarmShapeGain_Q14[sf], 2)
		harmShapeFIRPackedQ14 |= silkLSHIFT32(silkRSHIFT32(shape.HarmShapeGain_Q14[sf], 1), 16)

		e.nsq.rewhiteFlag = false
		if signalType == SignalTypeVoiced {
			lag = pitchL[sf]
			// Re-whiten at the start of each LPC set: subframe 0 always, and
			// subframe 2 when NLSF interpolation is active. This mirrors libopus
			// silk_NSQ_del_dec's condition k & (3 - (LSF_interpolation_flag<<1)) == 0.
			if sf == 0 || (interpActive && sf == 2) {
				if sf == 2 {
					// RESET DELAYED DECISIONS at the LPC-set boundary: pick the
					// current winner, penalize the losers, and flush the winner's
					// pending tail (the last decisionDelay samples of subframe 1)
					// to the output using subframe 1's gain before the LPC set
					// switches under it.
					bWinner := 0
					rdMin := delDec[0].rdQ10
					for k := 1; k < nStates; k++ {
						if delDec[k].rdQ10 < rdMin {
							rdMin = delDec[k].rdQ10
							bWinner = k
						}
					}
					for k := 0; k < nStates; k++ {
						if k != bWinner {
							delDec[k].rdQ10 = silkADD32(delDec[k].rdQ10, math.MaxInt32>>4)
						}
					}
					bd := &delDec[bWinner]
					bIdx := smplBufIdx + decisionDelay
					base := sf * subframeLen
					for i := 0; i < decisionDelay; i++ {
						// bIdx-1 is in [-1, 78]: one wrap matches the modulo.
						bIdx--
						if bIdx < 0 {
							bIdx += silkDecisionDelay
						} else if bIdx >= silkDecisionDelay {
							bIdx -= silkDecisionDelay
						}
						outPos := base - decisionDelay + i
						xPos := ltpMemLen + base - decisionDelay + i
						shpPos := e.nsq.sLTPShpBufIdx - decisionDelay + i
						if outPos >= 0 && outPos < len(pulses) && xPos >= 0 && xPos < len(e.nsq.xq) {
							pulses[outPos] = int16(silkRShiftRound(int64(bd.qQ10[bIdx]), 10))
							e.nsq.xq[xPos] = nsqScaleBoundaryXQ(bd.xqQ14[bIdx], gainsQ16[1])
							if shpPos >= 0 && shpPos < len(e.nsq.sLTPShpQ14) {
								e.nsq.sLTPShpQ14[shpPos] = bd.shapeQ14[bIdx]
							}
						}
					}
					subfrCount = 0
				}
				startIdx := ltpMemLen - lag - e.lpcOrder - 5/2
				if startIdx < 0 {
					startIdx = 0
				}
				filterLen := ltpMemLen - startIdx
				if filterLen > 0 {
					xqOff := sf * subframeLen
					silkLPCAnalysisFilter(sLTP[startIdx:startIdx+filterLen], int16SliceToInt32Into(&e.frameScratch.xq32, e.nsq.xq[startIdx+xqOff:startIdx+xqOff+filterLen]), aQ12, filterLen, e.lpcOrder)
				}
				e.nsq.sLTPBufIdx = ltpMemLen
				e.nsq.rewhiteFlag = true
			}
		}

		frameOffset := sf * subframeLen
		e.silkNSQDelDecScaleStates(delDec, x16[frameOffset:frameOffset+subframeLen], xScQ10, sLTP, sLTPQ15,
			sf, nStates, int32(ltpScaleQ14), gainsQ16, pitchL, signalType, decisionDelay)

		e.silkNoiseShapeQuantizerDelDec(delDec, signalType, xScQ10, pulses, frameOffset,
			e.nsq.xq, ltpMemLen+frameOffset, sLTPQ15, delayedGainQ10, aQ12, bQ14[:],
			shape.AR_Q13[sf][:], lag, harmShapeFIRPackedQ14, shape.Tilt_Q14[sf],
			shape.LF_shp_Q14[sf], gainsQ16[sf], lambdaQ10, offsetQ10, subframeLen,
			subfrCount, shape.ShapingLPCOrder, e.lpcOrder, int(shape.Warping_Q16),
			nStates, &smplBufIdx, decisionDelay)
		subfrCount++
	}

	winner := 0
	rdMin := delDec[0].rdQ10
	for k := 1; k < nStates; k++ {
		if delDec[k].rdQ10 < rdMin {
			rdMin = delDec[k].rdQ10
			winner = k
		}
	}
	// libopus writes the winning state's initial seed back to the bitstream
	// (psIndices->Seed = psDelDec[Winner_ind].SeedInit) so the decoder replays
	// the same pseudo-random sign sequence the winner used. The caller encodes
	// this seed instead of the base seed.
	e.nsqSeed = delDec[winner].seedInit & 3
	dd := &delDec[winner]
	lastIdx := smplBufIdx + decisionDelay
	gainQ10 := silkRSHIFT32(gainsQ16[e.nSubframes-1], 6)
	pxqOffset := ltpMemLen + e.frameSize
	for i := 0; i < decisionDelay; i++ {
		lastIdx--
		if lastIdx < 0 {
			lastIdx += silkDecisionDelay
		} else if lastIdx >= silkDecisionDelay {
			lastIdx -= silkDecisionDelay
		}
		outPos := e.frameSize - decisionDelay + i
		if outPos >= 0 && outPos < len(pulses) {
			pulses[outPos] = int16(silkRShiftRound(int64(dd.qQ10[lastIdx]), 10))
			e.nsq.xq[pxqOffset-decisionDelay+i] = clamp16(silkRShiftRound(int64(silkSMULWW(dd.xqQ14[lastIdx], gainQ10)), 8))
			e.nsq.sLTPShpQ14[pxqOffset-decisionDelay+i] = dd.shapeQ14[lastIdx]
		}
	}
	copy(e.nsq.sLPCQ14[:], dd.sLPCQ14[subframeLen:subframeLen+silkMaxLPCOrder])
	copy(e.nsq.sAR2Q14[:], dd.sAR2Q14[:])
	e.nsq.sLFARShpQ14 = dd.lfARQ14
	e.nsq.sDiffShpQ14 = dd.diffQ14
	e.nsq.lagPrev = pitchL[e.nSubframes-1]
	copy(e.nsq.xq, e.nsq.xq[e.frameSize:])
	copy(e.nsq.sLTPShpQ14, e.nsq.sLTPShpQ14[e.frameSize:])
	e.prevGainQ16 = e.nsq.prevGainQ16
	e.syncLegacyNSQState()
	return pulses
}

func (e *Encoder) silkNoiseShapeQuantizerDelDec(
	delDec []nsqDelayedDecision,
	signalType int,
	xQ10 []int32,
	pulses []int16,
	pulsesBase int,
	xq []int16,
	xqBase int,
	sLTPQ15 []int32,
	delayedGainQ10 []int32,
	aQ12 []int16,
	bQ14 []int16,
	arShpQ13 []int16,
	lag int,
	harmShapeFIRPackedQ14 int32,
	tiltQ14 int32,
	lfShpQ14 int32,
	gainQ16 int32,
	lambdaQ10 int32,
	offsetQ10 int32,
	length int,
	subfr int,
	shapingLPCOrder int,
	predictLPCOrder int,
	warpingQ16 int,
	nStatesDelayedDecision int,
	smplBufIdx *int,
	decisionDelay int,
) {
	if nStatesDelayedDecision > 4 {
		panic("silk: more than MAX_DEL_DEC_STATES delayed-decision states")
	}
	shpLagBase := e.nsq.sLTPShpBufIdx - lag + silkHarmShapeFIRTaps/2
	predLagBase := e.nsq.sLTPBufIdx - lag + 5/2
	gainQ10 := silkRSHIFT32(gainQ16, 6)
	warp := int16(warpingQ16)
	sIdx := *smplBufIdx
	// With two or more states the warped AR noise-shaping filter runs for
	// all states at once in a vector kernel, one state per lane (as in
	// libopus's NSQ_del_dec_avx2.c). Its state lives in war.S for the
	// subframe and is written back at the end.
	useLanes := nStatesDelayedDecision >= 2 && nStatesDelayedDecision <= 4 && kernels.HasStateLanes()
	var war kernels.WarpedAR4
	var warDiff, warLF [4]int32
	// The short-term prediction runs the same way on lpc.H, a per-lane
	// mirror of each state's sLPC_Q14 that gets the same writes and copies
	// as the per-state arrays below.
	var lpc kernels.LPC4
	// cand holds each state's two quantizer candidates for the sample, one
	// state per lane. With the vector kernels the rest of each state's
	// sample (residual, candidates and their state) runs there too, with
	// the branches turned into lane masks; otherwise the per-state loop
	// below fills it.
	var cand kernels.NSQCand4
	if useLanes {
		cand.SetSubframe(lfShpQ14, offsetQ10, lambdaQ10)
		lpc.SetCoefficients(aQ12, predictLPCOrder, nStatesDelayedDecision)
		for k := 0; k < nStatesDelayedDecision; k++ {
			for j, v := range delDec[k].sLPCQ14[:silkMaxLPCOrder] {
				lpc.H[j][k] = v
			}
		}
		war.SetCoefficients(arShpQ13, shapingLPCOrder, warp, int16(tiltQ14), nStatesDelayedDecision)
		for k := 0; k < nStatesDelayedDecision; k++ {
			for j, v := range delDec[k].sAR2Q14[:shapingLPCOrder] {
				war.S[j][k] = v
			}
		}
	}
	for i := 0; i < length; i++ {
		ltpPredQ14 := int32(0)
		if signalType == SignalTypeVoiced {
			ltpPredQ14 = 2
			if p := predLagBase + i; p-4 >= 0 && p < len(sLTPQ15) && len(bQ14) >= 5 {
				w, b := sLTPQ15[p-4:p+1:p+1], bQ14[:5:5]
				ltpPredQ14 = silkSMLAWB(ltpPredQ14, w[4], b[0])
				ltpPredQ14 = silkSMLAWB(ltpPredQ14, w[3], b[1])
				ltpPredQ14 = silkSMLAWB(ltpPredQ14, w[2], b[2])
				ltpPredQ14 = silkSMLAWB(ltpPredQ14, w[1], b[3])
				ltpPredQ14 = silkSMLAWB(ltpPredQ14, w[0], b[4])
			} else {
				for k := 0; k < 5; k++ {
					idx := predLagBase + i - k
					if idx >= 0 && idx < len(sLTPQ15) {
						ltpPredQ14 = silkSMLAWB(ltpPredQ14, sLTPQ15[idx], bQ14[k])
					}
				}
			}
			ltpPredQ14 = silkLSHIFT32(ltpPredQ14, 1)
		}
		nLTPQ14 := int32(0)
		if lag > 0 {
			idx := shpLagBase + i
			s0, s1, s2 := int32(0), int32(0), int32(0)
			if shp := e.nsq.sLTPShpQ14; idx-2 >= 0 && idx < len(shp) {
				w := shp[idx-2 : idx+1 : idx+1]
				s0, s1, s2 = w[2], w[1], w[0]
			} else {
				if idx >= 0 && idx < len(shp) {
					s0 = shp[idx]
				}
				if idx-1 >= 0 && idx-1 < len(shp) {
					s1 = shp[idx-1]
				}
				if idx-2 >= 0 && idx-2 < len(shp) {
					s2 = shp[idx-2]
				}
			}
			nLTPQ14 = silkSMULWB(silkADDSAT32(s0, s2), int16(harmShapeFIRPackedQ14))
			nLTPQ14 = silkSMLAWT(nLTPQ14, s1, harmShapeFIRPackedQ14)
			nLTPQ14 = silkSUBLSHIFT32(ltpPredQ14, nLTPQ14, 2)
		}

		if useLanes {
			for k := 0; k < nStatesDelayedDecision; k++ {
				warDiff[k] = delDec[k].diffQ14
				warLF[k] = delDec[k].lfARQ14
			}
			war.Step(&warDiff, &warLF, &cand.NAR)
			lpc.Predict(i, &cand.LPCPred)
			for k := 0; k < nStatesDelayedDecision; k++ {
				dd := &delDec[k]
				cand.Seed[k] = dd.seed
				cand.Shape[k] = dd.shapeQ14[sIdx]
				cand.LFAR[k] = dd.lfARQ14
				cand.RD[k] = dd.rdQ10
			}
			cand.SetSample(xQ10[i], nLTPQ14, ltpPredQ14)
			cand.Step()
			for k := 0; k < nStatesDelayedDecision; k++ {
				delDec[k].seed = cand.Seed[k]
			}
		} else {
			for k := 0; k < nStatesDelayedDecision; k++ {
				dd := &delDec[k]
				dd.seed = silkRAND(dd.seed)
				// The window ending at sLPC_Q14[NSQ_LPC_BUF_LENGTH-1+i] is always
				// in range (i < length <= 120).
				lpcPredQ14 := silkLPCPredictQ10((*[silkMaxLPCOrder]int32)(dd.sLPCQ14[i:i+silkMaxLPCOrder]), aQ12, predictLPCOrder)
				lpcPredQ14 = silkLSHIFT32(lpcPredQ14, 4)

				sAR2 := dd.sAR2Q14[:shapingLPCOrder]
				ar := arShpQ13[:len(sAR2)]
				tmp2 := silkSMLAWB(dd.diffQ14, sAR2[0], warp)
				tmp1 := silkSMLAWB(sAR2[0], silkSUB32Ovflw(sAR2[1], tmp2), warp)
				sAR2[0] = tmp2
				nARQ14 := int32(shapingLPCOrder >> 1)
				nARQ14 = silkSMLAWB(nARQ14, tmp2, ar[0])
				for j := 2; j+1 < len(sAR2); j += 2 {
					tmp2 = silkSMLAWB(sAR2[j-1], silkSUB32Ovflw(sAR2[j], tmp1), warp)
					sAR2[j-1] = tmp1
					nARQ14 = silkSMLAWB(nARQ14, tmp1, ar[j-1])
					tmp1 = silkSMLAWB(sAR2[j], silkSUB32Ovflw(sAR2[j+1], tmp2), warp)
					sAR2[j] = tmp2
					nARQ14 = silkSMLAWB(nARQ14, tmp2, ar[j])
				}
				sAR2[len(sAR2)-1] = tmp1
				nARQ14 = silkSMLAWB(nARQ14, tmp1, ar[len(ar)-1])
				nARQ14 = silkLSHIFT32(nARQ14, 1)
				nARQ14 = silkSMLAWB(nARQ14, dd.lfARQ14, int16(tiltQ14))
				nARQ14 = silkLSHIFT32(nARQ14, 2)

				nLFQ14 := silkSMULWB(dd.shapeQ14[sIdx], int16(lfShpQ14))
				nLFQ14 = silkSMLAWT(nLFQ14, dd.lfARQ14, lfShpQ14)
				nLFQ14 = silkLSHIFT32(nLFQ14, 2)

				tmp1 = silkADDSAT32(nARQ14, nLFQ14)
				tmp2 = silkADD32Ovflw(nLTPQ14, lpcPredQ14)
				tmp1 = silkSUBSAT32(tmp2, tmp1)
				tmp1 = silkRShiftRound(int64(tmp1), 4)
				rQ10 := silkSUB32(xQ10[i], tmp1)
				if dd.seed < 0 {
					rQ10 = -rQ10
				}
				rQ10 = silkLIMIT32(rQ10, -(31 << 10), 30<<10)
				q1Q10, q2Q10, rd1Q10, rd2Q10 := nsqQuantCandidates(rQ10, offsetQ10, lambdaQ10)
				if rd1Q10 < rd2Q10 {
					cand.RDc[0][k] = silkADD32(dd.rdQ10, rd1Q10)
					cand.RDc[1][k] = silkADD32(dd.rdQ10, rd2Q10)
					cand.Q[0][k], cand.Q[1][k] = q1Q10, q2Q10
				} else {
					cand.RDc[0][k] = silkADD32(dd.rdQ10, rd2Q10)
					cand.RDc[1][k] = silkADD32(dd.rdQ10, rd1Q10)
					cand.Q[0][k], cand.Q[1][k] = q2Q10, q1Q10
				}
				for c := 0; c < 2; c++ {
					excQ14 := silkLSHIFT32(cand.Q[c][k], 4)
					if dd.seed < 0 {
						excQ14 = -excQ14
					}
					lpcExcQ14 := silkADD32(excQ14, ltpPredQ14)
					xqQ14 := silkADD32Ovflw(lpcExcQ14, lpcPredQ14)
					cand.Diff[c][k] = silkSUB32Ovflw(xqQ14, silkLSHIFT32(xQ10[i], 4))
					sLFARShpQ14 := silkSUB32Ovflw(cand.Diff[c][k], nARQ14)
					cand.LTPShp[c][k] = silkSUBSAT32(sLFARShpQ14, nLFQ14)
					cand.LFOut[c][k] = sLFARShpQ14
					cand.LPCExc[c][k] = lpcExcQ14
					cand.XQ[c][k] = xqQ14
				}
			}
		}

		// sIdx is in [0, 39] and decisionDelay in [1, 40], so one wrap
		// each replaces the two divisions per sample.
		sIdx--
		if sIdx < 0 {
			sIdx += silkDecisionDelay
		}
		lastIdx := sIdx + decisionDelay
		if lastIdx >= silkDecisionDelay {
			lastIdx -= silkDecisionDelay
		}

		// The comparisons below pick among near-random rate-distortion
		// values, so they use lane masks rather than branches that the CPU
		// would mispredict about half the time. The first lane wins ties,
		// as with the scalar loops.
		winner := 0
		rdMin := cand.RDc[0][0]
		for k := 1; k < nStatesDelayedDecision; k++ {
			v := cand.RDc[0][k]
			m := -nsqLess(v, rdMin)
			rdMin ^= (rdMin ^ v) & m
			winner ^= (winner ^ k) & int(m)
		}
		winnerRand := delDec[winner].randState[lastIdx]
		for k := 0; k < nStatesDelayedDecision; k++ {
			if delDec[k].randState[lastIdx] != winnerRand {
				cand.RDc[0][k] = silkADD32(cand.RDc[0][k], math.MaxInt32>>4)
				cand.RDc[1][k] = silkADD32(cand.RDc[1][k], math.MaxInt32>>4)
			}
		}
		rdMax, rdMin2 := cand.RDc[0][0], cand.RDc[1][0]
		rdMaxInd, rdMinInd := 0, 0
		for k := 1; k < nStatesDelayedDecision; k++ {
			v := cand.RDc[0][k]
			m := -nsqLess(rdMax, v)
			rdMax ^= (rdMax ^ v) & m
			rdMaxInd ^= (rdMaxInd ^ k) & int(m)
			v = cand.RDc[1][k]
			m = -nsqLess(v, rdMin2)
			rdMin2 ^= (rdMin2 ^ v) & m
			rdMinInd ^= (rdMinInd ^ k) & int(m)
		}
		if rdMin2 < rdMax {
			if useLanes {
				copyDelayedDecisionSuffixLanes(&delDec[rdMaxInd], &delDec[rdMinInd])
				war.CopyLane(rdMaxInd, rdMinInd)
				lpc.CopyLane(i, rdMaxInd, rdMinInd)
			} else {
				copyDelayedDecisionSuffix(&delDec[rdMaxInd], &delDec[rdMinInd], i)
			}
			cand.CopyRank(rdMaxInd, rdMinInd)
		}

		dd := &delDec[winner]
		if subfr > 0 || i >= decisionDelay {
			// libopus advances the pulses/pxq pointers per subframe, so the
			// delayed write pulses[i-decisionDelay] reaches back into the prior
			// subframe's region. Mirror that with absolute base offsets rather
			// than a per-subframe sub-slice (which would drop those writes).
			pIdx := pulsesBase + i - decisionDelay
			xIdx := xqBase + i - decisionDelay
			if pIdx >= 0 && pIdx < len(pulses) && xIdx >= 0 && xIdx < len(xq) {
				pulses[pIdx] = int16(silkRShiftRound(int64(dd.qQ10[lastIdx]), 10))
				xq[xIdx] = clamp16(silkRShiftRound(int64(silkSMULWW(dd.xqQ14[lastIdx], delayedGainQ10[lastIdx])), 8))
				idx := e.nsq.sLTPShpBufIdx - decisionDelay
				if idx >= 0 && idx < len(e.nsq.sLTPShpQ14) {
					e.nsq.sLTPShpQ14[idx] = dd.shapeQ14[lastIdx]
				}
				idx = e.nsq.sLTPBufIdx - decisionDelay
				if idx >= 0 && idx < len(sLTPQ15) {
					sLTPQ15[idx] = dd.predQ15[lastIdx]
				}
			}
		}
		e.nsq.sLTPShpBufIdx++
		e.nsq.sLTPBufIdx++

		for k := 0; k < nStatesDelayedDecision; k++ {
			dd := &delDec[k]
			xqQ14, qQ10 := cand.XQ[0][k], cand.Q[0][k]
			dd.lfARQ14 = cand.LFOut[0][k]
			dd.diffQ14 = cand.Diff[0][k]
			if useLanes {
				lpc.H[silkMaxLPCOrder+i][k] = xqQ14
			} else {
				dd.sLPCQ14[silkMaxLPCOrder+i] = xqQ14
			}
			dd.xqQ14[sIdx] = xqQ14
			dd.qQ10[sIdx] = qQ10
			dd.predQ15[sIdx] = silkLSHIFT32(cand.LPCExc[0][k], 1)
			dd.shapeQ14[sIdx] = cand.LTPShp[0][k]
			dd.seed = silkADD32Ovflw(dd.seed, silkRShiftRound(int64(qQ10), 10))
			dd.randState[sIdx] = dd.seed
			dd.rdQ10 = cand.RDc[0][k]
		}
		delayedGainQ10[sIdx] = gainQ10
	}
	*smplBufIdx = sIdx
	if useLanes {
		for k := 0; k < nStatesDelayedDecision; k++ {
			for j := range delDec[k].sAR2Q14[:shapingLPCOrder] {
				delDec[k].sAR2Q14[j] = war.S[j][k]
			}
			for j := length; j < length+silkMaxLPCOrder; j++ {
				delDec[k].sLPCQ14[j] = lpc.H[j][k]
			}
		}
	}
	for k := 0; k < nStatesDelayedDecision; k++ {
		copy(delDec[k].sLPCQ14[:silkMaxLPCOrder], delDec[k].sLPCQ14[length:length+silkMaxLPCOrder])
	}
}

func nsqScaleBoundaryXQ(xqQ14, gainQ16 int32) int16 {
	return clamp16(silkRShiftRound(int64(silkSMULWW(xqQ14, gainQ16)), 14))
}

func nsqQuantCandidates(rQ10, offsetQ10, lambdaQ10 int32) (q1Q10, q2Q10, rd1Q10, rd2Q10 int32) {
	q1Q0 := silkRSHIFT32(silkSUB32(rQ10, offsetQ10), 10)
	if lambdaQ10 > 2048 {
		rdoOffset := lambdaQ10/2 - 512
		switch {
		case silkSUB32(rQ10, offsetQ10) > rdoOffset:
			q1Q0 = silkRSHIFT32(silkSUB32(silkSUB32(rQ10, offsetQ10), rdoOffset), 10)
		case silkSUB32(rQ10, offsetQ10) < -rdoOffset:
			q1Q0 = silkRSHIFT32(silkADD32(silkSUB32(rQ10, offsetQ10), rdoOffset), 10)
		case silkSUB32(rQ10, offsetQ10) < 0:
			q1Q0 = -1
		default:
			q1Q0 = 0
		}
	}
	switch {
	case q1Q0 > 0:
		q1Q10 = silkADD32(silkSUB32(silkLSHIFT32(q1Q0, 10), silkQuantLevelAdjustQ10), offsetQ10)
		q2Q10 = silkADD32(q1Q10, 1024)
		rd1Q10 = silkSMULBB(q1Q10, lambdaQ10)
		rd2Q10 = silkSMULBB(q2Q10, lambdaQ10)
	case q1Q0 == 0:
		q1Q10 = offsetQ10
		q2Q10 = silkADD32(q1Q10, 1024-silkQuantLevelAdjustQ10)
		rd1Q10 = silkSMULBB(q1Q10, lambdaQ10)
		rd2Q10 = silkSMULBB(q2Q10, lambdaQ10)
	case q1Q0 == -1:
		q2Q10 = offsetQ10
		q1Q10 = silkSUB32(q2Q10, 1024-silkQuantLevelAdjustQ10)
		rd1Q10 = silkSMULBB(-q1Q10, lambdaQ10)
		rd2Q10 = silkSMULBB(q2Q10, lambdaQ10)
	default:
		q1Q10 = silkADD32(silkADD32(silkLSHIFT32(q1Q0, 10), silkQuantLevelAdjustQ10), offsetQ10)
		q2Q10 = silkADD32(q1Q10, 1024)
		rd1Q10 = silkSMULBB(-q1Q10, lambdaQ10)
		rd2Q10 = silkSMULBB(-q2Q10, lambdaQ10)
	}
	rrQ10 := silkSUB32(rQ10, q1Q10)
	rd1Q10 = silkRSHIFT32(silkSMLABB(rd1Q10, rrQ10, rrQ10), 10)
	rrQ10 = silkSUB32(rQ10, q2Q10)
	rd2Q10 = silkRSHIFT32(silkSMLABB(rd2Q10, rrQ10, rrQ10), 10)
	return
}

// copyDelayedDecisionSuffixLanes copies the fields that the lane arrays do
// not mirror; sLPC_Q14 and sAR2_Q14 live in lpc.H and war.S on that path.
func copyDelayedDecisionSuffixLanes(dst, src *nsqDelayedDecision) {
	dst.randState = src.randState
	dst.qQ10 = src.qQ10
	dst.xqQ14 = src.xqQ14
	dst.predQ15 = src.predQ15
	dst.shapeQ14 = src.shapeQ14
	dst.lfARQ14 = src.lfARQ14
	dst.diffQ14 = src.diffQ14
	dst.seed = src.seed
	dst.seedInit = src.seedInit
	dst.rdQ10 = src.rdQ10
}

func copyDelayedDecisionSuffix(dst, src *nsqDelayedDecision, sample int) {
	// libopus copies the whole struct tail from sLPC_Q14[sample]. Only the
	// short-term prediction window sLPC_Q14[sample : sample+order] is live:
	// every later entry is written at its own sample before it is read.
	copy(dst.sLPCQ14[sample:sample+silkMaxLPCOrder], src.sLPCQ14[sample:sample+silkMaxLPCOrder])
	dst.randState = src.randState
	dst.qQ10 = src.qQ10
	dst.xqQ14 = src.xqQ14
	dst.predQ15 = src.predQ15
	dst.shapeQ14 = src.shapeQ14
	dst.sAR2Q14 = src.sAR2Q14
	dst.lfARQ14 = src.lfARQ14
	dst.diffQ14 = src.diffQ14
	dst.seed = src.seed
	dst.seedInit = src.seedInit
	dst.rdQ10 = src.rdQ10
}

func (e *Encoder) silkNSQDelDecScaleStates(
	delDec []nsqDelayedDecision,
	x16 []int16,
	xScQ10 []int32,
	sLTP []int16,
	sLTPQ15 []int32,
	subfr int,
	nStatesDelayedDecision int,
	ltpScaleQ14 int32,
	gainsQ16 [silkMaxNBSubframes]int32,
	pitchL [silkMaxNBSubframes]int,
	signalType int,
	decisionDelay int,
) {
	lag := pitchL[subfr]
	gain := gainsQ16[subfr]
	if gain < 1 {
		gain = 1
	}
	invGainQ31 := silkInverse32VarQ(gain, 47)
	invGainQ26 := silkRShiftRound(int64(invGainQ31), 5)
	for i := 0; i < len(x16) && i < len(xScQ10); i++ {
		xScQ10[i] = silkSMULWW(int32(x16[i]), invGainQ26)
	}
	if e.nsq.rewhiteFlag {
		if subfr == 0 {
			invGainQ31 = silkLSHIFT32(silkSMULWB(invGainQ31, int16(ltpScaleQ14)), 2)
		}
		for i := e.nsq.sLTPBufIdx - lag - 5/2; i < e.nsq.sLTPBufIdx; i++ {
			if i >= 0 && i < len(sLTPQ15) && i < len(sLTP) {
				sLTPQ15[i] = silkSMULWB(invGainQ31, sLTP[i])
			}
		}
	}
	if gainsQ16[subfr] != e.nsq.prevGainQ16 {
		gainAdjQ16 := silkDIV32VarQ(e.nsq.prevGainQ16, gainsQ16[subfr], 16)
		for i := e.nsq.sLTPShpBufIdx - silkLTPMemLengthMs*(e.sampleRate/1000); i < e.nsq.sLTPShpBufIdx; i++ {
			if i >= 0 && i < len(e.nsq.sLTPShpQ14) {
				e.nsq.sLTPShpQ14[i] = silkSMULWW(gainAdjQ16, e.nsq.sLTPShpQ14[i])
			}
		}
		if signalType == SignalTypeVoiced && !e.nsq.rewhiteFlag {
			for i := e.nsq.sLTPBufIdx - lag - 5/2; i < e.nsq.sLTPBufIdx-decisionDelay; i++ {
				if i >= 0 && i < len(sLTPQ15) {
					sLTPQ15[i] = silkSMULWW(gainAdjQ16, sLTPQ15[i])
				}
			}
		}
		for k := 0; k < nStatesDelayedDecision; k++ {
			dd := &delDec[k]
			dd.lfARQ14 = silkSMULWW(gainAdjQ16, dd.lfARQ14)
			dd.diffQ14 = silkSMULWW(gainAdjQ16, dd.diffQ14)
			for i := 0; i < silkMaxLPCOrder; i++ {
				dd.sLPCQ14[i] = silkSMULWW(gainAdjQ16, dd.sLPCQ14[i])
			}
			for i := 0; i < silkMaxShapeLPCOrder; i++ {
				dd.sAR2Q14[i] = silkSMULWW(gainAdjQ16, dd.sAR2Q14[i])
			}
			for i := 0; i < silkDecisionDelay; i++ {
				dd.predQ15[i] = silkSMULWW(gainAdjQ16, dd.predQ15[i])
				dd.shapeQ14[i] = silkSMULWW(gainAdjQ16, dd.shapeQ14[i])
			}
		}
		e.nsq.prevGainQ16 = gainsQ16[subfr]
	}
}

func int16SliceToInt32(in []int16) []int32 {
	return int16SliceToInt32Into(nil, in)
}

// int16SliceToInt32Into is int16SliceToInt32 writing into *dst (grown as
// needed); the result aliases *dst. A nil dst allocates.
func int16SliceToInt32Into(dst *[]int32, in []int16) []int32 {
	var out []int32
	if dst == nil {
		out = make([]int32, len(in))
	} else {
		if cap(*dst) < len(in) {
			*dst = make([]int32, len(in))
		}
		out = (*dst)[:len(in)]
	}
	for i, v := range in {
		out[i] = int32(v)
	}
	return out
}

// syncLegacyNSQState mirrors the trellis NSQ output history into the legacy
// lpcState / ltpState / prevGainQ16 fields. Downstream analysis that predates
// the delayed-decision NSQ (gain & pitch estimation, currentFrameOutputRMS,
// frame-state snapshot/restore) still reads those fields, so they must reflect
// what the trellis actually produced to keep enc/dec state continuity.
func (e *Encoder) syncLegacyNSQState() {
	ltpMemLen := len(e.ltpState)
	if ltpMemLen > 0 && len(e.nsq.xq) >= ltpMemLen {
		// After silkNSQDelDec shifts e.nsq.xq left by frameSize, the first
		// ltpMemLen int16 samples hold the most recent reconstructed output.
		for i := 0; i < ltpMemLen; i++ {
			e.ltpState[i] = int32(e.nsq.xq[i])
		}
	}
	if len(e.lpcState) == silkMaxLPCOrder {
		copy(e.lpcState, e.nsq.sLPCQ14[:silkMaxLPCOrder])
	}
	e.prevGainQ16 = e.nsq.prevGainQ16
}

// syncTrellisNSQState mirrors the legacy/homebrew NSQ reconstruction into the
// delayed-decision state. Unvoiced and inactive frames use the homebrew NSQ,
// while voiced frames use the trellis; without this reverse handoff an
// unvoiced-to-voiced transition re-whitens zero/stale trellis history even
// though the decoder uses the actual previous reconstruction.
func (e *Encoder) syncTrellisNSQState() {
	ltpMemLen := len(e.ltpState)
	if len(e.nsq.xq) != ltpMemLen+e.frameSize {
		e.nsq = newSilkNSQState(e.frameSize, ltpMemLen)
	}
	for i := 0; i < ltpMemLen; i++ {
		e.nsq.xq[i] = clamp16(e.ltpState[i])
	}
	for i := ltpMemLen; i < len(e.nsq.xq); i++ {
		e.nsq.xq[i] = 0
	}
	for i := range e.nsq.sLPCQ14 {
		e.nsq.sLPCQ14[i] = 0
	}
	copy(e.nsq.sLPCQ14[:silkMaxLPCOrder], e.lpcState)
	for i := range e.nsq.sLTPShpQ14 {
		e.nsq.sLTPShpQ14[i] = 0
	}
	for i := range e.nsq.sAR2Q14 {
		e.nsq.sAR2Q14[i] = 0
	}
	e.nsq.sLFARShpQ14 = 0
	e.nsq.sDiffShpQ14 = 0
	e.nsq.lagPrev = e.prevPitchLag
	e.nsq.sLTPBufIdx = ltpMemLen
	e.nsq.sLTPShpBufIdx = ltpMemLen
	e.nsq.prevGainQ16 = e.prevGainQ16
	e.nsq.rewhiteFlag = false
}

// nsqWorkBuffers are the delayed-decision NSQ's per-call buffers, cleared on
// every use and reused between calls.
type nsqWorkBuffers struct {
	sLTPQ15        []int32
	sLTP           []int16
	xScQ10         []int32
	delayedGainQ10 []int32
}

// zeroedInt16 is zeroedInt32 for int16 buffers.
func zeroedInt16(buf *[]int16, n int) []int16 {
	if cap(*buf) < n {
		*buf = make([]int16, n)
	} else {
		*buf = (*buf)[:n]
		clear(*buf)
	}
	return *buf
}

// nsqLess returns 1 if a < b and 0 otherwise, without a branch.
func nsqLess(a, b int32) int32 {
	var r int32
	if a < b {
		r = 1
	}
	return r
}
