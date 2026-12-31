package silk

import (
	"math"

	"github.com/darui3018823/opus/internal/kernels"
)

const (
	maxPredictionPowerGain           = 1e4
	maxPredictionPowerGainAfterReset = 1e2
)

type lpcInPreConfig struct {
	input           []float64
	subframeLengths []int
	invGains        []float64
	ltpCoefs        [][]float64
	pitchLags       []int
	ltpPredCodGain  float64
	codingQuality   float64
	voiced          bool
	// lpcInPre is LPC_in_pre in int16 scale, built from the fields above.
	lpcInPre []float32
}

func lpcMinInvGain(ltpPredCodGain, codingQuality float64, firstFrameAfterReset bool) float64 {
	if firstFrameAfterReset {
		return f32(1.0 / c32(maxPredictionPowerGainAfterReset))
	}
	// find_pred_coefs_FLP, in silk_float:
	//   minInvGain = (silk_float)pow(2, LTPredCodGain / 3) / MAX_PREDICTION_POWER_GAIN;
	//   minInvGain /= 0.25f + 0.75f * coding_quality;
	g := f32(math.Pow(2.0, f32(ltpPredCodGain/3)))
	g = f32(g / c32(maxPredictionPowerGain))
	denom := f32(0.25 + f32(0.75*codingQuality))
	if denom <= 0 {
		denom = 0.25
	}
	return f32(g / denom)
}

// lpcInPreScratch holds the buffers of buildLPCInPre32.
type lpcInPreScratch struct {
	x, out []float32
}

// buildLPCInPre builds the input domain used by libopus find_LPC_FLP. The input
// x is preceding history followed by the current frame; each output subframe is
// order warm-up samples plus the subframe, scaled by the matching inverse gain.
func buildLPCInPre(x []float64, subframeLengths []int, invGains []float64, ltpCoefs [][]float64, pitchLags []int, order int, voiced bool) []float64 {
	pre := buildLPCInPre32(new(lpcInPreScratch), x, 1, subframeLengths, invGains, ltpCoefs, pitchLags, order, voiced)
	if pre == nil {
		return nil
	}
	out := make([]float64, len(pre))
	kernels.Float32sToFloat64s(out, pre)
	return out
}

// buildLPCInPre32 is buildLPCInPre in silk_float, with x multiplied by scale,
// a power of two, first. The result lives in s.
func buildLPCInPre32(s *lpcInPreScratch, x []float64, scale float32, subframeLengths []int, invGains []float64, ltpCoefs [][]float64, pitchLags []int, order int, voiced bool) []float32 {
	order = max(order, 0)
	frameLen, maxLag := 0, 0
	for _, n := range subframeLengths {
		frameLen += max(n, 0)
	}
	if frameLen == 0 {
		return nil
	}
	if voiced {
		for _, lag := range pitchLags {
			maxLag = max(maxLag, lag)
		}
	}
	// Samples outside of x read as zero: before it down to the largest lag
	// of the first warm-up, after it for the two taps ahead of a short lag.
	frameStart := max(len(x)-frameLen, 0)
	lead := max(order+maxLag+ltpOrder/2-frameStart, 0)
	need := lead + max(len(x), frameStart+frameLen) + ltpOrder/2
	if cap(s.x) < need {
		s.x = make([]float32, need)
	}
	x32 := s.x[:need]
	clear(x32[:lead])
	clear(x32[lead+len(x):])
	kernels.Float64sToFloat32s(x32[lead:lead+len(x)], x)
	if scale != 1 {
		kernels.Scale(x32, x32, scale)
	}

	return buildLPCInPreFromF32(s, x32, lead+frameStart, frameLen, subframeLengths, invGains, ltpCoefs, pitchLags, order, voiced)
}

// buildLPCInPreF32 builds LPC_in_pre directly from float32 samples already in
// int16 scale (e.g. e.xBuf32[:ltpMem+frameLen]), avoiding float64 copying and
// 32768 scaling.
func buildLPCInPreF32(s *lpcInPreScratch, x []float32, subframeLengths []int, invGains []float64, ltpCoefsQ14 [][5]int16, pitchLags []int, order int, voiced bool) []float32 {
	order = max(order, 0)
	frameLen, maxLag := 0, 0
	for _, n := range subframeLengths {
		frameLen += max(n, 0)
	}
	if frameLen == 0 {
		return nil
	}
	minLag := ltpOrder
	if voiced {
		for _, lag := range pitchLags {
			maxLag = max(maxLag, lag)
			if lag > 0 && lag < minLag {
				minLag = lag
			}
		}
	}
	frameStart := max(len(x)-frameLen, 0)
	lead := max(order+maxLag+ltpOrder/2-frameStart, 0)
	var x32 []float32
	if lead == 0 && (!voiced || minLag >= ltpOrder/2) {
		x32 = x
	} else {
		need := lead + max(len(x), frameStart+frameLen) + ltpOrder/2
		if cap(s.x) < need {
			s.x = make([]float32, need)
		}
		x32 = s.x[:need]
		clear(x32[:lead])
		clear(x32[lead+len(x):])
		copy(x32[lead:], x)
	}

	outLen := frameLen + order*len(subframeLengths)
	if cap(s.out) < outLen {
		s.out = make([]float32, outLen)
	}
	s.out = s.out[:outLen]
	out := s.out
	pos := lead + frameStart - order
	for sf, subLen := range subframeLengths {
		subLen = max(subLen, 0)
		n := subLen + order
		invGain := float32(1.0)
		if sf < len(invGains) && invGains[sf] != 0 {
			invGain = float32(invGains[sf])
		}
		lag := 0
		if voiced && sf < len(pitchLags) {
			lag = pitchLags[sf]
		}
		if lag > 0 {
			var b [ltpOrder]float32
			if sf < len(ltpCoefsQ14) {
				for j := range ltpOrder {
					b[j] = float32(ltpCoefsQ14[sf][j]) * (1.0 / 16384.0)
				}
			}
			kernels.LTPResidual32(out[:n], x32[pos:], x32[pos-lag-ltpOrder/2:], &b, invGain)
		} else {
			kernels.Scale(out[:n], x32[pos:pos+n], invGain)
		}
		out = out[n:]
		pos += subLen
	}
	return s.out
}

