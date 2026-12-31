package celt

import (
	"math"
	"testing"

	"github.com/darui3018823/opus/internal/entcode"
)

func TestOpPVQSearchHugeSumAndNaNGuard(t *testing.T) {
	for _, tc := range []struct {
		name string
		x    []float32
	}{
		{"huge_bin1", []float32{0, 100, 0, 0}},
		{"pos_inf", []float32{0, float32(math.Inf(1)), 0, 0}},
		{"nan", []float32{0, float32(math.NaN()), 0, 0}},
	} {
		iy := make([]int32, 4)
		yy := opPVQSearch(tc.x, iy, 6, 4)
		if iy[0] != 6 || iy[1] != 0 || iy[2] != 0 || iy[3] != 0 || yy != 36 {
			t.Fatalf("%s: iy=%v yy=%v, want [6 0 0 0] yy=36", tc.name, iy, yy)
		}
	}
}

func TestDecodeBandStereoN2SignAndDisableInv(t *testing.T) {
	// 1. N=2 stereo band with 0 < itheta < 16384: orthogonal vector y2 must use
	// y2[0] = -signf*x2[1], y2[1] = signf*x2[0] matching quantBandStereo.
	enc := entcode.NewEncoder(64)
	Xenc := []float32{0.8, 0.6}
	Yenc := []float32{-0.6, 0.8}
	// Normalise both inputs.
	renormaliseVector(Xenc, 2, 1.0)
	renormaliseVector(Yenc, 2, 1.0)
	ectx := &bandCtx{
		i:             0,
		intensity:     21,
		spread:        spreadNormal,
		enc:           enc,
		nbEBands:      1,
		bandE:         []float64{1, 1},
		resynth:       true,
		remainingBits: 64 * 8 << bitres,
		qs:            new(quantAllBandsScratch),
	}
	_ = quantBandStereo(ectx, Xenc, Yenc, 2, 80, 1, nil, 0, nil, nil, 1)
	ectx.rot.flush()
	enc.Flush()

	dec := entcode.NewDecoder(enc.Bytes())
	Xdec := make([]float32, 2)
	Ydec := make([]float32, 2)
	dctx := &bandDecoder{
		dec:           dec,
		qs:            new(quantAllBandsScratch),
		i:             0,
		intensity:     21,
		spread:        spreadNormal,
		remainingBits: 64 * 8 << bitres,
	}
	_ = decodeBandStereo(dctx, Xdec, Ydec, 80, 1, nil, 0, nil, nil, 1)
	dctx.rot.flush()

	for j := 0; j < 2; j++ {
		if math.Abs(float64(Xdec[j]-Xenc[j])) > 1e-6 || math.Abs(float64(Ydec[j]-Yenc[j])) > 1e-6 {
			t.Fatalf("N=2 stereo mismatch at bin %d: dec=(%v,%v), enc=(%v,%v)",
				j, Xdec[j], Ydec[j], Xenc[j], Yenc[j])
		}
	}

	// 2. Intensity stereo phase inversion must be suppressed when disableInv is true.
	encInv := entcode.NewEncoder(64)
	encInv.EncodeBitLogp(true, 2) // inv = 1
	// Encode a simple 4-bin PVQ vector for X (k=2).
	iy := []int32{2, 0, 0, 0}
	encInv.EncodeUint(icwrsLibopus(4, 2, iy), pvqV(4, 2))
	encInv.Flush()
	invBytes := encInv.Bytes()

	decodeInv := func(disableInv bool) ([]float32, []float32) {
		X := make([]float32, 4)
		Y := make([]float32, 4)
		ctx := &bandDecoder{
			dec:           entcode.NewDecoder(invBytes),
			qs:            new(quantAllBandsScratch),
			i:             10,
			intensity:     10, // i >= intensity => qn == 1 (intensity stereo)
			spread:        spreadNone,
			remainingBits: 64 * 8 << bitres,
			disableInv:    disableInv,
		}
		// b = 40 Q3 bits (> 2<<bitres = 16, so inv bit is read; band 10 at LM=0 has N=4).
		_ = decodeBandStereo(ctx, X, Y, 40, 1, nil, 0, nil, nil, 1)
		ctx.rot.flush()
		return X, Y
	}

	xOn, yOn := decodeInv(false)
	xOff, yOff := decodeInv(true)
	if math.Abs(float64(xOn[0])) < 0.5 {
		t.Fatalf("expected non-zero decoded intensity band, got X=%v", xOn)
	}
	if xOn[0]*yOn[0] >= 0 {
		t.Fatalf("disableInv=false: expected inverted Y opposite X, got X=%v Y=%v", xOn, yOn)
	}
	if xOff[0]*yOff[0] <= 0 {
		t.Fatalf("disableInv=true: expected non-inverted Y same sign as X, got X=%v Y=%v", xOff, yOff)
	}
}

