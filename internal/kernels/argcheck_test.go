package kernels

import (
	"math"
	"testing"
)

// The accelerated kernels run unchecked, so their wrappers must reject every
// argument the assembly would read or write out of range, on every build.

func mustPanic(t *testing.T, name string, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s: no panic", name)
		}
	}()
	f()
}

func TestPitchXcorr32ChecksLengthNotCapacity(t *testing.T) {
	backing := make([]float32, 64)
	x := make([]float32, 8)
	y := make([]float32, 8+16-1)
	// xcorr has room in its capacity but not its length: the reference
	// panics on the write, so the accelerated path must too.
	mustPanic(t, "short xcorr", func() { PitchXcorr32(x, y, backing[:1], 8, 16) })
	if backing[1] != 0 {
		t.Fatalf("wrote past len(xcorr): %v", backing[1])
	}

	// x and y are resliced like the reference does, so a zero-length x with
	// enough capacity gives the reference's result instead of a panic.
	xs := make([]float32, 8)
	for i := range xs {
		xs[i] = float32(i + 1)
	}
	for i := range y {
		y[i] = float32(i%5) - 2
	}
	got := make([]float32, 16)
	want := make([]float32, 16)
	PitchXcorr32(xs[:0], y, got, 8, 16)
	PitchXcorr32Generic(xs[:0], y, want, 8, 16)
	for i := range got {
		if math.Float32bits(got[i]) != math.Float32bits(want[i]) {
			t.Fatalf("lag %d: got %v, want %v", i, got[i], want[i])
		}
	}
}

func TestLPC4PredictRejectsNegativeRow(t *testing.T) {
	var p LPC4
	p.SetCoefficients(make([]int16, 16), 16, 4)
	var out [4]int32
	for _, i := range []int{-1, -15} {
		mustPanic(t, "negative row", func() { p.Predict(i, &out) })
	}
	mustPanic(t, "row past end", func() { p.Predict(LPCRows-15, &out) })
	p.Predict(0, &out)
	p.Predict(LPCRows-16, &out)
}

func TestFFTRejectsBadStride(t *testing.T) {
	f := make([]float32, 32)
	tw := make([]float32, 64)
	ya, yb := [2]float32{}, [2]float32{}
	cases := []struct {
		name       string
		groups, mm int
	}{
		{"negative stride", 2, -8},
		{"overflowing stride", 17, math.MaxInt},
		{"too many groups", math.MaxInt, 1},
	}
	for _, c := range cases {
		mustPanic(t, "radix4 "+c.name, func() { FFTRadix4(f, tw, 4, c.groups, c.mm) })
		mustPanic(t, "radix3 "+c.name, func() { FFTRadix3(f, tw, 0, 4, c.groups, c.mm) })
		mustPanic(t, "radix5 "+c.name, func() { FFTRadix5(f, tw, ya, yb, 4, c.groups, c.mm) })
	}
}

func TestIMDCTRotationsCheckN4(t *testing.T) {
	// n4 <= 0 is a no-op, as in the references.
	IMDCTPreRotate(nil, nil, nil, NewBitRev(nil), 0)
	IMDCTPostRotate(nil, nil, nil, 0)
	IMDCTPostRotate(nil, nil, nil, -4)

	// 2*big wraps around to 8; the check must still reject it.
	big := math.MaxInt/2 + 5
	buf := make([]float32, 8)
	fout := make([]float32, 8)
	trig := make([]float32, 8)
	mustPanic(t, "overflowing n4", func() { IMDCTPostRotate(buf, fout, trig, big) })
	mustPanic(t, "short buffers", func() { IMDCTPostRotate(buf, fout, trig, 8) })
	mustPanic(t, "short buffers", func() {
		IMDCTPreRotate(fout, buf, trig, NewBitRev(make([]int, 8)), 8)
	})
	mustPanic(t, "short buffers", func() {
		MDCTPreRotate(fout, buf, trig, 1, NewBitRev(make([]int, 8)), 8)
	})
	mustPanic(t, "short buffers", func() { MDCTPostRotate(buf, fout, trig, 8) })
	mustPanic(t, "short TDAC buffer", func() { TDACWindow(buf[:7:7], make([]float32, 8)) })
}

func TestNewBitRevCopiesPermutation(t *testing.T) {
	perm := []int{1, 0, 3, 2}
	br := NewBitRev(perm)
	perm[0] = 1 << 20
	if br.idx[0] != 1 {
		t.Fatalf("BitRev follows the caller's slice: idx[0] = %d", br.idx[0])
	}
}

