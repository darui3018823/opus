package silk

import (
	"math"
	"sort"

	"github.com/darui3018823/opus/internal/kernels"
)

const (
	nlsfQuantMaxAmplitude     = 4
	nlsfQuantMaxAmplitudeExt  = 10
	nlsfQuantLevelAdjQ10      = 102
	nlsfQuantDelDecStates     = 4
	nlsfQuantDelDecStatesLog2 = 2
	nlsfWeightQ               = 2
	defaultNLSFQuantSurvivors = 6
)

func (e *Encoder) nlsfMuQ20() int32 {
	speechQ8 := int32(math.Round(e.speechActivity * 256.0))
	if speechQ8 < 0 {
		speechQ8 = 0
	}
	if speechQ8 > 256 {
		speechQ8 = 256
	}
	mu := int32(3146) + int32((int64(-268435)*int64(speechQ8))>>16)
	if e.nSubframes == 2 {
		mu += mu >> 1
	}
	if mu < 1 {
		return 1
	}
	if mu > 5243 {
		return 5243
	}
	return mu
}

func (e *Encoder) nlsfQuantSurvivors() int {
	switch {
	case e.complexity < 1:
		return 2
	case e.complexity < 2:
		return 3
	case e.complexity < 3:
		return 2
	case e.complexity < 4:
		return 4
	case e.complexity < 6:
		return 6
	case e.complexity < 8:
		return 8
	default:
		return 16
	}
}

func (e *Encoder) faithfulNLSFEncode(targetQ15 []int16, cb *nlsfCBParams, signalType int) (int, []int, []int16) {
	weights := silkNLSFWeightsLaroia(targetQ15)
	cb1Idx, rawIdx := silkNLSFEncode(targetQ15, cb, weights, e.nlsfMuQ20(), e.nlsfQuantSurvivors(), signalType)
	nlsfQ15 := reconstructNLSFQ15(cb, cb1Idx, rawIdx)
	return cb1Idx, rawIdx, nlsfQ15
}

func silkNLSFWeightsLaroia(nlsfQ15 []int16) []int16 {
	return silkNLSFWeightsLaroiaInto(make([]int16, len(nlsfQ15)), nlsfQ15)
}

func silkNLSFWeightsLaroiaInto(out, nlsfQ15 []int16) []int16 {
	order := len(nlsfQ15)
	out = out[:order]
	if order == 0 {
		return out
	}
	scale := int32(1) << (15 + nlsfWeightQ)
	tmp1 := int32(nlsfQ15[0])
	if tmp1 < 1 {
		tmp1 = 1
	}
	tmp1 = scale / tmp1
	tmp2 := int32(1)
	if order > 1 {
		tmp2 = int32(nlsfQ15[1]) - int32(nlsfQ15[0])
		if tmp2 < 1 {
			tmp2 = 1
		}
	}
	tmp2 = scale / tmp2
	out[0] = clampInt16(tmp1 + tmp2)

	for k := 1; k < order-1; k += 2 {
		tmp1 = int32(nlsfQ15[k+1]) - int32(nlsfQ15[k])
		if tmp1 < 1 {
			tmp1 = 1
		}
		tmp1 = scale / tmp1
		out[k] = clampInt16(tmp1 + tmp2)

		tmp2 = int32(nlsfQ15[k+2]) - int32(nlsfQ15[k+1])
		if tmp2 < 1 {
			tmp2 = 1
		}
		tmp2 = scale / tmp2
		out[k+1] = clampInt16(tmp1 + tmp2)
	}

	tmp1 = int32(1<<15) - int32(nlsfQ15[order-1])
	if tmp1 < 1 {
		tmp1 = 1
	}
	tmp1 = scale / tmp1
	out[order-1] = clampInt16(tmp1 + tmp2)
	return out
}

// nlsfMaxCBEntries bounds the first-stage codebook size (32 in libopus).
const nlsfMaxCBEntries = 32

