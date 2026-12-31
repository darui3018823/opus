package silk

import (
	"math"
	"testing"

	"github.com/darui3018823/opus/internal/entcode"
)

func TestSILKPLCEdgeCasesAndCNGLargeGain(t *testing.T) {
	// 1. plcConceal must clear stale prevLPCQ12 when d.firstFrame is true
	// (e.g., after applySetFsReset on a rate/side-channel restart).
	dFirst, err := NewDecoder(16000, 1)
	if err != nil {
		t.Fatal(err)
	}
	dFirst.firstFrame = true
	dFirst.plc.prevLPCQ12[0] = 3000
	_, _ = dFirst.plcConceal()
	if dFirst.plc.prevLPCQ12[0] != 0 {
		t.Fatalf("plcConceal did not clear prevLPCQ12 on firstFrame: got %d, want 0", dFirst.plc.prevLPCQ12[0])
	}

	// 2. plcConceal must pick the lower-energy subframe for randPtr, not the louder one.
	dEnergy, err := NewDecoder(16000, 1)
	if err != nil {
		t.Fatal(err)
	}
	dEnergy.firstFrame = false
	dEnergy.prevSignalType = SignalTypeUnvoiced
	dEnergy.lossCnt = 1
	dEnergy.plc.nbSubfr = 4
	dEnergy.plc.subfrLength = 80
	dEnergy.plc.prevGainQ16 = [2]int32{1 << 16, 1 << 16}
	dEnergy.plc.randScaleQ14 = 1 << 14
	// Fill quiet region [112:240] (subframe 2 + preceding window) with small Q14 excitation,
	// and subframe 3 [240:320] with large Q14 excitation.
	for i := 112; i < 240; i++ {
		dEnergy.excQ14[i] = 100 << 14
	}
	for i := 240; i < 320; i++ {
		dEnergy.excQ14[i] = 10000 << 14
	}
	frameQuiet, _ := dEnergy.plcConceal()
	var peak int32
	for _, s := range frameQuiet {
		v := int32(s)
		if v < 0 {
			v = -v
		}
		if v > peak {
			peak = v
		}
	}
	if peak > 1000 {
		t.Fatalf("plcConceal picked loud subframe instead of quiet subframe: peak=%d, want <= 1000", peak)
	}

	// 3. First lost voiced frame must enforce the 0.2 (3277) randScaleQ14 floor
	// even when sum(bQ14) >= 1<<14.
	dFloor, err := NewDecoder(16000, 1)
	if err != nil {
		t.Fatal(err)
	}
	dFloor.firstFrame = false
	dFloor.lossCnt = 0
	dFloor.prevSignalType = SignalTypeVoiced
	dFloor.plc.ltpCoefQ14 = [5]int16{0, 0, 16384, 0, 0}
	dFloor.plc.prevLTPScaleQ14 = 16384
	dFloor.plc.prevGainQ16 = [2]int32{1 << 16, 1 << 16}
	_, _ = dFloor.plcConceal()
	if dFloor.plc.randScaleQ14 < 2000 {
		t.Fatalf("voiced first-loss randScaleQ14 = %d, want >= 2000 (0.2 floor attenuated over 4 subframes)", dFloor.plc.randScaleQ14)
	}

	// 4. plcGlueFrames applies 4x steeper fade-in slope so gain reaches unity by 1/4 frame.
	dGlue, err := NewDecoder(16000, 1)
	if err != nil {
		t.Fatal(err)
	}
	dGlue.lossCnt = 0
	dGlue.plc.lastFrameLost = true
	dGlue.plc.concEnergy = 0
	dGlue.plc.concEnergyShift = 0
	glueFrame := make([]int16, 320)
	for i := range glueFrame {
		glueFrame[i] = 10000
	}
	dGlue.plcGlueFrames(glueFrame)
	if glueFrame[0] != 0 {
		t.Fatalf("plcGlueFrames sample 0 = %d, want 0", glueFrame[0])
	}
	// With 4x slope (slopeQ16 = (65536/320)<<2 = 816), gain crosses 65536 at sample 81.
	if glueFrame[85] != 10000 {
		t.Fatalf("plcGlueFrames sample 85 = %d, want 10000 (4x onset slope)", glueFrame[85])
	}

	// 5. cngProcess large-gain branch (smthGainQ16 > 1<<23) must use SMULTT to avoid int32 overflow.
	dCNG, err := NewDecoder(16000, 1)
	if err != nil {
		t.Fatal(err)
	}
	dCNG.lossCnt = 1
	dCNG.plc.randScaleQ14 = 0
	dCNG.plc.prevGainQ16[1] = 1 << 16
	dCNG.cng.smthGainQ16 = 1 << 24 // > 1<<23: SMULWW(1<<24, 1<<24) overflows int32 to 0
	for i := range dCNG.cng.excBufQ14 {
		dCNG.cng.excBufQ14[i] = 1000
	}
	cngFrame := make([]int16, 320)
	dCNG.cngProcess(nil, cngFrame)
	nonZero := 0
	for _, s := range cngFrame {
		if s != 0 {
			nonZero++
		}
	}
	if nonZero == 0 {
		t.Fatalf("cngProcess produced all zeros for large smthGainQ16 (overflow in gain scaling)")
	}

	// 6. silkSumSqrShift must include the final element of an odd-length input.
	nrg, shft := silkSumSqrShift([]int16{0, 0, 100})
	if nrg != 10000 || shft != 0 {
		t.Fatalf("silkSumSqrShift([0,0,100]) = (%d, %d), want (10000, 0)", nrg, shft)
	}
}

