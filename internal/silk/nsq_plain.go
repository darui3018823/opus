package silk

import "github.com/darui3018823/opus/internal/kernels"

// nsq_plain.go ports silk_NSQ (silk/NSQ.c), the noise shaping quantizer
// without delayed decision that libopus uses when
// nStatesDelayedDecision == 1 and warping_Q16 == 0 (complexity 0 and 1).
// Its arithmetic differs from the single-state delayed-decision quantizer
// in Q-format and rounding, so the pulses are not interchangeable.

// silkNSQPlain runs silk_NSQ over one frame and updates e.nsq like the
// delayed-decision port does; it returns the pulses and leaves the seed
// (silk_NSQ does not change psIndices->Seed) in e.nsqSeed.
func (e *Encoder) silkNSQPlain(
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
	subframeLen := e.frameSize / e.nSubframes
	ltpMemLen := silkLTPMemLengthMs * (e.sampleRate / 1000)
	if len(e.nsq.xq) != ltpMemLen+e.frameSize {
		e.nsq = newSilkNSQState(e.frameSize, ltpMemLen)
	}
	sLTPQ15 := zeroedInt32(&e.nsqScratch.sLTPQ15, ltpMemLen+e.frameSize)
	sLTP := zeroedInt16(&e.nsqScratch.sLTP, ltpMemLen+e.frameSize)
	if e.nsqPlain == nil {
		e.nsqPlain = new(kernels.NSQPlain)
	}
	q := e.nsqPlain
	q.SetQuantizer(offsetQ10, lambdaQ10)
	q.Seed = seed
	// The buffers end with sLPC_Q14 and, newest first, with sDiff_shp_Q14 and
	// sAR2_Q14. The filter of silk_NSQ reads order samples and the last one
	// drops out of sAR2_Q14, so that has order-1 of them.
	past := len(q.SLPC) - len(q.X)
	copy(q.SLPC[past-silkMaxLPCOrder:past], e.nsq.sLPCQ14[:silkMaxLPCOrder])
	q.LFAR, q.Diff[past-1] = e.nsq.sLFARShpQ14, e.nsq.sDiffShpQ14
	for j := range past - 1 {
		q.Diff[past-2-j] = e.nsq.sAR2Q14[j]
	}

	e.nsq.sLTPShpBufIdx = ltpMemLen
	e.nsq.sLTPBufIdx = ltpMemLen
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
			// Rewhiten with new A coefs: k & (3 - (LSF_interpolation_flag << 1)) == 0.
			if sf == 0 || (interpActive && sf == 2) {
				startIdx := ltpMemLen - lag - e.lpcOrder - 5/2
				if startIdx < 0 {
					startIdx = 0
				}
				filterLen := ltpMemLen - startIdx
				if filterLen > 0 {
					xqOff := sf * subframeLen
					silkLPCAnalysisFilter(sLTP[startIdx:startIdx+filterLen], int16SliceToInt32Into(&e.frameScratch.xq32, e.nsq.xq[startIdx+xqOff:startIdx+xqOff+filterLen]), aQ12, filterLen, e.lpcOrder)
				}
				e.nsq.rewhiteFlag = true
				e.nsq.sLTPBufIdx = ltpMemLen
			}
		}

		frameOffset := sf * subframeLen
		e.silkNSQScaleStates(x16[frameOffset:frameOffset+subframeLen], q, sLTP, sLTPQ15,
			sf, int32(ltpScaleQ14), gainsQ16, pitchL, signalType)

		q.Run(subframeLen, &kernels.NSQPlainCall{
			Pulses:  pulses[frameOffset:],
			XQ:      e.nsq.xq[ltpMemLen+frameOffset:],
			ShpQ14:  e.nsq.sLTPShpQ14,
			ShpPos:  e.nsq.sLTPShpBufIdx,
			PredQ15: sLTPQ15,
			PredPos: e.nsq.sLTPBufIdx,
			Voiced:  signalType == SignalTypeVoiced,
			Lag:     lag,
			BQ14:    &bQ14,
			AQ12:    aQ12[:e.lpcOrder],
			ARQ13:   shape.AR_Q13[sf][:shape.ShapingLPCOrder],
			HarmQ14: harmShapeFIRPackedQ14,
			TiltQ14: shape.Tilt_Q14[sf],
			LFQ14:   shape.LF_shp_Q14[sf],
			GainQ10: silkRSHIFT32(gainsQ16[sf], 6),
		})
		q.Next(subframeLen)
		e.nsq.sLTPShpBufIdx += subframeLen
		e.nsq.sLTPBufIdx += subframeLen
	}

	// Update lagPrev for next frame; save quantized speech and noise shaping
	// signals.
	e.nsq.lagPrev = pitchL[e.nSubframes-1]
	copy(e.nsq.sLPCQ14[:silkMaxLPCOrder], q.SLPC[past-silkMaxLPCOrder:past])
	e.nsq.sLFARShpQ14, e.nsq.sDiffShpQ14 = q.LFAR, q.Diff[past-1]
	for j := range shape.ShapingLPCOrder {
		e.nsq.sAR2Q14[j] = q.Diff[past-2-j]
	}
	copy(e.nsq.xq, e.nsq.xq[e.frameSize:])
	copy(e.nsq.sLTPShpQ14, e.nsq.sLTPShpQ14[e.frameSize:])
	e.prevGainQ16 = e.nsq.prevGainQ16
	e.nsqSeed = seed
	e.syncLegacyNSQState()
	return pulses
}