func silkNLSFEncode(targetQ15 []int16, cb *nlsfCBParams, weightsQ2 []int16, muQ20 int32, nSurvivors, signalType int) (int, []int) {
	return silkNLSFEncodeInto(make([]int, cb.order), targetQ15, cb, weightsQ2, muQ20, nSurvivors, signalType)
}

func silkNLSFEncodeInto(bestRaw []int, targetQ15 []int16, cb *nlsfCBParams, weightsQ2 []int16, muQ20 int32, nSurvivors, signalType int) (int, []int) {
	order := cb.order
	if cap(bestRaw) < order {
		bestRaw = make([]int, order)
	} else {
		bestRaw = bestRaw[:order]
		clear(bestRaw)
	}
	if len(targetQ15) < order {
		return 0, bestRaw
	}
	if order > silkMaxLPCOrder || cb.nEntries > nlsfMaxCBEntries {
		return silkNLSFEncodeGeneric(targetQ15, cb, weightsQ2, muQ20, nSurvivors, signalType)
	}
	var targetArr [silkMaxLPCOrder]int16
	target := targetArr[:order]
	copy(target, targetQ15[:order])
	silkNLSFStabilize(target, cb.deltaMinQ15, order)
	if nSurvivors <= 0 {
		nSurvivors = defaultNLSFQuantSurvivors
	}
	if nSurvivors > cb.nEntries {
		nSurvivors = cb.nEntries
	}

	var errArr [nlsfMaxCBEntries]int64
	errQ24 := silkNLSFVQErrorsInto(errArr[:cb.nEntries], target, cb)
	// Stable insertion sort of the codebook indices by error: equal errors
	// keep the lower index first, as sort.SliceStable does.
	var survArr [nlsfMaxCBEntries]int
	survivors := survArr[:cb.nEntries]
	for i := range survivors {
		k := i
		for k > 0 && errQ24[i] < errQ24[survivors[k-1]] {
			survivors[k] = survivors[k-1]
			k--
		}
		survivors[k] = i
	}
	survivors = survivors[:nSurvivors]

	vectors := cb.searchVectors()
	bestCB1 := survivors[0]
	bestRD := int64(math.MaxInt64)
	search := kernels.NLSFSearch{
		StepQ16:   int16(cb.quantStepSizeQ16),
		InvStepQ6: int16(cb.invQuantStepSizeQ6),
		MuQ20:     int32(int16(muQ20)),
	}
	// Precompute dividend normalization for weightsQ2 once across all survivors.
	var wHeadrmArr [silkMaxLPCOrder]int
	var wNrmArr [silkMaxLPCOrder]int32
	for i := range target {
		a32 := int32(weightsQ2[i])
		headrm := silkCLZ32(silkAbs32(a32)) - 1
		wHeadrmArr[i] = headrm
		wNrmArr[i] = a32 << headrm
	}
	errQ10 := cb.quantStepSizeQ16*5>>8 + 4
	errQ10Sq := int64(errQ10 * errQ10)
	peakLimit := nlsfSearchPeakSteps * cb.quantStepSizeQ16 >> 6
	canStop := muQ20 > 0 && muQ20 <= math.MaxInt16
	icdf := cb.cb1ICDF[(signalType>>1)*cb.nEntries:]
	for _, cb1 := range survivors {
		v := &vectors[cb1]
		var peak, weight int32
		for i, t := range target {
			res := int32(int16((int64(int32(t)-int32(v.nlsfQ15[i])) * int64(v.weightQ9[i])) >> 14))
			d := &v.div[i]
			nrm := wNrmArr[i]
			inv := int64(d.inv)
			result := int32((int64(nrm) * inv) >> 16)
			nrm -= int32((int64(d.nrm)*int64(result))>>32) << 3
			result += int32((int64(nrm) * inv) >> 16)
			shift := int(d.shift) + wHeadrmArr[i]
			var w int32
			if shift >= 0 {
				if shift < 32 {
					w = result >> shift
				}
			} else {
				w = silkLShiftSat32(result, -shift)
			}
			w = min(max(w, 1), math.MaxInt16)
			search.XQ10[i] = int16(res)
			search.WQ5[i] = w
			peak = max(peak, res, -res)
			weight += w
		}

		probQ8 := int32(0)
		if cb1 == 0 {
			probQ8 = 256 - int32(icdf[0])
		} else {
			probQ8 = int32(icdf[cb1-1]) - int32(icdf[cb1])
		}
		bitsQ7 := int64((8 << 7) - silkLin2Log(probQ8))
		cb1RD := bitsQ7 * int64(muQ20>>2)

		// Stop the search once it cannot beat the best vector so far. That
		// takes costs that only grow, so rule out that they overflow: up to
		// this peak every residual is in reach of the quantiser, and its
		// error below 5/4 steps.
		search.Limit = math.MaxInt64
		if bestRD != math.MaxInt64 && canStop && peak <= peakLimit &&
			int64(weight)*errQ10Sq < 1<<30 {
			search.Limit = bestRD - cb1RD
		}
		rd32, status := search.Run(&v.shape, order)
		rd := int64(rd32)
		switch status {
		case kernels.NLSFAbandoned:
			continue
		case kernels.NLSFOverflow:
			var wArr [silkMaxLPCOrder]int16
			for i := range target {
				wArr[i] = int16(search.WQ5[i])
			}
			ecIx, predQ8 := nlsfUnpack(cb, cb1)
			var raw []int
			raw, rd = silkNLSFDelDecQuant(search.XQ10[:order], wArr[:order], predQ8, ecIx, cb.cb2RatesQ5, cb.quantStepSizeQ16, cb.invQuantStepSizeQ6, muQ20)
			if rd += cb1RD; rd < bestRD {
				bestRD, bestCB1 = rd, cb1
				copy(bestRaw, raw)
			}
			continue
		}
		if rd += cb1RD; rd < bestRD {
			bestRD, bestCB1 = rd, cb1
			search.Path(bestRaw)
		}
	}
	return bestCB1, bestRaw
}