func TestDecodeAllBandsDualStereoToIntensityLowbandAverage(t *testing.T) {
	// LM=1: bands 0 and 1 have 2 bins each. With dualStereo=true and intensity=1,
	// band 0 codes L and R independently, and at band 1 (i == intensity) dualStereo
	// turns off and norm[0..1] must be averaged to 0.5*(L+R). Swapping L and R in
	// band 0 must therefore leave band 1's folded spectrum identical; without the
	// averaging, norm keeps only L so swapping L and R changes band 1.
	const lm = 1
	M := 1 << lm
	frameLen := M * int(EBands48000[NumBands48000])
	// Find b for band 0 that decodes k=1 pulses per channel (N=2) while updating lowband (b > N<<3 = 16).
	const band0Budget = 32 // b/2 = 16 -> k=1 (actually verify via celtBits2PulsesQ3)
	q := celtBits2PulsesQ3(0, lm, band0Budget/2)
	k := getPulses(q)
	if k < 1 {
		t.Fatalf("unexpected k=%d for band0Budget=%d", k, band0Budget)
	}
	vA := []int32{int32(k), 0}
	vB := []int32{0, int32(k)}

	runPair := func(left, right []int32) [2]float32 {
		enc := entcode.NewEncoder(64)
		enc.EncodeUint(icwrsLibopus(2, k, left), pvqV(2, k))
		enc.EncodeUint(icwrsLibopus(2, k, right), pvqV(2, k))
		enc.Flush()
		data := enc.Bytes()

		X := make([]float32, frameLen)
		Y := make([]float32, frameLen)
		masks := make([]byte, NumBands48000*2)
		tfRes := make([]int, NumBands48000)
		pulses := make([]int, NumBands48000)
		pulses[0] = band0Budget
		dec := entcode.NewDecoder(data)
		_ = QuantAllBands(dec, 0, 2, X, Y, masks, pulses, false, spreadNone, true, 1, tfRes, len(data)*8<<bitres, 0, lm, 1, 0x12345678, false)
		return [2]float32{X[2], X[3]}
	}

	ab := runPair(vA, vB)
	ba := runPair(vB, vA)
	for j := 0; j < 2; j++ {
		if math.Abs(float64(ab[j]-ba[j])) > 1e-6 {
			t.Fatalf("dualStereo->intensity lowband fold not symmetric in L/R: (A,B)=%v (B,A)=%v", ab, ba)
		}
	}
}

func TestDecodeBandN1ExactRemainingBitsBoundary(t *testing.T) {
	enc := entcode.NewEncoder(16)
	enc.EncodeBits(1, 1) // sign bit = 1 => X[0] = -1
	enc.Flush()

	X := make([]float32, 1)
	ctx := &bandDecoder{
		dec:           entcode.NewDecoder(enc.Bytes()),
		qs:            new(quantAllBandsScratch),
		remainingBits: 1 << bitres, // exact 1-bit boundary
	}
	_ = decodeBand(ctx, X, 0, 1, nil, 0, nil, 1, nil, 1)
	if X[0] != -1 {
		t.Fatalf("decodeBand N=1 at remainingBits==1<<bitres: got X[0]=%v, want -1", X[0])
	}
	if ctx.remainingBits != 0 {
		t.Fatalf("remainingBits = %d, want 0", ctx.remainingBits)
	}
}

func TestNewAllocLimitsM1TrimOffset(t *testing.T) {
	// LM=0 (2.5 ms): band 0 has width M=1, so trimOff[0] must subtract ch<<3.
	l := newAllocLimits(21, 0, 1, 5)
	if l.trimOff[0] != -8 {
		t.Fatalf("newAllocLimits(21, lm=0, ch=1, trim=5).trimOff[0] = %d, want -8", l.trimOff[0])
	}
	lStereo := newAllocLimits(21, 0, 2, 5)
	if lStereo.trimOff[0] != -16 {
		t.Fatalf("newAllocLimits(21, lm=0, ch=2, trim=5).trimOff[0] = %d, want -16", lStereo.trimOff[0])
	}
}