func buildLPCInPreFromF32(s *lpcInPreScratch, x32 []float32, framePos, frameLen int, subframeLengths []int, invGains []float64, ltpCoefs [][]float64, pitchLags []int, order int, voiced bool) []float32 {
	outLen := frameLen + order*len(subframeLengths)
	if cap(s.out) < outLen {
		s.out = make([]float32, outLen)
	}
	s.out = s.out[:outLen]
	out := s.out
	pos := framePos - order
	for sf, subLen := range subframeLengths {
		subLen = max(subLen, 0)
		n := subLen + order
		invGain := float32(1.0)
		if sf < len(invGains) && invGains[sf] != 0 {
			invGain = float32(invGains[sf])
		}
		lag := 0
		if voiced && sf < len(pitchLags) {
			lag = pitchLags[sf]
		}
		if lag > 0 {
			var b [ltpOrder]float32
			if sf < len(ltpCoefs) {
				for j := range min(ltpOrder, len(ltpCoefs[sf])) {
					b[j] = float32(ltpCoefs[sf][j])
				}
			}
			kernels.LTPResidual32(out[:n], x32[pos:], x32[pos-lag-ltpOrder/2:], &b, invGain)
		} else {
			kernels.Scale(out[:n], x32[pos:pos+n], invGain)
		}
		out = out[n:]
		pos += subLen
	}
	return s.out
}

func equalSubframeLengths(frameSize, nSubframes int) []int {
	if nSubframes <= 0 {
		return nil
	}
	lengths := make([]int, nSubframes)
	base := frameSize / nSubframes
	for i := range lengths {
		lengths[i] = base
	}
	return lengths
}

func invGainsFromIndices(gainIndices []int) []float64 {
	inv := make([]float64, len(gainIndices))
	for i, idx := range gainIndices {
		gain := float64(silkGainDequantQ16(idx)) / 65536.0
		if gain <= 0 {
			inv[i] = 1
		} else {
			inv[i] = 1.0 / gain
		}
	}
	return inv
}

func ltpQ14ToFloat(ltpCoeffsQ14 [][5]int16) [][]float64 {
	return ltpQ14ToFloatInto(make([][]float64, len(ltpCoeffsQ14)), make([]float64, len(ltpCoeffsQ14)*ltpOrder), ltpCoeffsQ14)
}

func ltpQ14ToFloatInto(rows [][]float64, backing []float64, ltpCoeffsQ14 [][5]int16) [][]float64 {
	n := len(ltpCoeffsQ14)
	if n == 0 {
		return nil
	}
	out := rows[:n]
	backing = backing[:n*ltpOrder]
	for sf, coeffs := range ltpCoeffsQ14 {
		out[sf] = backing[sf*ltpOrder : (sf+1)*ltpOrder : (sf+1)*ltpOrder]
		for k := 0; k < ltpOrder; k++ {
			out[sf][k] = float64(coeffs[k]) / 16384.0
		}
	}
	return out
}

// lastHalfBurgNLSF runs Burg LPC analysis over the last half of a stacked
// LPC_in_pre buffer. Each stacked subframe is subfrLength samples long,
// including the order-sample warm-up prefix used by find_LPC_FLP.
func lastHalfBurgNLSF(preSignal []float64, subfrLength, order, nbSubfr int, minInvGain float64) ([]int16, []float64) {
	if order <= 0 || subfrLength <= order || nbSubfr < 2 {
		return nil, nil
	}
	halfSubfr := nbSubfr / 2
	if halfSubfr <= 0 {
		return nil, nil
	}
	start := (nbSubfr - halfSubfr) * subfrLength
	need := start + halfSubfr*subfrLength
	if start < 0 || need > len(preSignal) {
		return nil, nil
	}
	if minInvGain <= 0 {
		minInvGain = lpcMinInvGain(0, 1, false)
	}
	a, _ := silkBurgModifiedFLP(preSignal[start:need], minInvGain, subfrLength, halfSubfr, order)
	nlsf := silkA2NLSFFLP(a, order)
	return nlsf, a
}

func (e *Encoder) lpcInPreInput(signal []float64) []float64 {
	return e.lpcInPreInputInto(nil, signal)
}

// lpcInPreInputInto is lpcInPreInput writing into *dst (grown as needed);
// a nil dst allocates. The result aliases *dst.
func (e *Encoder) lpcInPreInputInto(dst *[]float64, signal []float64) []float64 {
	histLen := len(e.pitchHist)
	if histLen < e.lpcOrder {
		histLen = e.lpcOrder
	}
	var buf []float64
	if dst == nil {
		buf = make([]float64, histLen+len(signal))
	} else {
		buf = scratchSlice(dst, histLen+len(signal))
	}
	if len(e.pitchHist) >= histLen {
		copy(buf[:histLen], e.pitchHist[len(e.pitchHist)-histLen:])
	} else {
		copy(buf[histLen-len(e.pitchHist):histLen], e.pitchHist)
	}
	copy(buf[histLen:], signal)
	return buf
}