func TestCombRejectsOverflowingPeriod(t *testing.T) {
	x := make([]float32, 4)
	mustPanic(t, "const", func() { CombConst(x, x, 0, 4, math.MaxInt, 1, 1, 1) })
	var g CombGains
	w := make([]float32, 4)
	mustPanic(t, "overlap p0", func() { CombOverlap(x, x, 0, 4, math.MaxInt, 15, &g, w) })
	mustPanic(t, "overlap p1", func() { CombOverlap(x, x, 0, 4, 15, math.MaxInt, &g, w) })
	long := make([]float32, 32)
	mustPanic(t, "huge n", func() { CombConst(long[20:], long, 20, math.MaxInt, 15, 1, 1, 1) })
	mustPanic(t, "short output", func() { CombConst(long[21:], long, 20, 12, 15, 1, 1, 1) })
	CombConst(long[20:], long, 20, 12, 15, 1, 1, 1)
}

func TestAnalysisKernelsCheckArguments(t *testing.T) {
	f := func(n int) []float32 { return make([]float32, n) }
	short := func(name string, fn func()) { t.Helper(); mustPanic(t, name, fn) }

	short("Scale", func() { Scale(f(7), f(8), 1) })
	d := func(n int) []float64 { return make([]float64, n) }
	short("MDCTFold f", func() { MDCTFold(f(31), f(48), f(16), 32) })
	short("MDCTFold in", func() { MDCTFold(f(32), f(47), f(16), 32) })
	short("MDCTFold n", func() { MDCTFold(f(12), f(28), f(16), 12) })
	short("PreEmphasis", func() { PreEmphasis(f(8), d(7), 0.5, 0) })
	short("PreEmphasisStereo right", func() { PreEmphasisStereo(f(8), f(7), d(16), 0.5, [2]float32{}) })
	short("PreEmphasisStereo src", func() { PreEmphasisStereo(f(8), f(8), d(15), 0.5, [2]float32{}) })
	short("BiquadStereo", func() { BiquadStereo(d(7), d(8), [3]float32{}, [2]float32{}, 0, new([4]float32)) })
	short("DCRejectStereo", func() { DCRejectStereo(d(7), d(8), 0.5, 0, [2]float32{}) })
	short("Mul32 a", func() { Mul32(f(8), f(7), f(8)) })
	short("Mul32 b", func() { Mul32(f(8), f(8), f(7)) })
	short("DotEstimate32", func() { DotEstimate32(f(8), f(7)) })
	short("StereoAbsEstimate", func() { StereoAbsEstimate(f(8), f(7)) })
	short("EnergyEstimates", func() { EnergyEstimates(f(8), f(7), true) })
	short("PitchScores", func() { PitchScores(f(8), f(1), f(8), f(12), 5, 1, 0) })
	short("Sum32 a", func() { Sum32(f(8), f(7), f(8)) })
	short("Sum32 b", func() { Sum32(f(8), f(8), f(7)) })
	transient := func(a, b, tmpA, tmpB, x, lagEnd int) func() {
		return func() { new(TransientForward).Run(f(a), f(b), f(tmpA), f(tmpB), 0.5, f(x), lagEnd) }
	}
	transient(64, 64, 32, 32, 128, 64)()
	short("TransientForward a", transient(63, 64, 32, 32, 128, 64))
	short("TransientForward b", transient(64, 63, 32, 32, 128, 64))
	short("TransientForward tmpB", transient(64, 64, 32, 31, 128, 64))
	short("TransientForward x", transient(64, 64, 32, 32, 127, 64))
	short("TransientForward lagEnd", transient(64, 64, 32, 32, 128, -1))
	short("ScaleInt32", func() { ScaleInt32(f(7), make([]int32, 8), 1) })
	short("Int16ToFloat32", func() { Int16ToFloat32(f(7), make([]int16, 8)) })
	short("InterleaveInt16 dst", func() { InterleaveInt16(f(15), make([]int16, 8), make([]int16, 8)) })
	short("InterleaveInt16 r", func() { InterleaveInt16(f(16), make([]int16, 8), make([]int16, 7)) })
	short("InterleavePCM16 dst", func() { InterleavePCM16(make([]int16, 15), make([]int16, 8), make([]int16, 8)) })
	short("InterleavePCM16 r", func() { InterleavePCM16(make([]int16, 16), make([]int16, 8), make([]int16, 7)) })
	short("AddFloat32", func() { AddFloat32(f(7), f(8)) })
	short("Haar dst", func() { Haar(f(15), f(16), 1) })
	for _, stride := range []int{0, -4} {
		short("Haar stride", func() { Haar(f(16), f(16), stride) })
	}
	short("StereoMerge", func() { StereoMerge(f(8), f(7), 1, 1, 1) })
	short("FFTFirst4", func() { FFTFirst4(f(15), 2) })
	short("FFTRadix2", func() { FFTRadix2(f(31), 2) })
	short("DownmixClamp mono", func() { DownmixClamp(f(8), make([]float64, 7), false) })
	short("DownmixClamp stereo", func() { DownmixClamp(f(8), make([]float64, 15), true) })
	short("PVQ Load", func() { new(PVQSearch).Load(f(PVQMaxN + 1)) })
	short("PVQ Pulses", func() { new(PVQSearch).Pulses(make([]int32, PVQMaxN+1)) })
	short("PVQ Place", func() { new(PVQSearch).Place(PVQMaxN+1, 1, 0, 0) })

	short("LagProducts lag", func() { LagProducts(f(8), f(15), []int{0, 8}, f(2)) })
	short("LagProducts negative lag", func() { LagProducts(f(8), f(16), []int{-1}, f(1)) })
	short("LagProducts sums", func() { LagProducts(f(8), f(16), []int{0, 8}, f(1)) })
	short("LagProducts64", func() { LagProducts64(f(16), f(18), 4, make([]float64, 4)) })
	short("LPCResidual32", func() { LPCResidual32(f(16), f(19), f(4)) })
	short("HalfBand2", func() { HalfBand2(f(16), f(31), false) })
	short("GemmAccum out", func() { GemmAccum(f(7), make([]int8, 64), 8, 8, f(8)) })
	short("GemmAccum w", func() { GemmAccum(f(8), make([]int8, 63), 8, 8, f(8)) })
	short("GemmAccum stride", func() { GemmAccum(f(8), make([]int8, 64), 8, -8, f(8)) })

	var b [5]float32
	short("LTPResidual32 x", func() { LTPResidual32(f(8), f(7), f(12), &b, 1) })
	short("LTPResidual32 past", func() { LTPResidual32(f(8), f(8), f(11), &b, 1) })
	var fold FIRFold
	short("DecimateFold unset", func() { DecimateFold(make([]int16, 4), make([]int32, 64), &fold, 1<<16) })
	fold.Set(make([]int16, 12), 24)
	short("DecimateFold buf", func() { DecimateFold(make([]int16, 4), make([]int32, 26), &fold, 1<<16) })
	short("DecimateFold step", func() { DecimateFold(make([]int16, 4), make([]int32, 64), &fold, -1) })
	short("PolyQ16", func() { PolyQ16(new([8]int32), new([9]int32), new([9]int32), new([8]int32), 9) })
	var burg Burg
	short("Burg subframes", func() { burg.Load(f(500), 100, 5, 16) })
	short("Burg order", func() { burg.Load(f(100), 100, 1, BurgOrder+1) })
	short("Burg step", func() { burg.Step(BurgOrder) })
	short("NLSF order", func() { new(NLSFSearch).Run(new(NLSFShape), NLSFMaxOrder+1) })
	short("NLSF order", func() { new(NLSFSearch).Run(new(NLSFShape), 2) })
}