func TestCELTPLCBoundariesRunawayMuteAndNoiseDecay(t *testing.T) {
	// 1. plcDuration >= 40 switches from periodic PLC to noise PLC.
	enc, err := NewEncoder(FrameSize20ms, 48000, 1, DefaultEncoderConfig())
	if err != nil {
		t.Fatal(err)
	}
	dec, err := NewDecoder(FrameSize20ms, 48000, 1)
	if err != nil {
		t.Fatal(err)
	}
	tone := make([]float64, FrameSize20ms)
	for i := range tone {
		tone[i] = 0.4 * math.Sin(2*math.Pi*440*float64(i)/48000)
	}
	// Two consecutive good packets enable periodic PLC (skipPLC = false).
	for f := 0; f < 2; f++ {
		pkt, err := enc.Encode(tone)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := dec.Decode(pkt); err != nil {
			t.Fatal(err)
		}
	}
	dec.plcDuration = 32 // < 40 => periodic
	if _, err := dec.DecodePLC(); err != nil {
		t.Fatal(err)
	}
	if dec.lastFrameType != framePLCPeriodic {
		t.Fatalf("plcDuration=32: lastFrameType=%d, want framePLCPeriodic (%d)", dec.lastFrameType, framePLCPeriodic)
	}
	// plcDuration is now 40 => must switch to noise PLC.
	if _, err := dec.DecodePLC(); err != nil {
		t.Fatal(err)
	}
	if dec.lastFrameType != framePLCNoise {
		t.Fatalf("plcDuration=40: lastFrameType=%d, want framePLCNoise (%d)", dec.lastFrameType, framePLCNoise)
	}

	// 2. Periodic PLC synthesis runaway guard: !(s1 > 0.2*s2) must mute ext.
	decMute, err := NewDecoder(FrameSize20ms, 48000, 1)
	if err != nil {
		t.Fatal(err)
	}
	decMute.skipPLC = false
	decMute.lastFrameType = framePLCPeriodic
	decMute.lastPitchIndex = 100
	// Strongly resonant/unstable LPC coefficient forces IIR24 energy s2 >> 5*s1.
	decMute.plcLPC[0][0] = -1.25
	hist := decMute.postFilter[0].history()
	for i := range hist {
		hist[i] = 1.0
	}
	outMute := decMute.decodeLoss()
	var peak float32
	for _, v := range outMute {
		if a := float32(math.Abs(float64(v))); a > peak {
			peak = a
		}
	}
	if peak > 1e-6 {
		t.Fatalf("periodic PLC runaway guard did not mute unstable synthesis (peak=%g)", peak)
	}

	// 3. Noise PLC initial decay is 1.5 dB when lossDuration==0, then 0.5 dB thereafter.
	decNoise, err := NewDecoder(FrameSize20ms, 48000, 1)
	if err != nil {
		t.Fatal(err)
	}
	decNoise.skipPLC = true
	decNoise.lossDuration = 0
	decNoise.lastStartBand = 0
	decNoise.lastEndBand = 21
	decNoise.prevEnergies[0] = 5.0
	decNoise.backgroundLogE[0] = -28.0
	_ = decNoise.decodeLoss()
	if math.Abs(decNoise.prevEnergies[0]-3.5) > 1e-5 {
		t.Fatalf("first noise PLC energy = %v, want 3.5 (1.5 dB decay)", decNoise.prevEnergies[0])
	}
	_ = decNoise.decodeLoss()
	if math.Abs(decNoise.prevEnergies[0]-3.0) > 1e-5 {
		t.Fatalf("second noise PLC energy = %v, want 3.0 (0.5 dB decay)", decNoise.prevEnergies[0])
	}
}

