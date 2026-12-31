package silk

import (
	"math"

	"github.com/darui3018823/opus/internal/kernels"
)

// find_lpc.go — Linear Prediction Coefficients analysis and NLSF interpolation
// Ported from libopus silk/float/find_LPC_FLP.c, silk/interpolate.c, and
// silk/float/LPC_analysis_filter_FLP.c.

// silkInterpolate ports libopus silk_interpolate: computes
// xi[i] = x0[i] + ((x1[i] - x0[i]) * ifactQ2) >> 2.
func silkInterpolate(xi, x0, x1 []int16, ifactQ2, d int) {
	for i := 0; i < d; i++ {
		xi[i] = x0[i] + int16((int32(x1[i]-x0[i])*int32(ifactQ2))>>2)
	}
}

// silkNLSF2AFLP ports libopus silk_NLSF2A_FLP: converts NLSF Q15 to float LPC
// coefficients in monic whitening form (a[0..order-1]).
func silkNLSF2AFLP(pAR []float64, nlsfQ15 []int16, order int) {
	var aBuf [silkMaxLPCOrder]int16
	aQ12 := aBuf[:]
	if order > len(aBuf) {
		aQ12 = make([]int16, order)
	}
	aQ12 = nlsfToLPCLibopusInto(aQ12[:order], nlsfQ15, order)
	for i := 0; i < order; i++ {
		pAR[i] = float64(aQ12[i]) / 4096.0
	}
}

// silkFloatToQ16 converts float64 LPC coefficients to Q16 int32 for silkA2NLSF.
func silkFloatToQ16(a []float64) []int32 {
	return silkFloatToQ16Into(make([]int32, len(a)), a)
}

// silkFloatToQ16Into writes Q16 int32 LPC coefficients into q16.
func silkFloatToQ16Into(q16 []int32, a []float64) []int32 {
	q16 = q16[:len(a)]
	for i, v := range a {
		q16[i] = silkFloat2Int(v * 65536.0)
	}
	return q16
}

// silkFindLPCFLP ports libopus silk_find_LPC_FLP. It computes Burg LPC analysis
// over x (the LPC_in_pre buffer of nbSubfr subframes, each of length subfrLength =
// subfr_len + order), searches over NLSF interpolation indices (3..0) using the
// first-half residual energy, and returns the target NLSFs in Q15 and the
// chosen interpolation factor (0..4, where 4 = no interpolation).
func silkFindLPCFLP(
	x []float64,
	minInvGain float64,
	subfrLength, nbSubfr, order int,
	useInterpolatedNLSFs, firstFrameAfterReset bool,
	prevNLSFQ15 []int16,
) ([]int16, int) {
	x32 := make([]float32, len(x))
	kernels.Float64sToFloat32s(x32, x)
	return silkFindLPCF32(x32, minInvGain, subfrLength, nbSubfr, order, useInterpolatedNLSFs, firstFrameAfterReset, prevNLSFQ15)
}

// silkFindLPCF32 is silkFindLPCFLP on silk_float input.
func silkFindLPCF32(
	x []float32,
	minInvGain float64,
	subfrLength, nbSubfr, order int,
	useInterpolatedNLSFs, firstFrameAfterReset bool,
	prevNLSFQ15 []int16,
) ([]int16, int) {
	return silkFindLPCF32Into(make([]int16, order), x, minInvGain, subfrLength, nbSubfr, order, useInterpolatedNLSFs, firstFrameAfterReset, prevNLSFQ15)
}