// nlsfSearchPeakSteps is the largest residual, in quantisation steps, for
// which the search of silkNLSFEncode may stop early. The prediction from a
// value in reach adds less than that value again plus the error, so the
// quantiser, reaching beyond eight steps, covers what is left.
const nlsfSearchPeakSteps = 3

// nlsfSearchVector holds what silkNLSFEncode derives from a stage-1 vector.
type nlsfSearchVector struct {
	nlsfQ15  [silkMaxLPCOrder]int16
	weightQ9 [silkMaxLPCOrder]int16
	div      [silkMaxLPCOrder]varQDivisor // the squared weights
	shape    kernels.NLSFShape
}

// searchVectors returns the table of all stage-1 vectors of cb.
func (cb *nlsfCBParams) searchVectors() []nlsfSearchVector {
	cb.vectorsOnce.Do(func() {
		cb.vectors = make([]nlsfSearchVector, cb.nEntries)
		for cb1 := range cb.vectors {
			v := &cb.vectors[cb1]
			for i := 0; i < cb.order; i++ {
				w := cb.cb1WghtQ9[cb1*cb.order+i]
				v.nlsfQ15[i] = int16(cb.cb1Q8[cb1*cb.order+i]) << 7
				v.weightQ9[i] = w
				v.div[i] = newVarQDivisor(int32(w)*int32(w), 21)
			}
			ecIx, predQ8 := nlsfUnpack(cb, cb1)
			v.shape.Set(predQ8, ecIx, cb.cb2RatesQ5)
		}
	})
	return cb.vectors
}

// varQDivisor is silk_DIV32_varQ with the work that depends only on the
// divisor done in advance.
type varQDivisor struct {
	nrm   int32
	shift int32 // of the result, less the headroom of the dividend
	inv   int16
}

