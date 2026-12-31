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
	shape *silkNoiseShapeAnalysis,
	gainsQ16 [silkMaxNBSubframes]int32,
	pitchL [silkMaxNBSubframes]int,
	lambdaQ10 int32,
	ltpScaleQ14 int16,
	signalType, quantOffsetType int,
	seed int32,
) []int16 {
	// The pulses are copied by every caller that keeps them past the next
	// NSQ run (the rate loop's "lower" snapshot, LBRR, traces).
	pulses := growInt16Slice(e.frameScratch.nsqPulses, e.frameSize)
	e.frameScratch.nsqPulses = pulses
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
	voiced := signalType == SignalTypeVoiced
	var sLTPQ15 []int32
	if voiced {
		sLTPQ15 = zeroedInt32(&e.nsqScratch.sLTPQ15, ltpMemLen+e.frameSize)
	} else {
		if cap(e.nsqScratch.sLTPQ15) < ltpMemLen+e.frameSize {
			e.nsqScratch.sLTPQ15 = make([]int32, ltpMemLen+e.frameSize)
		}
		sLTPQ15 = e.nsqScratch.sLTPQ15[:ltpMemLen+e.frameSize]
	}
	sLTP := growInt16Slice(e.nsqScratch.sLTP, ltpMemLen+e.frameSize)
	e.nsqScratch.sLTP = sLTP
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
	from, first := e.resumeNSQ(&gainsQ16, lambdaQ10, offsetQ10, pulses, sLTPQ15)
	if from != nil {
		q.Restore(&from.plain)
	}
	bQ14 := &e.nsqScratch.bQ14
	call := &e.nsqScratch.plainCall
	for sf := first; sf < e.nSubframes; sf++ {
		aQ12 := lpcForSubframe(sf)
		if len(aQ12) < e.lpcOrder {
			tmp := make([]int16, e.lpcOrder)
			copy(tmp, aQ12)
			aQ12 = tmp
		}
		if sf < len(ltpCoefQ14) {
			*bQ14 = ltpCoefQ14[sf]
		} else {
			*bQ14 = [5]int16{}
		}
		harmShapeFIRPackedQ14 := silkRSHIFT32(shape.HarmShapeGain_Q14[sf], 2)
		harmShapeFIRPackedQ14 |= silkLSHIFT32(silkRSHIFT32(shape.HarmShapeGain_Q14[sf], 1), 16)

		e.nsq.rewhiteFlag = false
		if voiced {
			lag = pitchL[sf]
			// Rewhiten with new A coefs: k & (3 - (LSF_interpolation_flag << 1)) == 0.
			if sf == 0 || (interpActive && sf == 2) {
				startIdx := ltpMemLen - lag - e.lpcOrder - 5/2
				if startIdx < 0 {
					startIdx = 0
				}
				filterLen := ltpMemLen - startIdx
				if filterLen > 0 {
					r := e.nsqReuse
					if sf == 0 && r != nil && r.on && r.haveSLTP0 && r.sLTP0Start == startIdx && len(r.sLTP0) == filterLen {
						copy(sLTP[startIdx:startIdx+filterLen], r.sLTP0)
					} else {
						xqOff := sf * subframeLen
						silkLPCAnalysisFilter(sLTP[startIdx:startIdx+filterLen], int16SliceToInt32Into(&e.frameScratch.xq32, e.nsq.xq[startIdx+xqOff:startIdx+xqOff+filterLen]), aQ12, filterLen, e.lpcOrder)
						if sf == 0 && r != nil && r.on {
							r.haveSLTP0 = true
							r.sLTP0Start = startIdx
							r.sLTP0 = append(r.sLTP0[:0], sLTP[startIdx:startIdx+filterLen]...)
						}
					}
				}
				e.nsq.rewhiteFlag = true
				e.nsq.sLTPBufIdx = ltpMemLen
			}
		}

		frameOffset := sf * subframeLen
		if gainAdjQ16, changed := e.silkNSQScaleStates(x16[frameOffset:frameOffset+subframeLen], q.X[:], sLTP, sLTPQ15,
			sf, int32(ltpScaleQ14), gainsQ16, pitchL, signalType, 0); changed {
			q.Scale(gainAdjQ16)
			// The entries past the order need it; the others are replaced at
			// the end of the frame.
			kernels.ScaleQ16(e.nsq.sAR2Q14[:], gainAdjQ16)
		}

		*call = kernels.NSQPlainCall{
			Pulses:  pulses[frameOffset:],
			XQ:      e.nsq.xq[ltpMemLen+frameOffset:],
			ShpQ14:  e.nsq.sLTPShpQ14,
			ShpPos:  e.nsq.sLTPShpBufIdx,
			PredQ15: sLTPQ15,
			PredPos: e.nsq.sLTPBufIdx,
			Voiced:  voiced,
			Lag:     lag,
			BQ14:    bQ14,
			AQ12:    aQ12[:e.lpcOrder],
			ARQ13:   shape.AR_Q13[sf][:shape.ShapingLPCOrder],
			HarmQ14: harmShapeFIRPackedQ14,
			TiltQ14: shape.Tilt_Q14[sf],
			LFQ14:   shape.LF_shp_Q14[sf],
			GainQ10: silkRSHIFT32(gainsQ16[sf], 6),
		}
		q.Run(subframeLen, call)
		q.Next(subframeLen)
		e.nsq.sLTPShpBufIdx += subframeLen
		e.nsq.sLTPBufIdx += subframeLen
		if to := e.saveNSQ(sf+1, &gainsQ16, lambdaQ10, offsetQ10, pulses, sLTPQ15, voiced); to != nil {
			q.Save(&to.plain)
		}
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
	if !e.inFrameLoop {
		e.syncLegacyNSQState()
	}
	return pulses
}