func TestSilkSynthChecksLengths(t *testing.T) {
	a := make([]int16, 17)
	var b [5]int16
	x := make([]int32, 200)
	mustPanic(t, "LPC order", func() { LPCSynth(x, x[:80], a) })
	mustPanic(t, "LPC short state", func() { LPCSynth(make([]int32, 95), x[:80], a[:16]) })
	mustPanic(t, "LTP lag", func() { LTPSynth(x, x[:80], x[:80], 2, &b) })
	mustPanic(t, "LTP short state", func() { LTPSynth(make([]int32, 101), x[:80], x[:80], 20, &b) })
	mustPanic(t, "LTP short res", func() { LTPSynth(x, x[:80], make([]int32, 79), 20, &b) })
	s := make([]int16, 82)
	mustPanic(t, "Up2HQ short dst", func() { Up2HQ(make([]int16, 159), s[:80], &[6]int32{}) })
	mustPanic(t, "Up2HQ2 short in1", func() { Up2HQ2(make([]int16, 160), make([]int16, 160), s[:80], s[:79], &[6]int32{}, &[6]int32{}) })
	mustPanic(t, "Up2HQ2 short dst0", func() { Up2HQ2(make([]int16, 159), make([]int16, 160), s[:80], s[:80], &[6]int32{}, &[6]int32{}) })
	mustPanic(t, "Up2HQ2 short dst1", func() { Up2HQ2(make([]int16, 160), make([]int16, 159), s[:80], s[:80], &[6]int32{}, &[6]int32{}) })
	mustPanic(t, "excitation short pulses", func() { SilkExcitation(x[:83], make([]int16, 82), 0, 0) })
	mustPanic(t, "stereo short right", func() { StereoMSToLR(s[:80], make([]int16, 79), s, s, [2]int32{}, [2]int32{}) })
	mustPanic(t, "stereo short mid", func() { StereoMSToLR(s[:80], s[:80], make([]int16, 81), s, [2]int32{}, [2]int32{}) })
	mustPanic(t, "stereo short side", func() { StereoMSToLR(s[:80], s[:80], s, make([]int16, 81), [2]int32{}, [2]int32{}) })
	mustPanic(t, "gain short dst", func() { GainToInt16(make([]int16, 79), x[:80], 1) })
}