func newVarQDivisor(b32 int32, qres int) varQDivisor {
	headrm := silkCLZ32(silkAbs32(b32)) - 1
	nrm := b32 << headrm
	return varQDivisor{nrm: nrm, shift: int32(29 - headrm - qres), inv: int16((math.MaxInt32 >> 2) / int(nrm>>16))}
}

func (d *varQDivisor) divideNorm(nrm int32, headrm int) int32 {
	inv := int64(d.inv)
	result := int32((int64(nrm) * inv) >> 16)
	nrm -= int32((int64(d.nrm)*int64(result))>>32) << 3
	result += int32((int64(nrm) * inv) >> 16)
	shift := int(d.shift) + headrm
	if shift < 0 {
		return silkLShiftSat32(result, -shift)
	}
	if shift < 32 {
		return result >> shift
	}
	return 0
}

func (d *varQDivisor) divide(a32 int32) int32 {
	headrm := silkCLZ32(silkAbs32(a32)) - 1
	return d.divideNorm(a32<<headrm, headrm)
}

// silkNLSFEncodeGeneric is silkNLSFEncode for codebooks beyond the fixed
// array bounds (none in libopus).
func silkNLSFEncodeGeneric(targetQ15 []int16, cb *nlsfCBParams, weightsQ2 []int16, muQ20 int32, nSurvivors, signalType int) (int, []int) {
	order := cb.order
	if len(targetQ15) < order {
		return 0, make([]int, order)
	}
	target := append([]int16(nil), targetQ15[:order]...)
	silkNLSFStabilize(target, cb.deltaMinQ15, order)
	if nSurvivors <= 0 {
		nSurvivors = defaultNLSFQuantSurvivors
	}
	if nSurvivors > cb.nEntries {
		nSurvivors = cb.nEntries
	}

	errQ24 := silkNLSFVQErrors(target, cb)
	survivors := make([]int, cb.nEntries)
	for i := range survivors {
		survivors[i] = i
	}
	sort.SliceStable(survivors, func(i, j int) bool {
		return errQ24[survivors[i]] < errQ24[survivors[j]]
	})
	survivors = survivors[:nSurvivors]

	bestCB1 := survivors[0]
	bestRaw := make([]int, order)
	bestRD := int64(math.MaxInt64)
	for _, cb1 := range survivors {
		resQ10 := make([]int16, order)
		wAdjQ5 := make([]int16, order)
		for i := 0; i < order; i++ {
			cb1ValQ15 := int32(cb.cb1Q8[cb1*order+i]) << 7
			wQ9 := int32(cb.cb1WghtQ9[cb1*order+i])
			resQ10[i] = int16((int64(int32(target[i])-cb1ValQ15) * int64(wQ9)) >> 14)
			den := int32(wQ9 * wQ9)
			if den <= 0 {
				wAdjQ5[i] = 1
			} else {
				w := int64(silkDIV32VarQ(int32(weightsQ2[i]), den, 21))
				if w < 1 {
					w = 1
				}
				if w > math.MaxInt16 {
					w = math.MaxInt16
				}
				wAdjQ5[i] = int16(w)
			}
		}

		var ecIxArr [silkMaxLPCOrder]int
		var predQ8Arr [silkMaxLPCOrder]uint8
		var ecIx []int
		var predQ8 []uint8
		if cb.order <= silkMaxLPCOrder {
			ecIx, predQ8 = nlsfUnpackInto(cb, cb1, ecIxArr[:cb.order], predQ8Arr[:cb.order])
		} else {
			ecIx, predQ8 = nlsfUnpack(cb, cb1)
		}
		raw, rd := silkNLSFDelDecQuant(resQ10, wAdjQ5, predQ8, ecIx, cb.cb2RatesQ5, cb.quantStepSizeQ16, cb.invQuantStepSizeQ6, muQ20)

		icdf := cb.cb1ICDF[(signalType>>1)*cb.nEntries:]
		probQ8 := int32(0)
		if cb1 == 0 {
			probQ8 = 256 - int32(icdf[0])
		} else {
			probQ8 = int32(icdf[cb1-1]) - int32(icdf[cb1])
		}
		bitsQ7 := int64((8 << 7) - silkLin2Log(probQ8))
		rd += bitsQ7 * int64(muQ20>>2)
		if rd < bestRD {
			bestRD = rd
			bestCB1 = cb1
			bestRaw = raw
		}
	}
	return bestCB1, bestRaw
}