func TestSILKLBRREdgeCases(t *testing.T) {
	// 1. setupLBRR must clamp lbrrGainIncreases at >= 3 for high packet loss.
	enc, err := NewEncoder(16000, 1)
	if err != nil {
		t.Fatal(err)
	}
	enc.SetInbandFEC(true)
	enc.SetPacketLossPerc(50)
	enc.setupLBRR() // first packet -> 7
	enc.setupLBRR() // steady state -> max(7 - 50*0.2, 3) = 3
	if enc.lbrrGainIncreases != 3 {
		t.Fatalf("setupLBRR at 50%% loss: lbrrGainIncreases = %d, want 3", enc.lbrrGainIncreases)
	}

	// 2. generateLBRRFrame must clamp gainSymbols[0] + lbrrGainIncreases to NLevelsQGain-1.
	enc.speechActivityQ8 = 200
	enc.lbrrGainIncreases = 7
	enc.beginLBRRPacket()
	nlsfQ15 := make([]int16, enc.lpcOrder)
	for i := range nlsfQ15 {
		nlsfQ15[i] = int16((i + 1) * 32768 / (enc.lpcOrder + 1))
	}
	nlsf := nlsfAnalysis{
		nlsfQ15:      nlsfQ15,
		lpcQ12:       nlsfToLPCLibopus(nlsfQ15, enc.lpcOrder),
		interpFactor: 4,
	}
	preFrame := enc.snapshotFrameState()
	enc.generateLBRRFrame(
		make([]float64, enc.frameSize),
		SignalTypeUnvoiced, 0,
		[]int{NLevelsQGain - 2, 4, 4, 4},
		10, false, nlsf,
		make([]int, enc.nSubframes),
		make([][5]int16, enc.nSubframes),
		silkLTPScalesTable[0], 0, 1.0, preFrame,
	)
	if len(enc.curLBRR) != 1 || !enc.curLBRR[0].present {
		t.Fatalf("expected 1 present LBRR frame, got %+v", enc.curLBRR)
	}
	if got := enc.curLBRR[0].gainSymbols[0]; got != NLevelsQGain-1 {
		t.Fatalf("LBRR bumped gainSymbols[0] = %d, want %d", got, NLevelsQGain-1)
	}

	// 3. encodeLagIndex must use delta coding at exact boundaries -8 and +11.
	const prevLag = 20
	for _, delta := range []int{-8, 11} {
		re := entcode.NewEncoder(16)
		encodeLagIndex(re, 16, prevLag+delta, true, prevLag)
		re.Flush()
		rd := entcode.NewDecoder(re.Bytes())
		sym := rd.DecodeIcdf(silkPitchDeltaICDF[:], 8)
		if sym != delta+9 {
			t.Fatalf("encodeLagIndex delta=%d encoded symbol %d, want %d (delta coding, not escape 0)", delta, sym, delta+9)
		}
	}
}

