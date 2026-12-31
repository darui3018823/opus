//go:build !(amd64 || (arm64 && go1.27)) || purego

package kernels

// pitchXcorr32Arch has no accelerated version on this build; it computes no
// lags and leaves them all to the pure Go loop.
func pitchXcorr32Arch(x, y, xcorr []float32, length, maxPitch int) int {
	return 0
}

// Features reports the accelerated instruction sets in use.
func Features() string { return "generic" }

func fir8InterpArch(dst, buf []int16, table *FIR8Table, indexQ16, idxInc int32) int {
	return 0
}

func float32ToInt16Arch(dst []int16, src []float32) int {
	return 0
}

func hasStateLanes() bool { return false }

func warpedAR4Arch(w *WarpedAR4, diff, lfAR, out *[4]int32) bool { return false }

func lpc4Arch(p *LPC4, i int, out *[4]int32) bool { return false }

func nsqCand4Arch(c *NSQCand4) bool { return false }

func hasFFT() bool { return false }

func fftRadix4Arch(f, t []float32, m, groups, mm int) bool { return false }

func fftRadix3Arch(f, t []float32, epi float32, m, groups, mm int) bool { return false }

func fftRadix5Arch(f, t []float32, ya, yb [2]float32, m, groups, mm int) bool { return false }

func imdctPreArch(fout []float32, x []float32, trig []float32, bitrev []int, n4 int) int {
	return 0
}

func imdctPostArch(buf []float32, fout, trig []float32, n4 int) int { return 0 }

func mdctPreArch(fout, f, trig []float32, scale float32, bitrev []int, n4 int) int { return 0 }

func mdctPostArch(out, fout, trig []float32, n4 int) int { return 0 }

func tdacWindowArch(buf, w []float32) int { return 0 }

func combConstArch(y, x []float32, start, n, period int, g0, g1, g2 float32) int { return 0 }

func combOverlapArch(y, x []float32, start, n, p0, p1 int, g *CombGains, w []float32) int {
	return 0
}

func f64to32Arch(dst []float32, src []float64) int { return 0 }

func f64toI16Arch(dst []int16, src []float64, scale float32) int { return 0 }

func f32to64Arch(dst []float64, src []float32) int { return 0 }

func lpcAnalysisArch(out []int16, in []int32, b []int16, length, order int) int { return 0 }

func warpedAutocorr4Arch(c, s *[MaxShapeOrder + 1][4]float64, x [][4]float64, order int, warping float64) bool {
	return false
}

func scaleArch(dst, src []float32, g float32) int { return 0 }

func scaleInt32Arch(dst []float32, src []int32, g float32) int { return 0 }

func sum32Arch(dst, a, b []float32) int { return 0 }

func i16ToF32Arch(dst []float32, src []int16) int { return 0 }

func interleaveI16Arch(dst []float32, l, r []int16) int { return 0 }

func withinUnitArch(x []float32) (int, bool) { return 0, true }

func hasPVQ() bool { return false }

func pvqPlaceArch(s *PVQSearch, n, pulses int, xy, yy float32) (int, float32, float32) {
	return pulses, xy, yy
}

func haarArch(dst, src []float32, stride int) int { return 0 }

func stereoMergeArch(x, y []float32, mid, lgain, rgain float32) int { return 0 }

func tonalPhaseArch(b *TonalBins, re, im *[480]float32) bool { return false }

func tonalEnergyArch(b *TonalBins, re, im *[480]float32) bool { return false }

func gemmAccumArch(out []float32, w []int8, rows, stride int, x []float32) int { return 0 }

func lagProductsArch(x, y []float32, lags []int, sums []float32) int { return 0 }

func lagProducts64Arch(x, y []float32, groups int, sums []float64) int { return 0 }

func transientForwardArch(t *TransientForward, a, b, tmpA, tmpB []float32, decay float32, x []float32, lagEnd int) int {
	return 0
}

func lpcResidual32Arch(dst, s, coef []float32) int { return 0 }

func halfBand2Arch(dst, src []float32, add bool) int { return 0 }

func firInPlace32Arch(x, coef []float32) int { return 0 }

func maxAbs64Arch(x []float64) (int, float32) { return 0, 0 }

func energy64Arch(x []float64) (int, float32) { return 0, 0 }

func absSum32Arch(x []float32) (int, float32) { return 0, 0 }

func nlsfSearchArch(s *NLSFSearch, shape *NLSFShape, order int) (int32, int) {
	return nlsfSearchGeneric(s, shape, order)
}