func silkNLSFVQErrors(target []int16, cb *nlsfCBParams) []int64 {
	return silkNLSFVQErrorsInto(make([]int64, cb.nEntries), target, cb)
}

// silkNLSFVQErrorsInto is silkNLSFVQErrors writing into errs (cb.nEntries).
func silkNLSFVQErrorsInto(errs []int64, target []int16, cb *nlsfCBParams) []int64 {
	kernels.NLSFVQErrors(errs[:cb.nEntries], target[:cb.order], cb.cb1Q8, cb.cb1WghtQ9, cb.order)
	return errs
}

func silkNLSFDelDecQuant(xQ10, wQ5 []int16, predCoefQ8 []uint8, ecIx []int, ecRatesQ5 []uint8, quantStepSizeQ16, invQuantStepSizeQ6, muQ20 int32) ([]int, int64) {
	out0Table, out1Table := nlsfDelDecOutTables(quantStepSizeQ16)
	raw := make([]int, len(xQ10))
	rd := silkNLSFDelDecQuantInto(raw, xQ10, wQ5, predCoefQ8, ecIx, ecRatesQ5, &out0Table, &out1Table, invQuantStepSizeQ6, muQ20)
	return raw, rd
}

// nlsfDelDecOutTables returns the reconstruction levels of the delayed
// decision quantizer for one codebook step size (silk_NLSF_del_dec_quant's
// out0_Q10_table and out1_Q10_table).
func nlsfDelDecOutTables(quantStepSizeQ16 int32) (out0Table, out1Table [2 * nlsfQuantMaxAmplitudeExt]int32) {
	for i := -nlsfQuantMaxAmplitudeExt; i <= nlsfQuantMaxAmplitudeExt-1; i++ {
		out0 := int32(i << 10)
		out1 := out0 + 1024
		switch {
		case i > 0:
			out0 -= nlsfQuantLevelAdjQ10
			out1 -= nlsfQuantLevelAdjQ10
		case i == 0:
			out1 -= nlsfQuantLevelAdjQ10
		case i == -1:
			out0 += nlsfQuantLevelAdjQ10
		default:
			out0 += nlsfQuantLevelAdjQ10
			out1 += nlsfQuantLevelAdjQ10
		}
		slot := i + nlsfQuantMaxAmplitudeExt
		out0Table[slot] = int32((int64(out0) * int64(quantStepSizeQ16)) >> 16)
		out1Table[slot] = int32((int64(out1) * int64(quantStepSizeQ16)) >> 16)
	}
	return out0Table, out1Table
}