func TestDeemphasis2ChecksLengths(t *testing.T) {
	x := make([]float32, 480)
	x[120] = 1 // not silent
	var mem [2]float32
	mustPanic(t, "short x1", func() { Deemphasis2(make([]float32, 960), x, make([]float32, 479), &mem, false) })
	mustPanic(t, "short out", func() { Deemphasis2(make([]float32, 959), x, x, &mem, false) })
}

func TestDeinterleaveChecksLengths(t *testing.T) {
	x := make([]float32, 32)
	mustPanic(t, "short dst", func() { Deinterleave(make([]float32, 31), x, 4) })
	mustPanic(t, "partial row", func() { Deinterleave(x, x[:31], 4) })
	mustPanic(t, "no stride", func() { Deinterleave(x, x, 0) })
	mustPanic(t, "Interleave short dst", func() { Interleave(make([]float32, 31), x, 4) })
	mustPanic(t, "Interleave partial row", func() { Interleave(x, x[:31], 4) })
	mustPanic(t, "Interleave no stride", func() { Interleave(x, x, 0) })
}

func TestPLCFiltersCheckLengths(t *testing.T) {
	var c, h [PLCOrder]float32
	mustPanic(t, "FIR24 history", func() { FIR24(make([]float32, 16), make([]float32, 39), &c) })
	mustPanic(t, "IIR24 partial block", func() { IIR24(make([]float32, 6), &c, &h) })
}

func TestCWRSIChecksDimensions(t *testing.T) {
	y := make([]int32, 32)
	mustPanic(t, "CWRSI short y", func() { CWRSI(y[:1], 2, 0, testPVQRows, testPVQWide, 8) })
	mustPanic(t, "CWRSI wide k", func() { CWRSI(y[:16], 15, 0, testPVQRows, testPVQWide, 8) })
	mustPanic(t, "CWRSI huge k", func() { CWRSI(y[:4], 255, 0, testPVQRows, testPVQWide, 8) })
	mustPanic(t, "CWRSI overflowing k", func() { CWRSI(y[:16], math.MaxInt, 0, testPVQRows, testPVQWide, 8) })
}

func TestKernelChecksRejectOverflowingArguments(t *testing.T) {
	f := make([]float32, 16)
	mustPanic(t, "FFTFirst4 overflowing groups", func() { FFTFirst4(f, math.MaxInt/8+2) })
	mustPanic(t, "FFTRadix2 overflowing groups", func() { FFTRadix2(f, math.MaxInt/16+2) })
	mustPanic(t, "LagProducts64 overflowing groups", func() { LagProducts64(f, f, math.MaxInt/4+2, make([]float64, 4)) })
	mustPanic(t, "GemmAccum overflowing stride", func() {
		GemmAccum(make([]float32, 8), make([]int8, 16), 8, math.MaxInt/4+2, make([]float32, 5))
	})

	// Haar with stride > len(src)/2 has no complete pairs and must not wrap or divide by zero.
	src := []float32{1, 2, 3, 4}
	dst := []float32{9, 9, 9, 9}
	Haar(dst, src, math.MaxInt/2+1)
	Haar(dst, src, math.MaxInt/2+2)
	if dst[0] != 9 {
		t.Fatalf("Haar with huge stride modified dst: %v", dst)
	}

	// NSQDelDec.Run must reject overflowing base indices and out-of-range LambdaQ10.
	base := math.MaxInt - 5
	if inRange(base, base+10, 100) {
		t.Fatal("inRange accepted wrapped hi < lo")
	}
	var nd NSQDelDec
	nd.Reset()
	sub := NSQSubframe{
		X: make([]int32, 8), States: 4, Index: 0, Delay: 4,
		Pulses: make([]int16, 16), PulsesBase: math.MaxInt - 2,
		XQ: make([]int16, 16), ShpQ14: make([]int32, 48), PredQ15: make([]int32, 48),
		OutFrom: 0, AQ12: make([]int16, 10), ARQ13: make([]int16, 16),
		WarpQ16: 1000, OffsetQ10: 100, LambdaQ10: 3000,
	}
	if done := nd.Run(&sub); done != 0 {
		t.Fatalf("NSQDelDec.Run accepted overflowing PulsesBase: done=%d", done)
	}
	sub.PulsesBase = 0
	for _, lam := range []int32{-32768, -1, 32768, 40000, math.MaxInt32} {
		sub.LambdaQ10 = lam
		if done := nd.Run(&sub); done != 0 {
			t.Fatalf("NSQDelDec.Run accepted out-of-range LambdaQ10=%d: done=%d", lam, done)
		}
	}
}