// silkNSQScaleStates ports silk_nsq_scale_states.
func (e *Encoder) silkNSQScaleStates(
	x16 []int16,
	q *kernels.NSQPlain,
	sLTP []int16,
	sLTPQ15 []int32,
	subfr int,
	ltpScaleQ14 int32,
	gainsQ16 [silkMaxNBSubframes]int32,
	pitchL [silkMaxNBSubframes]int,
	signalType int,
) {
	lag := pitchL[subfr]
	gain := gainsQ16[subfr]
	if gain < 1 {
		gain = 1
	}
	invGainQ31 := silkInverse32VarQ(gain, 47)
	// Scale input
	invGainQ26 := silkRShiftRound(int64(invGainQ31), 5)
	for i := range min(len(x16), len(q.X)) {
		q.X[i] = silkSMULWW(int32(x16[i]), invGainQ26)
	}
	// After rewhitening the LTP state is un-scaled, so scale with inv_gain_Q16
	if e.nsq.rewhiteFlag {
		if subfr == 0 {
			// Do LTP downscaling
			invGainQ31 = silkLSHIFT32(silkSMULWB(invGainQ31, int16(ltpScaleQ14)), 2)
		}
		for i := e.nsq.sLTPBufIdx - lag - 5/2; i < e.nsq.sLTPBufIdx; i++ {
			if i >= 0 && i < len(sLTPQ15) && i < len(sLTP) {
				sLTPQ15[i] = silkSMULWB(invGainQ31, sLTP[i])
			}
		}
	}
	// Adjust for changing gain
	if gainsQ16[subfr] != e.nsq.prevGainQ16 {
		gainAdjQ16 := silkDIV32VarQ(e.nsq.prevGainQ16, gainsQ16[subfr], 16)
		// Scale long-term shaping state
		for i := e.nsq.sLTPShpBufIdx - silkLTPMemLengthMs*(e.sampleRate/1000); i < e.nsq.sLTPShpBufIdx; i++ {
			if i >= 0 && i < len(e.nsq.sLTPShpQ14) {
				e.nsq.sLTPShpQ14[i] = silkSMULWW(gainAdjQ16, e.nsq.sLTPShpQ14[i])
			}
		}
		// Scale long-term prediction state
		if signalType == SignalTypeVoiced && !e.nsq.rewhiteFlag {
			for i := e.nsq.sLTPBufIdx - lag - 5/2; i < e.nsq.sLTPBufIdx; i++ {
				if i >= 0 && i < len(sLTPQ15) {
					sLTPQ15[i] = silkSMULWW(gainAdjQ16, sLTPQ15[i])
				}
			}
		}
		q.LFAR = silkSMULWW(gainAdjQ16, q.LFAR)
		// Scale short-term prediction and shaping states
		past := len(q.SLPC) - len(q.X)
		for i := range past {
			q.SLPC[i] = silkSMULWW(gainAdjQ16, q.SLPC[i])
			q.Diff[i] = silkSMULWW(gainAdjQ16, q.Diff[i])
		}
		// For the entries past the order; the others are replaced at the end.
		for i := range e.nsq.sAR2Q14 {
			e.nsq.sAR2Q14[i] = silkSMULWW(gainAdjQ16, e.nsq.sAR2Q14[i])
		}
		// Save inverse gain
		e.nsq.prevGainQ16 = gainsQ16[subfr]
	}
}