func TestSILKStereoPred10msOverheadAndSilentSideHold(t *testing.T) {
	// 1. 10 ms stereo frames subtract 1200 bps overhead (not 600 bps).
	const (
		fsKHz      = 16
		frameLen10 = 10 * fsKHz
		totalRate  = 32000
	)
	var st stereoEncState
	st.reset()
	left := make([]int16, frameLen10)
	right := make([]int16, frameLen10)
	for i := 0; i < frameLen10; i++ {
		tm := float64(i) / (fsKHz * 1000)
		left[i] = int16(12000 * math.Sin(2*math.Pi*200*tm))
		right[i] = int16(12000 * math.Sin(2*math.Pi*370*tm+0.5))
	}
	res := st.lrToMS(left, right, fsKHz, frameLen10, totalRate, 255, false)
	if got := res.midSideRates[0] + res.midSideRates[1]; got != totalRate-1200 {
		t.Fatalf("10ms stereo mid+side rate = %d, want %d (total - 1200)", got, totalRate-1200)
	}

	// 2. When transitioning to panned-mono at low rate on 10 ms frames, midOnly must
	// remain false until silentSideLen >= silkLAShapeMs*fsKHz (80 samples at 16 kHz).
	st.reset()
	st.widthPrevQ14 = 0
	st.smthWidthQ14 = 0
	st.silentSideLen = 0
	// Frame 1: silentSideLen increases by frameLen10 - 8*16 = 32 (< 80) -> midOnly must stay false.
	res1 := st.lrToMS(left, left, fsKHz, frameLen10, 10000, 255, false)
	if res1.midOnly {
		t.Fatalf("10ms frame 1 prematurely set midOnly=true (silentSideLen=%d < %d)", st.silentSideLen, silkLAShapeMs*fsKHz)
	}
}

func TestSILKPulseEncodeNLShifts10RoundTrip(t *testing.T) {
	// A pulse of magnitude 8192 requires nLShifts == 10 (8192 >> 10 == 8,
	// fitting p1 <= 8 while 8192 >> 9 == 16 > 8), exercising the offset=1 entry
	// of silkPulsesPerBlockICDF[nRateLevels-1].
	e := &Encoder{frameSize: 16}
	d, err := NewDecoder(16000, 1)
	if err != nil {
		t.Fatal(err)
	}
	pulses := make([]int16, 16)
	pulses[0] = 8192
	enc := entcode.NewEncoder(256)
	e.encodePulses(enc, pulses, SignalTypeUnvoiced, 0)
	if len(e.pulseBlocks) != 1 || e.pulseBlocks[0].nLShifts != 10 {
		t.Fatalf("unexpected nLShifts: blocks=%+v", e.pulseBlocks)
	}
	encRng := enc.GetRng()
	enc.Flush()

	dec := entcode.NewDecoder(enc.Bytes())
	got := d.decodePulses(dec, SignalTypeUnvoiced, 0, 16)
	if got[0] != 8192 || dec.GetRng() != encRng {
		t.Fatalf("nLShifts==10 roundtrip mismatch: got[0]=%d rng=%08x, want 8192 / %08x",
			got[0], dec.GetRng(), encRng)
	}
}