// silkNLSFDelDecQuantInto is silkNLSFDelDecQuant writing the indices into raw
// (len(xQ10)) with precomputed reconstruction tables.
func silkNLSFDelDecQuantInto(raw []int, xQ10, wQ5 []int16, predCoefQ8 []uint8, ecIx []int, ecRatesQ5 []uint8, out0Table, out1Table *[2 * nlsfQuantMaxAmplitudeExt]int32, invQuantStepSizeQ6, muQ20 int32) int64 {
	order := len(xQ10)
	// Indices stay within ±(NLSF_QUANT_MAX_AMPLITUDE_EXT + 2), so int8 keeps
	// the survivor copies to 16 bytes.
	var ind [nlsfQuantDelDecStates][silkMaxLPCOrder]int8
	var prevOutQ10 [2 * nlsfQuantDelDecStates]int16
	var rdQ25 [2 * nlsfQuantDelDecStates]int32
	nStates := 1
	for i := order - 1; i >= 0; i-- {
		inQ10 := int32(xQ10[i])
		for j := 0; j < nStates; j++ {
			predQ10 := (int32(int16(predCoefQ8[i])) * int32(prevOutQ10[j])) >> 8
			resQ10 := inQ10 - predQ10
			indTmp := int((int64(invQuantStepSizeQ6) * int64(resQ10)) >> 16)
			indTmp = clampInt(indTmp, -nlsfQuantMaxAmplitudeExt, nlsfQuantMaxAmplitudeExt-1)
			ind[j][i] = int8(indTmp)

			out0Q10 := int16(out0Table[indTmp+nlsfQuantMaxAmplitudeExt] + predQ10)
			out1Q10 := int16(out1Table[indTmp+nlsfQuantMaxAmplitudeExt] + predQ10)
			prevOutQ10[j] = out0Q10
			prevOutQ10[j+nStates] = out1Q10

			rate0Q5, rate1Q5 := nlsfResidualRatesQ5(indTmp, ecIx[i], ecRatesQ5)
			rdTmp := rdQ25[j]
			diffQ10 := int32(int16(inQ10 - int32(out0Q10)))
			distQ25 := rdTmp + int32(int16(diffQ10))*int32(int16(diffQ10))*int32(wQ5[i])
			rdQ25[j] = distQ25 + int32(int16(muQ20))*int32(int16(rate0Q5))
			diffQ10 = int32(int16(inQ10 - int32(out1Q10)))
			distQ25 = rdTmp + int32(int16(diffQ10))*int32(int16(diffQ10))*int32(wQ5[i])
			rdQ25[j+nStates] = distQ25 + int32(int16(muQ20))*int32(int16(rate1Q5))
		}

		if nStates <= nlsfQuantDelDecStates/2 {
			for j := 0; j < nStates; j++ {
				ind[j+nStates][i] = ind[j][i] + 1
			}
			nStates <<= 1
			for j := nStates; j < nlsfQuantDelDecStates; j++ {
				ind[j] = ind[j-nStates]
			}
			continue
		}

		var indSort [nlsfQuantDelDecStates]int
		var rdMinQ25 [nlsfQuantDelDecStates]int32
		var rdMaxQ25 [nlsfQuantDelDecStates]int32
		// The comparisons in this sort are close to random, so the swaps
		// and the min/max searches use masks instead of branches.
		for j := 0; j < nlsfQuantDelDecStates; j++ {
			a, b := rdQ25[j], rdQ25[j+nlsfQuantDelDecStates]
			m := -nlsfGreater(a, b) // all ones: swap the pair
			d := (a ^ b) & m
			rdQ25[j], rdQ25[j+nlsfQuantDelDecStates] = a^d, b^d
			rdMinQ25[j], rdMaxQ25[j] = a^d, b^d
			p, q := prevOutQ10[j], prevOutQ10[j+nlsfQuantDelDecStates]
			dp := (p ^ q) & int16(m)
			prevOutQ10[j], prevOutQ10[j+nlsfQuantDelDecStates] = p^dp, q^dp
			indSort[j] = j + nlsfQuantDelDecStates&int(m)
		}
		for {
			minMaxQ25 := int32(math.MaxInt32)
			maxMinQ25 := int32(0)
			indMinMax, indMaxMin := 0, 0
			for j := 0; j < nlsfQuantDelDecStates; j++ {
				v := rdMaxQ25[j]
				m := -nlsfGreater(minMaxQ25, v)
				minMaxQ25 ^= (minMaxQ25 ^ v) & m
				indMinMax ^= (indMinMax ^ j) & int(m)
				v = rdMinQ25[j]
				m = -nlsfGreater(v, maxMinQ25)
				maxMinQ25 ^= (maxMinQ25 ^ v) & m
				indMaxMin ^= (indMaxMin ^ j) & int(m)
			}
			if minMaxQ25 >= maxMinQ25 {
				break
			}
			indSort[indMaxMin] = indSort[indMinMax] ^ nlsfQuantDelDecStates
			rdQ25[indMaxMin] = rdQ25[indMinMax+nlsfQuantDelDecStates]
			prevOutQ10[indMaxMin] = prevOutQ10[indMinMax+nlsfQuantDelDecStates]
			rdMinQ25[indMaxMin] = 0
			rdMaxQ25[indMinMax] = math.MaxInt32
			ind[indMaxMin] = ind[indMinMax]
		}
		for j := 0; j < nlsfQuantDelDecStates; j++ {
			ind[j][i] += int8(indSort[j] >> nlsfQuantDelDecStatesLog2)
		}
	}

	best := 0
	minQ25 := int32(math.MaxInt32)
	for j := 0; j < 2*nlsfQuantDelDecStates; j++ {
		if minQ25 > rdQ25[j] {
			minQ25 = rdQ25[j]
			best = j
		}
	}
	for i, v := range ind[best&(nlsfQuantDelDecStates-1)][:order] {
		raw[i] = int(v)
	}
	raw[0] += best >> nlsfQuantDelDecStatesLog2
	return int64(minQ25)
}