func ltpResidual32Arch(dst, x, past []float32, b *[5]float32, gain float32) int { return 0 }

func decimateFoldArch(dst []int16, buf []int32, f *FIRFold, incQ16 int32) bool { return false }

func hasSILKAnalysis() bool { return false }

func polyQ16Arch(y *[8]int32, p, q *[9]int32, x *[8]int32, dd int) bool { return false }

func burgStepArch(b *Burg, n int) bool { return false }

func resamplerAR2Arch(outQ8 []int32, in []int16, s *[2]int32, a0, a1 int16) bool { return false }

func fftFirst4Arch(f []float32, groups int) int { return 0 }

func fftRadix2Arch(f []float32, groups int) int { return 0 }

func pvqLoadArch(s *PVQSearch, x []float32) bool { return false }

func pvqPulsesArch(s *PVQSearch, iy []int32) bool { return false }

func countBelowArch(x []float32, scale float32, n *[3]int) int { return 0 }

func downmixClampArch(dst []float32, src []float64, stereo bool) int { return 0 }

func preEmphasisArch(dst []float32, src []float64, coef float32, mem *float32) int { return 0 }

func preEmphasisStereoArch(left, right []float32, src []float64, coef float32, mem *[2]float32) int {
	return 0
}

func dcRejectStereoArch(dst, src []float64, coef, rest, tiny float32, m *[2]float32) int { return 0 }

func stereoEnergiesArch(src []float64, sums *[4]float32) int { return 0 }

func mdctFoldArch(f, in, w []float32, n int) bool { return false }

func absSumRowsArch(rows *[5][176]float32, blocks int, sums *[5]float32) bool { return false }

func gain64Arch(x []float64, g float32) int { return 0 }

func biquadStereoArch(dst, src []float64, coef *[6]float32, s *[4]float32) int { return 0 }

func biquadMonoArch(dst, src []float64, coef *[6]float32, s *[2]float32) int { return 0 }

func innerProductF32Arch(x, y []float32) (int, float64) { return 0, 0 }

func energyF32Arch(x []float32) (int, float64) { return 0, 0 }

func nlsfVQErrorsArch(errs []int64, target []int16, cb1Q8 []uint8, cb1WghtQ9 []int16, order int) bool {
	return false
}

func vqwmatScoresArch(out []int32, xxQ17 *[25]int32, negxXQ24 *[5]int32, cbCols [][5][8]int32) bool {
	return false
}

func dotEstimateArch(x, y []float32, sums *[2]float32) int { return 0 }

func stereoAbsEstimateArch(l, r []float32, sums *[2]float32) int { return 0 }

func mul32Arch(dst, a, b []float32) int { return 0 }

func lpcSynthArch(s, res []int32, a []int16) int { return 0 }

func ltpSynthArch(s, exc, res []int32, lag int, b *[5]int16) int { return 0 }

func gainToInt16Arch(dst []int16, src []int32, gainQ10 int32) int { return 0 }

func up2HQArch(dst, in []int16, s *[6]int32) int { return 0 }

func up2HQ2Arch(dst0, dst1, in0, in1 []int16, s0, s1 *[6]int32) int { return 0 }

func silkExcitationArch(exc []int32, pulses []int16, offsetQ14 int32, seed *int32) int { return 0 }

func stereoMSToLRArch(left, right, mid, side []int16, predQ13, deltaQ13 *[2]int32) int { return 0 }

func deemphasis2Arch(out, x0, x1 []float32, warm int, accum bool, start, end *[4][2]float32) bool {
	return false
}

func deinterleaveArch(dst, src []float32, stride, n int) int { return 0 }

func exp2Arch(dst, src []float32) int { return 0 }

func interleavePCM16Arch(dst, l, r []int16) int { return 0 }

func addF32Arch(dst, src []float32) int { return 0 }

func fir24Arch(y, x []float32, num *[PLCOrder]float32) int { return 0 }

func iir24Arch(x, z []float32, den *[PLCOrder]float32) bool { return false }

func cwrsiArch(y []int32, k int, i uint32, rows *[CWRSIRowsLarge][CWRSIRowsSmall]uint32, wide *[CWRSIRowsSmall][CWRSIRowsLarge]uint32, quadMaxK int) (int, int, uint32, int32, bool) {
	return 0, k, i, 0, false
}

func interleaveArch(dst, src []float32, stride, n int) int { return 0 }

func energyEstimatesArch(x, y []float32, midSide bool, sums *[2]float32) int { return 0 }