// silkFindLPCF32Into writes target NLSFs in Q15 into targetNLSFQ15 without heap allocation.
func silkFindLPCF32Into(
	targetNLSFQ15 []int16,
	x []float32,
	minInvGain float64,
	subfrLength, nbSubfr, order int,
	useInterpolatedNLSFs, firstFrameAfterReset bool,
	prevNLSFQ15 []int16,
) ([]int16, int) {
	interpFactor := 4
	if cap(targetNLSFQ15) < order {
		targetNLSFQ15 = make([]int16, order)
	} else {
		targetNLSFQ15 = targetNLSFQ15[:order]
		clear(targetNLSFQ15)
	}
	if order <= 0 || subfrLength <= order || nbSubfr <= 0 || len(x) < subfrLength*nbSubfr {
		return targetNLSFQ15, 4
	}
	var aArr, aTmpArr [silkMaxLPCOrder]float64
	var q16Arr [silkMaxLPCOrder]int32
	aBuf, aTmpBuf, q16Buf := aArr[:], aTmpArr[:], q16Arr[:]
	if order > silkMaxLPCOrder {
		aBuf = make([]float64, order)
		aTmpBuf = make([]float64, order)
		q16Buf = make([]int32, order)
	}
	wantInterp := useInterpolatedNLSFs && !firstFrameAfterReset && nbSubfr == 4 && len(prevNLSFQ15) == order
	var halfCorrArr [kernels.BurgOrder]float64
	var saveHalf []float64
	if wantInterp && order <= len(halfCorrArr) {
		saveHalf = halfCorrArr[:order]
	}
	// Burg AR analysis for the full frame
	a, resNrg := silkBurgModifiedF32Core(aBuf[:order], x[:subfrLength*nbSubfr], minInvGain, subfrLength, nbSubfr, order, saveHalf, nil)

	if wantInterp {
		// Optimal solution for last 10 ms (subframes 2 and 3); subtract residual energy here
		halfSubfr := 2
		secondStart := halfSubfr * subfrLength
		aTmp, secondNrg := silkBurgModifiedF32Core(aTmpBuf[:order], x[secondStart:subfrLength*nbSubfr], minInvGain, subfrLength, halfSubfr, order, nil, saveHalf)
		resNrg = float64(float32(resNrg - secondNrg))

		// Convert last-half AR to NLSFs
		silkA2NLSF(targetNLSFQ15, silkFloatToQ16Into(q16Buf[:order], aTmp), order)

		// Search over interpolation indices to find the one with lowest residual energy
		resNrg2nd := float64(math.MaxFloat32)
		var nlsf0Arr [silkMaxLPCOrder]int16
		var aQ12Arr [silkMaxLPCOrder]int16
		var coefArr [silkMaxLPCOrder]float32
		var lpcResArr [128]float32
		nlsf0Q15, aQ12, coef32, lpcRes := nlsf0Arr[:], aQ12Arr[:], coefArr[:], lpcResArr[:]
		if order > len(nlsf0Arr) {
			nlsf0Q15 = make([]int16, order)
			aQ12 = make([]int16, order)
			coef32 = make([]float32, order)
		}
		resLen := subfrLength - order
		if resLen > len(lpcResArr) {
			lpcRes = make([]float32, resLen)
		}
		nlsf0Q15, aQ12, coef32, lpcRes = nlsf0Q15[:order], aQ12[:order], coef32[:order], lpcRes[:resLen]

		for k := 3; k >= 0; k-- {
			// Interpolate NLSFs for first half and convert to LPC
			if k == 0 {
				aQ12 = nlsfToLPCLibopusInto(aQ12, prevNLSFQ15, order)
			} else {
				silkInterpolate(nlsf0Q15, prevNLSFQ15, targetNLSFQ15, k, order)
				aQ12 = nlsfToLPCLibopusInto(aQ12, nlsf0Q15, order)
			}
			for i := 0; i < order; i++ {
				coef32[i] = float32(aQ12[i]) * (1.0 / 4096.0)
			}

			// Calculate residual energy with LSF interpolation on the two first-half
			// subframes, skipping the discarded cross-subframe warm-up samples.
			kernels.LPCResidual32(lpcRes, x[:subfrLength], coef32)
			e0 := silkEnergyF32(lpcRes)
			kernels.LPCResidual32(lpcRes, x[subfrLength:2*subfrLength], coef32)
			e1 := silkEnergyF32(lpcRes)
			resNrgInterp := float64(float32(e0 + e1))

			// Determine whether current interpolated NLSFs are best so far
			if resNrgInterp < resNrg {
				resNrg = resNrgInterp
				interpFactor = k
			} else if resNrgInterp > resNrg2nd {
				// No reason to continue iterating - residual energies will continue to climb
				break
			}
			resNrg2nd = resNrgInterp
		}
	}

	if interpFactor == 4 {
		// NLSF interpolation is currently inactive, calculate NLSFs from full frame AR coefficients
		silkA2NLSF(targetNLSFQ15, silkFloatToQ16Into(q16Buf[:order], a), order)
	}

	return targetNLSFQ15, interpFactor
}

// lpcAnalysisF32Max covers the longest SILK analysis buffer (the 16 kHz
// pitch-analysis window) without allocating.
const lpcAnalysisF32Max = 1024

// silkLPCAnalysisFilterFLP32 ports silk_LPC_analysis_filter_FLP.
func silkLPCAnalysisFilterFLP32(r, predCoef, s []float64, length, order int) {
	var sBuf, rBuf [lpcAnalysisF32Max]float32
	sf, rf := sBuf[:], rBuf[:]
	if length > len(sBuf) {
		sf, rf = make([]float32, length), make([]float32, length)
	}
	sf, rf = sf[:length], rf[:length]
	kernels.Float64sToFloat32s(sf, s[:length])
	silkLPCAnalysisFilterF32(rf, predCoef, sf, order)
	kernels.Float32sToFloat64s(r[:length], rf)
}

// silkLPCAnalysisFilterF32 is silkLPCAnalysisFilterFLP32 on silk_float
// samples, for len(s) of them. Every tap reads the coefficients as
// silk_float, so they are rounded once.
func silkLPCAnalysisFilterF32(r []float32, predCoef []float64, s []float32, order int) {
	clear(r[:min(max(order, 0), len(s))])
	if order <= 0 || len(s) <= order {
		return
	}
	var coefBuf [silkMaxLPCOrder]float32
	coef := coefBuf[:]
	if order > len(coef) {
		coef = make([]float32, order)
	}
	coef = coef[:order]
	kernels.Float64sToFloat32s(coef, predCoef[:order])
	kernels.LPCResidual32(r[order:len(s)], s, coef)
}