func nlsfResidualRatesQ5(indTmp, ecIx int, ecRatesQ5 []uint8) (int32, int32) {
	switch {
	case indTmp+1 >= nlsfQuantMaxAmplitude:
		if indTmp+1 == nlsfQuantMaxAmplitude {
			return int32(ecRatesQ5[ecIx+indTmp+nlsfQuantMaxAmplitude]), 280
		}
		rate0 := int32(280 - 43*nlsfQuantMaxAmplitude + 43*indTmp)
		return rate0, rate0 + 43
	case indTmp <= -nlsfQuantMaxAmplitude:
		if indTmp == -nlsfQuantMaxAmplitude {
			return 280, int32(ecRatesQ5[ecIx+indTmp+1+nlsfQuantMaxAmplitude])
		}
		rate0 := int32(280 - 43*nlsfQuantMaxAmplitude - 43*indTmp)
		return rate0, rate0 - 43
	default:
		return int32(ecRatesQ5[ecIx+indTmp+nlsfQuantMaxAmplitude]), int32(ecRatesQ5[ecIx+indTmp+1+nlsfQuantMaxAmplitude])
	}
}

func nlsfUnpack(cb *nlsfCBParams, cb1Idx int) ([]int, []uint8) {
	return nlsfUnpackInto(cb, cb1Idx, make([]int, cb.order), make([]uint8, cb.order))
}

