package silk

// Prefill is silk_Encode with prefillFlag set: 10 ms of input at the
// encoder's sample rate (interleaved L/R for a stereo stream, mono
// otherwise) primes a freshly initialised encoder without coding anything —
// opus_encode_native runs it on a CELT-only -> SILK/hybrid switch so the
// first coded frame has an input history. Like libopus it advances the
// front-end delay line, runs the VAD (and the mid/side analysis of a stereo
// stream), places the samples at the end of the x_buf history and counts
// the frame for the NSQ seed. The rate control and coding state are
// untouched; the LBRR setup runs (see below). bitrate is the frame's SILK bitrate (the stereo analysis
// reads it as the prefill's target rate).
func (e *Encoder) Prefill(pcm []float64) {
	e.controlHeld = false
	// silk_Encode's prefill always runs one 10 ms frame (payloadSize_ms =
	// 10), whatever the packet's frame duration.
	n := e.sampleRate / 100
	if n <= 0 {
		return
	}
	// silk_Encode clears allowBandwidthSwitch before every frame and only
	// recomputes it after a coded one, so a prefill leaves it cleared.
	e.allowBandwidthSwitch = false
	stereo := e.channels == 2 && e.streamChannels == 2 && e.side != nil
	if stereo {
		if len(pcm) < 2*n {
			return
		}
		fsKHz := e.sampleRate / 1000
		if e.prevStreamChannels == 1 {
			// silk_Encode initialises the side channel for the mono ->
			// stereo switch before the prefill reset (which restores the
			// saved sLP into every channel) and before silk_control_encoder
			// sets up LBRR and inDTX (enc_API.c:189-274).
			lp := e.side.lp
			e.enterStereoStream()
			e.side.lp = lp
		}
		e.beginDTXPacket()
		// The prefill silk_Encode call runs silk_control_encoder (its
		// controlled_since_last_payload was cleared by silk_init_encoder), and
		// with it silk_setup_LBRR on every internal channel: LBRR_enabled
		// becomes LBRR_coded, so the next coded packet sees
		// LBRR_in_previous_packet set.
		e.setupLBRR()
		e.side.setupLBRR()
		l := make([]float64, n)
		r := make([]float64, n)
		for i := 0; i < n; i++ {
			l[i] = pcm[2*i]
			r[i] = pcm[2*i+1]
		}
		left := floatFrameToInt16(e.frontEndFrame(l, false))
		right := floatFrameToInt16(e.side.frontEndFrame(r, false))
		// TargetRate_bps of the 10 ms prefill: the bitrate less the bit
		// reservoir excess (no LBRR share), clamped to [5000, bitrate].
		total := silkLimit(e.bitrate-e.nBitsExceeded*1000/silkBitReservoirDecayTimeMs, e.bitrate, 5000)
		predBefore := e.stereoState.predPrevQ13
		ms := e.stereoState.lrToMS(left, right, fsKHz, n, int32(total), e.speechActivityQ8, e.toMono)
		e.lastPrefillStereo = StereoFrameTrace{Ix: ms.ix, MidOnly: ms.midOnly, Rates: ms.midSideRates, TotalRate: total,
			WidthPrev: e.stereoState.widthPrevQ14, SmthWidth: e.stereoState.smthWidthQ14, PredPrev: e.stereoState.predPrevQ13,
			PrevDecodeOnlyMiddle: e.prevOnlyMiddle, PrevSpeechActQ8: e.speechActivityQ8}
		e.lastPrefillStereo.Tell = [2]int{int(predBefore[0]), int(predBefore[1])}
		mid := int16FrameToFloat(ms.mid)
		side := int16FrameToFloat(ms.side)
		if !ms.midOnly {
			if e.prevOnlyMiddle {
				e.side.resetForSideReactivation()
			}
			e.side.prefillFrame(side)
		}
		e.side.recordInputBuf(right, side)
		e.prefillFrame(mid)
		e.prevOnlyMiddle = ms.midOnly
		e.prevStreamChannels = 2
		return
	}
	if len(pcm) < n {
		return
	}
	if e.channels == 2 && e.prevStreamChannels == 2 {
		// A stereo -> mono switch on the prefill call: the mono line starts
		// with the buffered sMid[1] sample, as for a coded first mono frame.
		e.enterMonoStream()
	}
	e.beginDTXPacket()
	e.setupLBRR()
	framePCM := e.frontEndFrame(pcm[:n], true)
	if e.channels == 2 {
		e.trackMonoStreamHistory(framePCM)
	}
	e.prefillFrame(framePCM)
	if e.channels == 2 {
		e.prevStreamChannels = 1
	}
}