func TestSILKDecoderGainClampPostLossBWELog2LinNLSFAndStereoNoLTP(t *testing.T) {
	// 1. silkLog2Lin exact saturation boundary at 3967.
	if got := silkLog2Lin(3967); got != math.MaxInt32 {
		t.Fatalf("silkLog2Lin(3967) = %d, want MaxInt32 (%d)", got, math.MaxInt32)
	}

	// 2. silkNLSFStabilize fallback sort after 20 iterations on severely reversed NLSFs.
	cb := getNLSFCB(16)
	reversed := make([]int16, 16)
	for i := range reversed {
		reversed[i] = int16(32000 - i*2000)
	}
	silkNLSFStabilize(reversed, cb.deltaMinQ15, 16)
	if reversed[0] < cb.deltaMinQ15[0] {
		t.Fatalf("stabilized NLSF[0]=%d < deltaMin[0]=%d", reversed[0], cb.deltaMinQ15[0])
	}
	for i := 1; i < 16; i++ {
		if reversed[i]-reversed[i-1] < cb.deltaMinQ15[i] {
			t.Fatalf("stabilized NLSF[%d]-NLSF[%d] = %d < deltaMin[%d]=%d (full=%v)",
				i, i-1, reversed[i]-reversed[i-1], i, cb.deltaMinQ15[i], reversed)
		}
	}

	// Build a minimal valid mono SILK packet with independent gain index 0.
	buildMonoPacket := func(gain0 int) []byte {
		re := entcode.NewEncoder(64)
		re.EncodeBitLogp(true, 1)  // VAD=1
		re.EncodeBitLogp(false, 1) // LBRR=0
		// TypeOffset: VAD=1 -> unvoiced/low = sym 0
		re.EncodeIcdf(0, silkTypeOffsetVADICDF[:], 8)
		// Independent gain0 (MSBs + 3 LSBs), then 3 delta-0 subframes (sym 4).
		re.EncodeIcdf(gain0>>3, silkGainICDF[SignalTypeUnvoiced][:], 8)
		re.EncodeIcdf(gain0&7, silkUniform8ICDF[:], 8)
		for sf := 1; sf < 4; sf++ {
			re.EncodeIcdf(4, silkDeltaGainICDF[:], 8)
		}
		// Stage-1 NLSF index 0, all zero residuals, interpFactor=4.
		cb16 := getNLSFCB(16)
		re.EncodeIcdf(0, cb16.cb1ICDF[:cb16.nEntries], 8)
		ecIx, _ := nlsfUnpack(cb16, 0)
		for i := 0; i < 16; i++ {
			re.EncodeIcdf(4, cb16.cb2ICDF[ecIx[i]:ecIx[i]+9], 8)
		}
		re.EncodeIcdf(4, silkNLSFInterpFactorICDF[:], 8)
		// Seed 0, zero pulses.
		re.EncodeIcdf(0, silkUniform4ICDF[:], 8)
		e := &Encoder{frameSize: 320}
		e.encodePulses(re, make([]int16, 320), SignalTypeUnvoiced, 0)
		re.Flush()
		return re.Bytes()
	}

	// 3. Independent frame must clamp downward gain jump to at most 16 steps.
	pktGain0 := buildMonoPacket(0)
	dClamp, err := NewDecoder(16000, 1)
	if err != nil {
		t.Fatal(err)
	}
	dClamp.prevGainIndex = 40
	dClamp.trace = &decodeTrace{}
	if _, err := dClamp.Decode(pktGain0); err != nil {
		t.Fatal(err)
	}
	if got := dClamp.trace.Frames[0].AbsGainIndices[0]; got != 24 {
		t.Fatalf("independent gain clamp: AbsGainIndices[0] = %d, want 24 (40 - 16)", got)
	}

	// 4. First good frame after loss (lossCnt > 0) must apply post-loss LPC BWE.
	dClean, err := NewDecoder(16000, 1)
	if err != nil {
		t.Fatal(err)
	}
	dPostLoss, err := NewDecoder(16000, 1)
	if err != nil {
		t.Fatal(err)
	}
	dClean.trace = &decodeTrace{}
	dPostLoss.trace = &decodeTrace{}
	dPostLoss.lossCnt = 1
	if _, err := dClean.Decode(pktGain0); err != nil {
		t.Fatal(err)
	}
	if _, err := dPostLoss.Decode(pktGain0); err != nil {
		t.Fatal(err)
	}
	wantBWE := append([]int16(nil), dClean.trace.Frames[0].PredCoef1Q12...)
	silkBwexpander16(wantBWE, len(wantBWE), bweAfterLossQ16)
	gotBWE := dPostLoss.trace.Frames[0].PredCoef1Q12
	differFromClean := false
	for i := range wantBWE {
		if gotBWE[i] != wantBWE[i] {
			t.Fatalf("post-loss BWE LPC[%d] = %d, want %d (clean=%d)", i, gotBWE[i], wantBWE[i], dClean.trace.Frames[0].PredCoef1Q12[i])
		}
		if gotBWE[i] != dClean.trace.Frames[0].PredCoef1Q12[i] {
			differFromClean = true
		}
	}
	if !differFromClean {
		t.Fatalf("post-loss BWE produced identical LPCs to clean decode")
	}

	// 5. Multi-frame stereo packet: side channel after a mid-only frame must be
	// decoded with CODE_INDEPENDENTLY_NO_LTP_SCALING (no LTP scale symbol).
	cb16 := getNLSFCB(16)
	ecIx, _ := nlsfUnpack(cb16, 0)
	re := entcode.NewEncoder(256)
	// Header: mid VADs [1, 1], mid LBRR=0; side VADs [0, 1], side LBRR=0.
	re.EncodeBitLogp(true, 1)
	re.EncodeBitLogp(true, 1)
	re.EncodeBitLogp(false, 1)
	re.EncodeBitLogp(false, 1)
	re.EncodeBitLogp(true, 1)
	re.EncodeBitLogp(false, 1)

	writeFrame := func(voiced, conditional, writeLTPScale bool) {
		if voiced {
			re.EncodeIcdf(2, silkTypeOffsetVADICDF[:], 8) // voiced/low
		} else {
			re.EncodeIcdf(0, silkTypeOffsetVADICDF[:], 8) // unvoiced/low
		}
		sigType := SignalTypeUnvoiced
		if voiced {
			sigType = SignalTypeVoiced
		}
		if conditional {
			re.EncodeIcdf(4, silkDeltaGainICDF[:], 8)
		} else {
			re.EncodeIcdf(2, silkGainICDF[sigType][:], 8)
			re.EncodeIcdf(0, silkUniform8ICDF[:], 8)
		}
		for sf := 1; sf < 4; sf++ {
			re.EncodeIcdf(4, silkDeltaGainICDF[:], 8)
		}
		cb1Off := (sigType >> 1) * cb16.nEntries
		re.EncodeIcdf(0, cb16.cb1ICDF[cb1Off:cb1Off+cb16.nEntries], 8)
		for i := 0; i < 16; i++ {
			re.EncodeIcdf(4, cb16.cb2ICDF[ecIx[i]:ecIx[i]+9], 8)
		}
		re.EncodeIcdf(4, silkNLSFInterpFactorICDF[:], 8)
		if voiced {
			encodeLagIndex(re, 16, 40, false, 0)
			re.EncodeIcdf(0, silkPitchContourICDF[:], 8)
			re.EncodeIcdf(0, silkLTPPerIndexICDF[:], 8)
			for sf := 0; sf < 4; sf++ {
				re.EncodeIcdf(0, silkLTPGainICDF0[:], 8)
			}
			if writeLTPScale {
				re.EncodeIcdf(0, silkLTPScaleICDF[:], 8)
			}
		}
		re.EncodeIcdf(0, silkUniform4ICDF[:], 8)
		e := &Encoder{frameSize: 320}
		e.encodePulses(re, make([]int16, 320), sigType, 0)
	}

	// Frame 0: stereo pred + decodeOnlyMiddle=true (since side VAD==0), mid frame only.
	var zeroPred [2]int32
	ix := silkStereoQuantPred(&zeroPred)
	encodeStereoPred(re, ix)
	re.EncodeIcdf(1, silkStereoOnlyCodeMidICDF[:], 8) // decodeOnlyMiddle = true
	writeFrame(false, false, false)

	// Frame 1: stereo pred (side VAD==1, so no onlyCodeMid symbol), mid conditional,
	// side independent voiced WITHOUT LTP scale symbol (CODE_INDEPENDENTLY_NO_LTP_SCALING).
	encodeStereoPred(re, ix)
	writeFrame(false, true, false)
	writeFrame(true, false, false) // writeLTPScale = false!

	encRng := re.GetRng()
	re.Flush()

	dStereo, err := NewDecoder(16000, 2)
	if err != nil {
		t.Fatal(err)
	}
	decStereo := entcode.NewDecoder(re.Bytes())
	if _, err := dStereo.DecodeMultiWithDecoder(decStereo, 2); err != nil {
		t.Fatalf("DecodeMultiWithDecoder stereo mid-only->voiced side: %v", err)
	}
	if dStereo.LastFinalRange() != encRng {
		t.Fatalf("stereo mid-only->voiced side range mismatch: dec=%08x, enc=%08x (noLTPScaling desync)",
			dStereo.LastFinalRange(), encRng)
	}
}

