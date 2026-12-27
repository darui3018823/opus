package celt

import "math"

// Float32-faithful ports of the libopus float build's band analysis
// (celt/bands.c compute_band_energies / normalise_bands and
// celt/quant_bands.c amp2Log2). libopus is built without FLOAT_APPROX, so
// celt_sqrt is (float)sqrt(x) and celt_log2 is (float)(log2(e)*log(x)).

// bandEnergy32 mirrors compute_band_energies: 1e-27f plus the sequential
// float32 inner product of the band's MDCT coefficients, then celt_sqrt.
func bandEnergy32(coeffs []float32) float32 {
	_, s := sumSquares2(nil, coeffs)
	return energyAmp(s)
}

// energyAmp turns a band's sum of squares into its amplitude. The sum starts
// from zero and the floor is added last, as in libopus: starting the sum at
// 1e-27 rounds differently for the tiny energies of a band that is almost
// silent.
func energyAmp(sum float32) float32 {
	return float32(math.Sqrt(float64(float32(1e-27) + sum)))
}

// sumSquares2 returns the float32 sums of the squares of a and b, each added
// in index order. len(a) must not exceed len(b). A single sum only advances
// once per addition latency, so two run at once.
func sumSquares2(a, b []float32) (sa, sb float32) {
	head := b[:len(a)]
	for i, x := range a {
		y := head[i]
		sa += float32(x * x)
		sb += float32(y * y)
	}
	for _, y := range b[len(a):] {
		sb += float32(y * y)
	}
	return sa, sb
}

// sumSquares4 is sumSquares2 for the pairs (a0, b0) and (a1, b1), where a0
// and a1, and b0 and b1, have the same length.
func sumSquares4(a0, a1, b0, b1 []float32) (sa0, sa1, sb0, sb1 float32) {
	a1 = a1[:len(a0)]
	b1 = b1[:len(b0)]
	h0, h1 := b0[:len(a0)], b1[:len(a0)]
	for i, x0 := range a0 {
		x1, y0, y1 := a1[i], h0[i], h1[i]
		sa0 += float32(x0 * x0)
		sa1 += float32(x1 * x1)
		sb0 += float32(y0 * y0)
		sb1 += float32(y1 * y1)
	}
	t0, t1 := b0[len(a0):], b1[len(a0):]
	t1 = t1[:len(t0)]
	for i, y0 := range t0 {
		y1 := t1[i]
		sb0 += float32(y0 * y0)
		sb1 += float32(y1 * y1)
	}
	return sa0, sa1, sb0, sb1
}

// bandAmplitudes sets amp[c][i] to bandEnergy32 of band i of coeffs[c] for
// one or two channels at LM lm. The bands are taken in pairs from the top,
// where a pair's widths are closest.
func bandAmplitudes(amp *[2][NumBands48000]float32, coeffs [][]float32, lm int) {
	band := func(c, i int) []float32 {
		return coeffs[c][int(EBands48000[i])<<uint(lm) : int(EBands48000[i+1])<<uint(lm)]
	}
	i := NumBands48000 - 1
	for ; i > 0; i -= 2 {
		if len(coeffs) == 2 {
			a0, a1, b0, b1 := sumSquares4(band(0, i-1), band(1, i-1), band(0, i), band(1, i))
			amp[0][i-1], amp[1][i-1] = energyAmp(a0), energyAmp(a1)
			amp[0][i], amp[1][i] = energyAmp(b0), energyAmp(b1)
		} else {
			a, b := sumSquares2(band(0, i-1), band(0, i))
			amp[0][i-1], amp[0][i] = energyAmp(a), energyAmp(b)
		}
	}
	for c := range coeffs {
		amp[c][0] = bandEnergy32(band(c, 0))
	}
}

// celtLog2F32 is libopus' non-FLOAT_APPROX celt_log2:
// (float)(1.442695040888963387*log(x)).
func celtLog2F32(x float32) float32 {
	return scaledLog32(1.442695040888963387, x)
}

// amp2Log2Band mirrors one amp2Log2 band: celt_log2(bandE) - eMeans[i] in
// float32.
func amp2Log2Band(bandE float32, band int) float32 {
	return celtLog2F32(bandE) - float32(EMean(band))
}

// normaliseGain32 mirrors normalise_bands' per-band gain 1.f/(1e-27f+bandE).
func normaliseGain32(bandE float32) float32 {
	return float32(1) / (float32(1e-27) + bandE)
}