// prefillFrame runs the VAD on one channel's 10 ms prefill frame and writes
// it to the end of the x_buf history: silk_encode_frame_FLP copies the frame
// behind the look-ahead (with the anti-denormal offsets) and shifts the
// buffer by the frame length before returning without coding, so the 10 ms
// end up right before the look-ahead of the next frame.
func (e *Encoder) prefillFrame(frame []float64) {
	n := len(frame)
	res := e.silkVADGetSAQ8N(frame, n)
	e.lowerVADForOpusActivity(&res)
	e.installVAD(res)
	// The VAD's DTX bookkeeping (silk_encode_do_VAD).
	e.updateDTXFlags(res.speechActivityQ8)
	e.lpFilterFrame(frame)
	ltpMem := e.ltpMemLength()
	la := e.laShapeLength()
	e.syncXBuf()
	e.pitchHist = e.xBuf[:ltpMem]
	end := ltpMem + la
	copy(e.xBuf[end:end+n], frame)
	for i, v := range frame {
		s := float32(v * 32768)
		e.xBuf32[end+i] = s
		e.xBuf16[end+i] = silkFloat2Int16Even(float64(s))
	}
	step := n >> 3
	for i := 0; i < 8; i++ {
		idx := end + i*step
		v := e.xBuf32[idx] + float32(float32(1-(i&2))*1e-6)
		e.xBuf32[idx] = v
		e.xBuf[idx] = float64(v) / 32768
	}
	copy(e.xBuf[:end], e.xBuf[n:n+end])
	copy(e.xBuf32[:end], e.xBuf32[n:n+end])
	copy(e.xBuf16[:end], e.xBuf16[n:n+end])
	e.frameCounter++
}

// LastPrefillStereoTrace returns the stereo analysis of the last prefill
// (Tell carries the predictor state before it).
func (e *Encoder) LastPrefillStereoTrace() StereoFrameTrace { return e.lastPrefillStereo }

// installVAD makes a VAD result the encoder's current speech activity,
// input tilt and quality (the fields silk_VAD_GetSA_Q8 writes to the state).
func (e *Encoder) installVAD(res silkVADResult) {
	e.speechActivity = res.speechActivity
	e.inputTilt = res.inputTilt
	e.speechActivityQ8 = res.speechActivityQ8
	e.inputTiltQ15 = res.inputTiltQ15
	e.inputQuality = res.inputQuality
	e.inputQualityB = res.inputQualityBand
	e.inputQualityBandQ15 = res.inputQualityBandQ15
}

// CarryPacketState copies the state silk_Encode keeps across a prefill 2
// re-initialisation (silk_init_encoder resets the per-channel states only):
// the stereo state, the bit reservoir, the LBRR usage average, the previous
// internal channel count, the bandwidth switch bookkeeping, the transition
// low-pass state and the mono input history sample.
func (e *Encoder) CarryPacketState(src *Encoder) {
	if src == nil || src == e {
		return
	}
	e.stereoState = src.stereoState
	e.prevOnlyMiddle = src.prevOnlyMiddle
	e.nBitsExceeded = src.nBitsExceeded
	e.nBitsUsedLBRR = src.nBitsUsedLBRR
	e.prevStreamChannels = src.prevStreamChannels
	e.timeSinceSwitchAllowedMs = src.timeSinceSwitchAllowedMs
	e.allowBandwidthSwitch = src.allowBandwidthSwitch
	e.lp = src.lp
	e.CarryCallSettings(src)
	if e.channels == 2 && e.streamChannels == 2 && e.side != nil {
		// prefill 2 restores the mid channel's sLP into every internal
		// channel.
		e.side.lp = src.lp
	}
	// The re-initialised channel starts from a fresh input resampler (the
	// front end's delay line); a mono stream still codes from inputBuf + 1,
	// and inputBuf[1] is sStereo.sMid[1], which the re-init keeps: the
	// oldest sample of the old line.
	mono := e.channels == 1 || e.streamChannels == 1
	e.encInputDelay = make([]int16, e.frontEndDelay(mono))
	if mono && len(e.encInputDelay) > 0 {
		if e.channels == 2 && src.prevStreamChannels == 2 {
			e.encInputDelay[0] = src.stereoState.sMid[1]
		} else if len(src.encInputDelay) > 0 {
			e.encInputDelay[0] = src.encInputDelay[0]
		}
	}
	// On a stereo -> mono prefill at equal rate, only the mid channel is
	// re-initialised; the side channel keeps its equal-rate resampler delay.
	if e.channels == 2 && e.streamChannels == 1 && src.prevStreamChannels == 2 && e.side != nil && src.side != nil && e.sampleRate == src.sampleRate {
		e.side.encInputDelay = append([]int16(nil), src.side.encInputDelay...)
	}
}
