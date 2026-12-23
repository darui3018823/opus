package silk

import "math"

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
}

func lpcMinInvGain(ltpPredCodGain, codingQuality float64, firstFrameAfterReset bool) float64 {
	if firstFrameAfterReset {
		return 1.0 / maxPredictionPowerGainAfterReset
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

// buildLPCInPre builds the input domain used by libopus find_LPC_FLP. The input
// x is preceding history followed by the current frame; each output subframe is
// order warm-up samples plus the subframe, scaled by the matching inverse gain.
func buildLPCInPre(x []float64, subframeLengths []int, invGains []float64, ltpCoefs [][]float64, pitchLags []int, order int, voiced bool) []float64 {
	return buildLPCInPreInto(nil, x, subframeLengths, invGains, ltpCoefs, pitchLags, order, voiced)
}

// buildLPCInPreInto is buildLPCInPre writing into *buf (grown as needed);
// a nil buf allocates. The result aliases *buf.
func buildLPCInPreInto(buf *[]float64, x []float64, subframeLengths []int, invGains []float64, ltpCoefs [][]float64, pitchLags []int, order int, voiced bool) []float64 {
	if order < 0 {
		order = 0
	}
	frameLen := 0
	for _, n := range subframeLengths {
		if n > 0 {
			frameLen += n
		}
	}
	if frameLen == 0 {
		return nil
	}
	frameStart := len(x) - frameLen
	if frameStart < 0 {
		frameStart = 0
	}
	outLen := frameLen + order*len(subframeLengths)
	var out []float64
	if buf == nil {
		out = make([]float64, outLen)
	} else {
		out = scratchSlice(buf, outLen)
	}
	dst := 0
	cum := 0
	for sf, subLen := range subframeLengths {
		if subLen < 0 {
			subLen = 0
		}
		invGain := float32(1.0)
		if sf < len(invGains) && invGains[sf] != 0 {
			invGain = float32(invGains[sf])
		}
		xPtr := frameStart + cum - order
		if !voiced {
			for i := 0; i < subLen+order; i++ {
				out[dst+i] = float64(float32(sampleAt(x, xPtr+i)) * invGain)
			}
		} else {
			lag := 0
			if sf < len(pitchLags) {
				lag = pitchLags[sf]
			}
			coefs := []float64(nil)
			if sf < len(ltpCoefs) {
				coefs = ltpCoefs[sf]
			}
			for i := 0; i < subLen+order; i++ {
				v := float32(sampleAt(x, xPtr+i))
				if lag > 0 {
					lagPtr := xPtr - lag + i
					for j := 0; j < ltpOrder; j++ {
						b := float32(0.0)
						if j < len(coefs) {
							b = float32(coefs[j])
						}
						v -= float32(b * float32(sampleAt(x, lagPtr+ltpOrder/2-j)))
					}
				}
				out[dst+i] = float64(v * invGain)
			}
		}
		dst += subLen + order
		cum += subLen
	}
	return out
}

func sampleAt(x []float64, idx int) float64 {
	if idx < 0 || idx >= len(x) {
		return 0
	}
	return x[idx]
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
	out := make([][]float64, len(ltpCoeffsQ14))
	backing := make([]float64, len(ltpCoeffsQ14)*ltpOrder)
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