func TestDecoderSafeLossPredictionAfterLoss(t *testing.T) {
	// Construct an inter-coded frame (intra=false) decoded with lossDuration > 0
	// where prevEnergies is higher than prevLogE/prevLogE2: safeLossPrediction must
	// clamp prevEnergies down to min(e0, e1, e2) before UnquantizeCoarseEnergy.
	enc, err := NewEncoder(FrameSize20ms, 48000, 1, DefaultEncoderConfig())
	if err != nil {
		t.Fatal(err)
	}
	tone := make([]float64, FrameSize20ms)
	for i := range tone {
		tone[i] = 0.25 * math.Sin(2*math.Pi*440*float64(i)/48000)
	}
	// Frame 0 primes inter state, frame 1 is inter-coded.
	p0, err := enc.Encode(tone)
	if err != nil {
		t.Fatal(err)
	}
	p1, err := enc.Encode(tone)
	if err != nil {
		t.Fatal(err)
	}
	if enc.LastFrameTrace().Intra {
		t.Fatalf("expected second steady frame to be inter-coded")
	}

	dNoLoss, err := NewDecoder(FrameSize20ms, 48000, 1)
	if err != nil {
		t.Fatal(err)
	}
	dAfterLoss, err := NewDecoder(FrameSize20ms, 48000, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dNoLoss.Decode(p0); err != nil {
		t.Fatal(err)
	}
	if _, err := dAfterLoss.Decode(p0); err != nil {
		t.Fatal(err)
	}
	// Set distinct energy history so safeLossPrediction drops prevEnergies on dAfterLoss.
	for i := range dNoLoss.prevEnergies {
		dNoLoss.prevEnergies[i] = 4.0
		dNoLoss.prevLogE[i] = 0.0
		dNoLoss.prevLogE2[i] = 0.0
		dAfterLoss.prevEnergies[i] = 4.0
		dAfterLoss.prevLogE[i] = 0.0
		dAfterLoss.prevLogE2[i] = 0.0
	}
	dAfterLoss.lossDuration = 8

	if _, err := dNoLoss.Decode(p1); err != nil {
		t.Fatal(err)
	}
	if _, err := dAfterLoss.Decode(p1); err != nil {
		t.Fatal(err)
	}
	// With safeLossPrediction, predicted base is 0 instead of 0.5*4=2, so decoded
	// energy on dAfterLoss must be significantly lower than on dNoLoss.
	if dNoLoss.prevEnergies[0]-dAfterLoss.prevEnergies[0] < 1.0 {
		t.Fatalf("safeLossPrediction did not lower post-loss inter energy: noLoss=%v afterLoss=%v",
			dNoLoss.prevEnergies[0], dAfterLoss.prevEnergies[0])
	}
}

func TestAntiCollapseLM3Sqrt2Boost(t *testing.T) {
	run := func(frameSize, lm int) float32 {
		d, err := NewDecoder(frameSize, 48000, 1)
		if err != nil {
			t.Fatal(err)
		}
		M := 1 << uint(lm)
		n0 := int(EBands48000[1] - EBands48000[0]) // 1
		stride := d.xStride()
		X := make([]float32, stride)
		// Sub-block 0 is uncollapsed with amplitude 1; sub-blocks 1..M-1 collapse.
		X[0] = 1.0
		collapse := make([]byte, NumBands48000)
		collapse[0] = 1 // bit 0 set, bits 1..M-1 clear
		pulses := make([]int, NumBands48000)
		logE := make([]float64, NumBands48000)
		logE[0] = 3.0 // eDiff = 3.0 -> r_base = 2*2^-3 = 0.25 (< thresh=0.5)
		d.prevLogE[0] = 0.0
		d.prevLogE2[0] = 0.0

		d.antiCollapse(X, collapse, pulses, logE, lm, stride, 0x12345678, 0, 1)
		// Before renorm, X[0]=1 and X[1]=±r*sqrt1, so |X[1]/X[0]| = r / sqrt(n0*M).
		return float32(math.Abs(float64(X[1]/X[0])) * math.Sqrt(float64(n0*M)))
	}

	rLM2 := run(FrameSize10ms, 2)
	rLM3 := run(FrameSize20ms, 3)
	if math.Abs(float64(rLM2-0.25)) > 1e-4 {
		t.Fatalf("antiCollapse LM=2 r = %v, want 0.25", rLM2)
	}
	wantLM3 := float32(0.25 * 1.41421356)
	if math.Abs(float64(rLM3-wantLM3)) > 1e-4 {
		t.Fatalf("antiCollapse LM=3 r = %v, want %v (sqrt(2) boost)", rLM3, wantLM3)
	}
}

func TestDecodeFineEnergyExactStorageBitBoundary(t *testing.T) {
	// Exercise decodeBandCoeffs when dec.ECTell() + ch*fb == dec.Storage()*8:
	// the fine energy bit must still be read (not skipped by an off-by-one >=).
	d, err := NewDecoder(FrameSize2_5ms, 48000, 1) // LM=0, band 0 has M=1
	if err != nil {
		t.Fatal(err)
	}
	// A 3-byte range buffer (storageBits=24) decoded with lenBytes=4 allocates
	// fine bits for band 0 while dec.ECTell() can be positioned so that
	// dec.ECTell() + fb == dec.Storage()*8 exactly.
	const storageBytes = 3
	const lenBytes = 4
	foundExact := false
	for preBits := 0; preBits < storageBytes*8 && !foundExact; preBits++ {
		enc := entcode.NewEncoder(storageBytes)
		for b := 0; b < preBits; b++ {
			enc.EncodeBitLogp(false, 1)
		}
		enc.Flush()
		dec := entcode.NewDecoder(enc.Bytes())
		for b := 0; b < preBits; b++ {
			_ = dec.DecodeBitLogp(1)
		}
		bitsQ3 := lenBytes*8<<3 - dec.TellFrac() - 1
		if bitsQ3 < 0 {
			continue
		}
		_, eBits, _, _, _, _, _ := computeAllocation(dec, NumBands48000, 0, 1, 0, 1, 5, bitsQ3, nil)
		fb := eBits[0]
		if fb <= 0 || dec.ECTell()+fb != storageBytes*8 {
			continue
		}
		runWithRaw := func(raw uint32) float64 {
			e := entcode.NewEncoder(storageBytes)
			for b := 0; b < preBits; b++ {
				e.EncodeBitLogp(false, 1)
			}
			e.EncodeBits(raw, uint(fb))
			e.Flush()
			dd := entcode.NewDecoder(e.Bytes())
			for b := 0; b < preBits; b++ {
				_ = dd.DecodeBitLogp(1)
			}
			qLogE := make([]float64, NumBands48000)
			tfRes := make([]int, NumBands48000)
			offsets := make([]int, NumBands48000)
			if _, _, err := d.decodeBandCoeffs(dd, lenBytes, 5, false, spreadNone, tfRes, offsets, qLogE, 0, 1); err != nil {
				t.Fatalf("decodeBandCoeffs: %v", err)
			}
			return qLogE[0]
		}
		if v0, v1 := runWithRaw(0), runWithRaw((1<<uint(fb))-1); v0 == v1 {
			t.Fatalf("fine energy bit at exact storage boundary (tell=%d fb=%d storage=%d) was skipped",
				dec.ECTell(), fb, storageBytes*8)
		}
		foundExact = true
	}
	if !foundExact {
		t.Fatalf("failed to construct exact dec.ECTell()+ch*fb == storage*8 test case")
	}
}

func TestQuantEnergyCapLFEMaxDecayAndSmallBudgetSync(t *testing.T) {
	// 1. lossDistortion must saturate at 200.
	if got := lossDistortion([]float64{20}, []float64{0}, 0, 1, 1, 1); got != 200 {
		t.Fatalf("lossDistortion([20],[0]) = %v, want 200", got)
	}

	// 2. quantCoarseEnergyImpl with lfe=true must clamp qi <= 0 starting at band i == 2.
	enc := entcode.NewEncoder(64)
	eBands := []float64{0, 0, 6, 6}
	oldE := []float64{0, 0, 0, 0}
	errOut := make([]float64, 4)
	_ = quantCoarseEnergyImpl(enc, 0, 4, eBands, oldE, 64*8, enc.ECTell(), &eProbTables[3][1], errOut, 1, 3, true, 16, 4, true)
	if oldE[2] > 0.01 {
		t.Fatalf("LFE band 2 energy was not clamped to qi<=0: oldE[2]=%v", oldE[2])
	}

	// 3. quantCoarseEnergy with e.lfe=true must cap downward energy decay at maxDecay=3.
	celtEnc, err := NewEncoder(FrameSize20ms, 48000, 1, DefaultEncoderConfig())
	if err != nil {
		t.Fatal(err)
	}
	celtEnc.SetLFE(true)
	encLFE := entcode.NewEncoder(128)
	oldELFE := make([]float64, NumBands48000)
	eBandsLFE := make([]float64, NumBands48000)
	errLFE := make([]float64, NumBands48000)
	for i := range oldELFE {
		oldELFE[i] = 10.0
		eBandsLFE[i] = -10.0
	}
	celtEnc.delayedIntra = 0
	_ = celtEnc.quantCoarseEnergy(encLFE, 0, 2, 2, eBandsLFE, oldELFE, 128*8, errLFE, 1, 3, 128, false, NumBands48000)
	// With maxDecay=3, decayBound = 10 - 3 = 7, so oldELFE[0] must stay near 7 (>> 0).
	// Without LFE maxDecay=3 (maxDecay=16), oldELFE[0] would drop below 0.
	if oldELFE[0] < 5.0 {
		t.Fatalf("LFE maxDecay=3 did not limit decay: oldELFE[0]=%v, want >= 5", oldELFE[0])
	}

	// 4. quantCoarseEnergyImpl at exact budget-tell == 2 must use smallEnergyIcdf
	// matching UnquantizeCoarseEnergy (preventing encoder/decoder range desync).
	const smallBytes = 4
	budget := smallBytes * 8
	encS := entcode.NewEncoder(smallBytes)
	// Advance tell so budget - tell == 2 right before band 0 (and intra bit skipped since tell+3 > budget).
	for encS.ECTell() < budget-2 {
		encS.EncodeBitLogp(false, 1)
	}
	preBits := 0
	// Rebuild cleanly counting exact bits so decoder advances identically.
	encS = entcode.NewEncoder(smallBytes)
	for budget-encS.ECTell() > 2 {
		encS.EncodeBitLogp(false, 1)
		preBits++
	}
	if budget-encS.ECTell() != 2 {
		t.Fatalf("setup failed: budget-tell = %d, want 2", budget-encS.ECTell())
	}
	eS := []float64{3.0} // qi = +1 in smallEnergyIcdf
	oldS := []float64{0.0}
	errS := make([]float64, 1)
	_ = quantCoarseEnergyImpl(encS, 0, 1, eS, oldS, budget, encS.ECTell(), &eProbTables[3][0], errS, 1, 3, false, 16, 1, false)
	encRng := encS.GetRng()
	encS.Flush()

	decS := entcode.NewDecoder(encS.Bytes())
	for i := 0; i < preBits; i++ {
		_ = decS.DecodeBitLogp(1)
	}
	gotS := UnquantizeCoarseEnergy(decS, []float64{0.0}, nil, false, 1, 0, 1, 3, 1, budget)
	if oldS[0] != 1.0 || gotS[0] != 1.0 || decS.GetRng() != encRng {
		t.Fatalf("coarse energy budget-tell==2 desync: dec=(%v, %08x), enc=(%v, %08x), want energy=1.0",
			gotS[0], decS.GetRng(), oldS[0], encRng)
	}
}

func TestSurroundLogSumAnd7ChLayout(t *testing.T) {
	// diff = 4.25 lies in [4, 8) where surroundDiffTable[8] = 0.0028123 is non-zero.
	got := surroundLogSum(10.0, 5.75)
	want := float32(10.0 + 0.5*surroundDiffTable[8])
	if math.Abs(float64(got-want)) > 1e-6 {
		t.Fatalf("surroundLogSum(10, 5.75) = %v, want %v", got, want)
	}

	// 6.1 surround (7 channels): channel 5 is back center (role 2), channel 6 is LFE (role 0).
	pos := surroundChannelPos(7)
	wantPos := []int{1, 2, 3, 1, 3, 2, 0}
	if len(pos) != len(wantPos) {
		t.Fatalf("surroundChannelPos(7) len = %d, want %d", len(pos), len(wantPos))
	}
	for i := range wantPos {
		if pos[i] != wantPos[i] {
			t.Fatalf("surroundChannelPos(7)[%d] = %d, want %d (full=%v)", i, pos[i], wantPos[i], pos)
		}
	}
}

func TestComputeVBR2xBaseTargetCap(t *testing.T) {
	const baseTarget = 500
	got := computeVBR(
		baseTarget, 3, 64000, 21, 1, 21, false,
		0, 8000, 0.5, 100.0, 0,
		&AnalysisInfo{}, false, false, false, 0,
	)
	if got != 2*baseTarget {
		t.Fatalf("computeVBR huge boost = %d, want 2*baseTarget (%d)", got, 2*baseTarget)
	}
}