// nlsfUnpackInto is nlsfUnpack writing into ecIx and predQ8 (cb.order long).
func nlsfUnpackInto(cb *nlsfCBParams, cb1Idx int, ecIx []int, predQ8 []uint8) ([]int, []uint8) {
	ecSelBase := cb1Idx * (cb.order / 2)
	for i := 0; i < cb.order; i += 2 {
		entry := cb.cb2Select[ecSelBase+i/2]
		ecIx[i] = ((int(entry) >> 1) & 7) * (2*nlsfQuantMaxAmplitude + 1)
		predQ8[i] = cb.predQ8[i+int(entry&1)*(cb.order-1)]
		ecIx[i+1] = ((int(entry) >> 5) & 7) * (2*nlsfQuantMaxAmplitude + 1)
		predQ8[i+1] = cb.predQ8[i+int((entry>>4)&1)*(cb.order-1)+1]
	}
	return ecIx, predQ8
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func clampInt16(v int32) int16 {
	if v > math.MaxInt16 {
		return math.MaxInt16
	}
	if v < math.MinInt16 {
		return math.MinInt16
	}
	return int16(v)
}

// silkProcessNLSFs ports libopus silk_process_NLSFs (silk/process_NLSFs.c).
// It computes Laroia weights, merges interpolated first-half weights if
// interpFactor < 4, encodes NLSFs via RD search (silkNLSFEncode), and
// reconstructs LPC prediction coefficients (predCoefQ12[1] for 2nd half,
// predCoefQ12[0] for 1st half).
func (e *Encoder) silkProcessNLSFs(
	cb *nlsfCBParams,
	targetNLSFQ15, prevNLSFQ15 []int16,
	interpFactor, signalType int,
) (cb1Idx int, rawIdx []int, nlsfQ15 []int16, predCoefQ12 [2][]int16) {
	order := cb.order
	doInterpolate := (interpFactor < 4) && len(prevNLSFQ15) == order

	var weightsArr, nlsf0TempArr, weights0TempArr [silkMaxLPCOrder]int16
	weightsBuf, nlsf0TempBuf, weights0TempBuf := weightsArr[:], nlsf0TempArr[:], weights0TempArr[:]
	if order > silkMaxLPCOrder {
		weightsBuf = make([]int16, order)
		nlsf0TempBuf = make([]int16, order)
		weights0TempBuf = make([]int16, order)
	}

	// Calculate NLSF weights (Laroia weights)
	weightsQW := silkNLSFWeightsLaroiaInto(weightsBuf[:order], targetNLSFQ15)

	// Update NLSF weights for interpolated NLSFs (silk/process_NLSFs.c:73-86)
	if doInterpolate {
		nlsf0TempQ15 := nlsf0TempBuf[:order]
		silkInterpolate(nlsf0TempQ15, prevNLSFQ15, targetNLSFQ15, interpFactor, order)
		weights0TempQW := silkNLSFWeightsLaroiaInto(weights0TempBuf[:order], nlsf0TempQ15)
		iSqrQ15 := (int32(interpFactor) * int32(interpFactor)) << 11
		for i := 0; i < order; i++ {
			wMerged := (int32(weightsQW[i]) >> 1) + ((int32(weights0TempQW[i]) * iSqrQ15) >> 16)
			if wMerged < 1 {
				wMerged = 1
			}
			weightsQW[i] = int16(wMerged)
		}
	}

	sc := &e.frameScratch
	var rawBuf []int
	var q15Buf, pred0Buf, pred1Buf []int16
	if order <= silkMaxLPCOrder {
		rawBuf = sc.nlsfRawIdx[:order]
		q15Buf = sc.nlsfQ15[:order]
		pred0Buf = sc.nlsfPredQ12[0][:order]
		pred1Buf = sc.nlsfPredQ12[1][:order]
	} else {
		rawBuf = make([]int, order)
		q15Buf = make([]int16, order)
		pred0Buf = make([]int16, order)
		pred1Buf = make([]int16, order)
	}

	cb1Idx, rawIdx = silkNLSFEncodeInto(rawBuf, targetNLSFQ15, cb, weightsQW, e.nlsfMuQ20(), e.nlsfQuantSurvivors(), signalType)
	nlsfQ15 = reconstructNLSFQ15Into(q15Buf, cb, cb1Idx, rawIdx)

	// Convert quantized NLSFs back to LPC coefficients (predCoefQ12[1] = 2nd half)
	predCoefQ12[1] = nlsfToLPCLibopusInto(pred1Buf, nlsfQ15, order)

	if doInterpolate {
		// Calculate interpolated, quantized NLSF vector for the first half
		nlsf0TempQ15 := nlsf0TempBuf[:order]
		silkInterpolate(nlsf0TempQ15, prevNLSFQ15, nlsfQ15, interpFactor, order)
		predCoefQ12[0] = nlsfToLPCLibopusInto(pred0Buf, nlsf0TempQ15, order)
	} else {
		predCoefQ12[0] = pred0Buf
		copy(predCoefQ12[0], predCoefQ12[1])
	}

	return cb1Idx, rawIdx, nlsfQ15, predCoefQ12
}

// nlsfGreater returns 1 if a > b and 0 otherwise, without a branch.
func nlsfGreater(a, b int32) int32 {
	var r int32
	if a > b {
		r = 1
	}
	return r
}