func TestSILKLPVariableCutoffHPTargetRateAndVAD(t *testing.T) {
	// 1. lpInterpolateFilterTaps with facQ16 in [16384, 32768) must interpolate
	// strictly between ind and ind+1, not extrapolate past ind+1.
	b, _ := lpInterpolateFilterTaps(0, 24576)
	if b[0] <= silkTransitionLPBQ28[1][0] || b[0] >= silkTransitionLPBQ28[0][0] {
		t.Fatalf("lpInterpolateFilterTaps(0, 24576) b[0]=%d outside (%d, %d)",
			b[0], silkTransitionLPBQ28[1][0], silkTransitionLPBQ28[0][0])
	}

	// 2. ControlAudioBandwidth must reduce maxBits by 5/(payloadMs+5) when switchReady.
	encLP, err := NewEncoder(16000, 1)
	if err != nil {
		t.Fatal(err)
	}
	encLP.maxBits = 1000
	encLP.allowBandwidthSwitch = true
	encLP.lp.Mode = -2
	encLP.lp.TransitionFrameNo = 0
	_, ready := encLP.ControlAudioBandwidth(12000, false, 20)
	if !ready {
		t.Fatalf("expected switchReady=true")
	}
	if encLP.maxBits != 800 {
		t.Fatalf("ControlAudioBandwidth maxBits = %d, want 800 (1000 - 1000*5/25)", encLP.maxBits)
	}

	// 3. hpVariableCutoff must multiply negative deltaFreqQ7 by 3 (not 2).
	encHP, err := NewEncoder(16000, 1)
	if err != nil {
		t.Fatal(err)
	}
	encHP.prevSignalType = SignalTypeVoiced
	encHP.prevLagForPitch = 188 // ~85.1 Hz
	encHP.speechActivityQ8 = 255
	encHP.inputQualityBandQ15[0] = 0
	startSmth := silkLin2Log(90) << 8
	encHP.variableHPSmth1Q15 = startSmth
	encHP.hpVariableCutoff()
	pitchFreqLogQ7 := silkLin2Log((16000<<16)/188) - (16 << 7)
	deltaFreqQ7 := (pitchFreqLogQ7 - startSmth>>8) * 3
	wantSmth := silkSMLAWB(startSmth, silkSMULBB(255, deltaFreqQ7), variableHPSmthCoef1Q16)
	if encHP.variableHPSmth1Q15 != wantSmth {
		t.Fatalf("hpVariableCutoff downward pitch = %d, want %d (3x downward delta)", encHP.variableHPSmth1Q15, wantSmth)
	}

	// 4. updateLBRRUsage threshold at 10 bits.
	encRate, err := NewEncoder(16000, 1)
	if err != nil {
		t.Fatal(err)
	}
	encRate.updateLBRRUsage(25)
	if encRate.nBitsUsedLBRR != 25 {
		t.Fatalf("updateLBRRUsage(25) = %d, want 25", encRate.nBitsUsedLBRR)
	}
	encRate.updateLBRRUsage(9)
	if encRate.nBitsUsedLBRR != 0 {
		t.Fatalf("updateLBRRUsage(9) = %d, want 0", encRate.nBitsUsedLBRR)
	}

	// 5. finishPacketBitReservoir must clamp nBitsExceeded at 10000.
	encRate.bitrate = 10000
	encRate.frameMs = 20
	encRate.nBitsExceeded = 9000
	encRate.finishPacketBitReservoir(1, 2000*8)
	if encRate.nBitsExceeded != 10000 {
		t.Fatalf("finishPacketBitReservoir nBitsExceeded = %d, want 10000", encRate.nBitsExceeded)
	}

	// 6. silkSigmQ15 saturation bounds.
	if got := silkSigmQ15(-200); got != 0 {
		t.Fatalf("silkSigmQ15(-200) = %d, want 0", got)
	}
	if got := silkSigmQ15(-192); got != 0 {
		t.Fatalf("silkSigmQ15(-192) = %d, want 0", got)
	}
	if got := silkSigmQ15(192); got != 32767 {
		t.Fatalf("silkSigmQ15(192) = %d, want 32767", got)
	}
}
