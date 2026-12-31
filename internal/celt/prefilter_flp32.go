package celt

import (
	"math"

	"github.com/darui3018823/opus/internal/kernels"
)

// Float32-faithful port of the libopus 1.6.1 encoder pitch prefilter
// (celt/celt_encoder.c run_prefilter, celt/pitch.c pitch_downsample,
// pitch_search, remove_doubling, celt/celt_lpc.c _celt_autocorr / _celt_lpc
// and the float comb_filter of celt/celt.c). Every accumulation is
// sequential float32, as in the plain C build of libopus.

// pitchXcorr32 is celt_pitch_xcorr_c: xcorr[i] = Σ_j x[j]*y[i+j] for
// i < maxPitch, each lag accumulated sequentially. The vector kernels give
// each lag its own lane, so the result matches the plain C build bit for
// bit on every architecture.
func pitchXcorr32(x, y []float32, xcorr []float32, length, maxPitch int) {
	kernels.PitchXcorr32(x, y, xcorr, length, maxPitch)
}

// innerProd32 is celt_inner_prod_c.
func innerProd32(x, y []float32, n int) float32 {
	var xy float32
	for i := 0; i < n; i++ {
		xy += float32(x[i] * y[i])
	}
	return xy
}

// celtAutocorr32 is _celt_autocorr without a window.
func celtAutocorr32(x []float32, ac []float32, lag, n int) {
	fastN := n - lag
	if lag < 8 {
		// Few lags: one block of the arbitrary-lag kernel takes them all.
		lags := [8]int{0, 1, 2, 3, 4, 5, 6, 7}
		clear(ac[:lag+1])
		kernels.LagProducts(x[:fastN], x, lags[:lag+1], ac[:lag+1])
	} else {
		pitchXcorr32(x, x, ac, fastN, lag+1)
	}
	for k := 0; k <= lag; k++ {
		var d float32
		for i := k + fastN; i < n; i++ {
			d += float32(x[i] * x[i-k])
		}
		ac[k] += d
	}
}

// celtLPC32 is _celt_lpc (float build).
func celtLPC32(lpc []float32, ac []float32, p int) {
	for i := range lpc[:p] {
		lpc[i] = 0
	}
	errv := ac[0]
	if !(ac[0] > 1e-10) {
		return
	}
	for i := 0; i < p; i++ {
		// Sum up this iteration's reflection coefficient.
		var rr float32
		for j := 0; j < i; j++ {
			rr += float32(lpc[j] * ac[i-j])
		}
		rr += ac[i+1]
		r := -(rr / errv)
		// Update LPC coefficients and total error.
		lpc[i] = r
		for j := 0; j < (i+1)>>1; j++ {
			tmp1 := lpc[j]
			tmp2 := lpc[i-1-j]
			lpc[j] = tmp1 + float32(r*tmp2)
			lpc[i-1-j] = tmp2 + float32(r*tmp1)
		}
		errv = errv - float32(float32(r*r)*errv)
		// Bail out once we get 30 dB gain.
		if errv <= float32(0.001)*ac[0] {
			break
		}
	}
}

// pitchDownsample32 is pitch_downsample with factor 2: a half-band
// decimation followed by a 4th-order LPC whitening filter with a zero.
func pitchDownsample32(x [][]float32, xLP []float32, length, C int) {
	const offset = 1
	kernels.HalfBand2(xLP[:length], x[0], false)
	xLP[0] = float32(float32(0.25)*x[0][offset]) + float32(float32(0.5)*x[0][0])
	if C == 2 {
		kernels.HalfBand2(xLP[:length], x[1], true)
		xLP[0] += float32(float32(0.25)*x[1][offset]) + float32(float32(0.5)*x[1][0])
	}
	var ac [5]float32
	celtAutocorr32(xLP, ac[:], 4, length)
	// Noise floor -40 dB.
	ac[0] *= 1.0001
	// Lag windowing.
	for i := 1; i <= 4; i++ {
		w := float32(0.008) * float32(i)
		ac[i] -= float32(float32(ac[i]*w) * w)
	}
	var lpc [4]float32
	celtLPC32(lpc[:], ac[:], 4)
	tmp := float32(1)
	for i := 0; i < 4; i++ {
		tmp = float32(0.9) * tmp
		lpc[i] = lpc[i] * tmp
	}
	// Add a zero.
	const c1 = float32(0.8)
	var lpc2 [5]float32
	lpc2[0] = lpc[0] + float32(0.8)
	lpc2[1] = lpc[1] + float32(c1*lpc[0])
	lpc2[2] = lpc[2] + float32(c1*lpc[1])
	lpc2[3] = lpc[3] + float32(c1*lpc[2])
	lpc2[4] = float32(c1 * lpc[3])
	kernels.FIRInPlace32(xLP[:length], lpc2[:]) // celt_fir5
}

// bestPitches holds find_best_pitch's two best candidates.
type bestPitches struct {
	num, den [2]float32
	lag      [2]int
}

func newBestPitches() bestPitches {
	return bestPitches{num: [2]float32{-1, -1}, lag: [2]int{0, 1}}
}

// consider is find_best_pitch's comparison for one lag with a positive
// correlation xcorr and the energy Syy of its window.
func (p *bestPitches) consider(xcorr, Syy float32, lag int) {
	// Considering the range of xcorr16, this should avoid both underflows
	// and overflows (inf) when squaring xcorr16.
	xcorr16 := xcorr * float32(1e-12)
	num := float32(xcorr16 * xcorr16)
	if float32(num*p.den[1]) > float32(p.num[1]*Syy) {
		if float32(num*p.den[0]) > float32(p.num[0]*Syy) {
			p.num[1], p.den[1], p.lag[1] = p.num[0], p.den[0], p.lag[0]
			p.num[0], p.den[0], p.lag[0] = num, Syy, lag
		} else {
			p.num[1], p.den[1], p.lag[1] = num, Syy, lag
		}
	}
}

// slideEnergy moves the energy Syy of the window y[from:from+length] to
// y[to:to+length], one sample at a time as find_best_pitch does.
func slideEnergy(Syy float32, y []float32, length, from, to int) float32 {
	if from >= to {
		return Syy
	}
	out := y[from:to]
	in := y[from+length:][:len(out)]
	for i, v := range out {
		Syy += float32(in[i]*in[i]) - float32(v*v)
		if Syy < 1 {
			Syy = 1
		}
	}
	return Syy
}

// windowEnergies returns find_best_pitch's starting energies for the coarse
// and the fine search: one plus the squares of y[0], y[2], ... and one plus
// the squares of y[0], y[1], ..., for the coarse and the fine length. Both
// sums are serial, so they run side by side.
func windowEnergies(y []float32, coarseLen, fineLen int) (coarse, fine float32) {
	coarse, fine = 1, 1
	pairs := y[:2*coarseLen]
	for i := 0; i+1 < len(pairs); i += 2 {
		a := float32(pairs[i] * pairs[i])
		coarse += a
		fine += a
		fine += float32(pairs[i+1] * pairs[i+1])
	}
	for _, v := range y[len(pairs):fineLen] {
		fine += float32(v * v)
	}
	return coarse, fine
}

// pitchSearchScratch holds reusable working buffers for pitchSearch32Scratch.
type pitchSearchScratch struct {
	xLP4, yLP4, xcorr []float32
}

// pitchSearch32 is pitch_search: a coarse search at 4x decimation, a fine
// search at 2x around the two best candidates and a pseudo-interpolation.
func pitchSearch32(xLP []float32, y []float32, length, maxPitch int) int {
	var sc pitchSearchScratch
	return pitchSearch32Scratch(xLP, y, length, maxPitch, &sc)
}

func pitchSearch32Scratch(xLP []float32, y []float32, length, maxPitch int, sc *pitchSearchScratch) int {
	lag := length + maxPitch
	x4Len := length >> 2
	y4Len := lag >> 2
	xcLen := maxPitch >> 2
	if cap(sc.xLP4) < x4Len {
		sc.xLP4 = make([]float32, x4Len)
	}
	if cap(sc.yLP4) < y4Len {
		sc.yLP4 = make([]float32, y4Len)
	}
	if cap(sc.xcorr) < xcLen {
		sc.xcorr = make([]float32, xcLen)
	}
	xLP4, yLP4, xcorr := sc.xLP4[:x4Len], sc.yLP4[:y4Len], sc.xcorr[:xcLen]
	// Downsample by 2 again.
	if x4Len > 0 {
		_ = xLP[2*x4Len-2]
		_ = xLP4[x4Len-1]
		j := 0
		for ; j+3 < x4Len; j += 4 {
			xLP4[j] = xLP[2*j]
			xLP4[j+1] = xLP[2*j+2]
			xLP4[j+2] = xLP[2*j+4]
			xLP4[j+3] = xLP[2*j+6]
		}
		for ; j < x4Len; j++ {
			xLP4[j] = xLP[2*j]
		}
	}
	if y4Len > 0 {
		_ = y[2*y4Len-2]
		_ = yLP4[y4Len-1]
		j := 0
		for ; j+3 < y4Len; j += 4 {
			yLP4[j] = y[2*j]
			yLP4[j+1] = y[2*j+2]
			yLP4[j+2] = y[2*j+4]
			yLP4[j+3] = y[2*j+6]
		}
		for ; j < y4Len; j++ {
			yLP4[j] = y[2*j]
		}
	}
	// length>>1 is at least 2*(length>>2), so the coarse window is a prefix.
	SyyCoarse, SyyFine := windowEnergies(y, x4Len, length>>1)
	// Coarse search with 4x decimation.
	pitchXcorr32(xLP4, yLP4, xcorr, x4Len, xcLen)
	coarse := newBestPitches()
	leaving := yLP4[:xcLen]
	entering := yLP4[x4Len:][:len(leaving)]
	for i, v := range xcorr[:len(leaving)] {
		if v > 0 {
			coarse.consider(v, SyyCoarse, i)
		}
		SyyCoarse += float32(entering[i]*entering[i]) - float32(leaving[i]*leaving[i])
		if SyyCoarse < 1 {
			SyyCoarse = 1
		}
	}
	// Finer search with 2x decimation, only within two lags of the two
	// coarse candidates. libopus sets every other correlation to zero, which
	// find_best_pitch skips. The kernel sums each lag in index order, as
	// celt_inner_prod does, but all of them at once.
	near0, near1 := 2*coarse.lag[0], 2*coarse.lag[1]
	if near0 > near1 {
		near0, near1 = near1, near0
	}
	var lagArr [10]int
	var sums [len(lagArr)]float32
	lags := lagArr[:0]
	for i := max(near0-2, 0); i <= near0+2 && i < maxPitch>>1; i++ {
		lags = append(lags, i)
	}
	for i := max(near1-2, near0+3); i <= near1+2 && i < maxPitch>>1; i++ {
		lags = append(lags, i)
	}
	kernels.LagProducts(xLP[:length>>1], y, lags, sums[:len(lags)])
	fine := newBestPitches()
	at := 0
	for k, i := range lags {
		sum := sums[k]
		if sum < -1 {
			sum = -1
		}
		sums[k] = sum
		SyyFine = slideEnergy(SyyFine, y, length>>1, at, i)
		at = i
		if sum > 0 {
			fine.consider(sum, SyyFine, i)
		}
	}
	bestLag := fine.lag[0]
	// Refine by pseudo-interpolation. lags is strictly ascending, so neighbors
	// bestLag-1 and bestLag+1 (if evaluated) sit immediately adjacent in lags;
	// unevaluated lags have correlation 0.
	offset := 0
	if bestLag > 0 && bestLag < (maxPitch>>1)-1 {
		var a, b, c float32
		for k, i := range lags {
			if i == bestLag {
				b = sums[k]
				if k > 0 && lags[k-1] == bestLag-1 {
					a = sums[k-1]
				}
				if k+1 < len(lags) && lags[k+1] == bestLag+1 {
					c = sums[k+1]
				}
				break
			}
		}
		if (c - a) > float32(0.7)*(b-a) {
			offset = 1
		} else if (a - c) > float32(0.7)*(b-c) {
			offset = -1
		}
	}
	return 2*bestLag - offset
}

// computePitchGain32 is compute_pitch_gain (float build).
func computePitchGain32(xy, xx, yy float32) float32 {
	return xy / float32(math.Sqrt(float64(float32(1)+float32(xx*yy))))
}

var secondCheck = [16]int{0, 0, 3, 2, 3, 2, 5, 2, 3, 2, 3, 2, 5, 2, 3, 2}

// removeDoubling32 is remove_doubling. x is the whole downsampled pitch
// buffer (maxPeriod/2 samples of history followed by the frame), and T0 the
// candidate period at full rate; it returns the prefilter gain and the
// refined period.
func removeDoubling32(x []float32, maxPeriod, minPeriod, N, T0 int, prevPeriod int, prevGain float32) (float32, int) {
	minPeriod0 := minPeriod
	maxPeriod /= 2
	minPeriod /= 2
	T0 /= 2
	prevPeriod /= 2
	N /= 2
	xs := x[maxPeriod:] // xs[-i] is x[maxPeriod-i]
	if T0 >= maxPeriod {
		T0 = maxPeriod - 1
	}
	T := T0
	var yyLookupArr [combFilterMaxPeriod/2 + 1]float32
	yyLookup := yyLookupArr[:]
	if maxPeriod+1 > len(yyLookupArr) {
		yyLookup = make([]float32, maxPeriod+1)
	}
	yyLookup = yyLookup[:maxPeriod+1]
	// The correlations at lag 0, at T0 and at the candidate lags T/k, which
	// depend only on T0, are all computed up front. lags holds them as
	// offsets into x.
	var t1s, t1bs [16]int
	var lagArr [2 + 2*14 + 2]int
	var sums [len(lagArr)]float32
	lags := append(lagArr[:0], maxPeriod, maxPeriod-T0)
	kEnd := 2
	for ; kEnd <= 15; kEnd++ {
		T1 := (2*T0 + kEnd) / (2 * kEnd)
		if T1 < minPeriod {
			break
		}
		// Look for another strong correlation at T1b.
		var T1b int
		if kEnd == 2 {
			if T1+T0 > maxPeriod {
				T1b = T0
			} else {
				T1b = T0 + T1
			}
		} else {
			T1b = (2*secondCheck[kEnd]*T0 + kEnd) / (2 * kEnd)
		}
		t1s[kEnd], t1bs[kEnd] = T1, T1b
		lags = append(lags, maxPeriod-T1, maxPeriod-T1b)
	}
	// The final refinement needs the lags next to the chosen one, which is
	// mostly T0. The kernel computes 16 lags as fast as one, so take T0's
	// neighbours along unless they alone would need another pass.
	around := len(lags)
	if around%16 != 0 {
		lags = append(lags, maxPeriod-T0-1, maxPeriod-T0+1)
	}
	kernels.LagProducts(xs[:N], x, lags, sums[:len(lags)])
	xx, xy := sums[0], sums[1]
	yyLookup[0] = xx
	yy := xx
	// The lags are at most maxLag: T0, or T0+T0/2 for the second lag of k=2.
	// Lag i adds the sample before the window and drops its last one.
	maxLag := max(T0, t1bs[2])
	entering := x[maxPeriod-maxLag:][:maxLag]
	leaving := x[maxPeriod+N-maxLag:][:maxLag]
	for i := 1; i <= maxLag; i++ {
		a, b := entering[maxLag-i], leaving[maxLag-i]
		yy = yy + float32(a*a) - float32(b*b)
		if yy < 0 {
			yyLookup[i] = 0
		} else {
			yyLookup[i] = yy
		}
	}
	yy = yyLookup[T0]
	bestXY := xy
	bestYY := yy
	g0 := computePitchGain32(xy, xx, yy)
	g := g0
	// Look for any pitch at T/k.
	for k := 2; k < kEnd; k++ {
		T1, T1b := t1s[k], t1bs[k]
		xy1, xy2 := sums[2*k-2], sums[2*k-1]
		xy = float32(0.5) * (xy1 + xy2)
		yy = float32(0.5) * (yyLookup[T1] + yyLookup[T1b])
		g1 := computePitchGain32(xy, xx, yy)
		var cont float32
		if abs(T1-prevPeriod) <= 1 {
			cont = prevGain
		} else if abs(T1-prevPeriod) <= 2 && 5*k*k < T0 {
			cont = float32(0.5) * prevGain
		}
		thresh := float32(float32(0.7)*g0) - cont
		if thresh < 0.3 {
			thresh = 0.3
		}
		// Bias against very high pitch (very short period) to avoid
		// false-positives due to short-term correlation.
		if T1 < 3*minPeriod {
			thresh = float32(float32(0.85)*g0) - cont
			if thresh < 0.4 {
				thresh = 0.4
			}
		} else if T1 < 2*minPeriod {
			thresh = float32(float32(0.9)*g0) - cont
			if thresh < 0.5 {
				thresh = 0.5
			}
		}
		if g1 > thresh {
			bestXY = xy
			bestYY = yy
			T = T1
			g = g1
		}
	}
	if bestXY < 0 {
		bestXY = 0
	}
	var pg float32
	if bestYY <= bestXY {
		pg = 1
	} else {
		pg = bestXY / (bestYY + 1)
	}
	// xcorr[k] is the correlation at lag T+k-1.
	var xcorr [3]float32
	if T == T0 && around < len(lags) {
		xcorr = [3]float32{sums[around+1], sums[1], sums[around]}
	} else {
		near := [3]int{maxPeriod - T + 1, maxPeriod - T, maxPeriod - T - 1}
		kernels.LagProducts(xs[:N], x, near[:], xcorr[:])
	}
	offset := 0
	if (xcorr[2] - xcorr[0]) > float32(0.7)*(xcorr[1]-xcorr[0]) {
		offset = 1
	} else if (xcorr[0] - xcorr[2]) > float32(0.7)*(xcorr[1]-xcorr[2]) {
		offset = -1
	}
	if pg > g {
		pg = g
	}
	T0 = 2*T + offset
	if T0 < minPeriod0 {
		T0 = minPeriod0
	}
	return pg, T0
}

// combFilter32 is the float comb_filter: y[i] = x[i] filtered with the
// crossfade from (T0, g0, tapset0) to (T1, g1, tapset1) over the window.
// x[xi+i] is the current sample and x[xi+i-T] its history.
func combFilter32(y []float32, x []float32, xi, T0, T1, N int, g0, g1 float32, tapset0, tapset1 int, window []float32, overlap int) {
	if g0 == 0 && g1 == 0 {
		copy(y[:N], x[xi:xi+N])
		return
	}
	// When the gain is zero, T0 and/or T1 is set to zero. We need to have
	// then be at least 2 to avoid processing garbage data.
	if T0 < combFilterMinPeriod {
		T0 = combFilterMinPeriod
	}
	if T1 < combFilterMinPeriod {
		T1 = combFilterMinPeriod
	}
	t0, t1 := &pfCombGains32[tapset0], &pfCombGains32[tapset1]
	g := kernels.CombGains{
		float32(g0 * t0[0]), float32(g0 * t0[1]), float32(g0 * t0[2]),
		float32(g1 * t1[0]), float32(g1 * t1[1]), float32(g1 * t1[2]),
	}
	// If the filter didn't change, we don't need the overlap.
	if g0 == g1 && T0 == T1 && tapset0 == tapset1 {
		overlap = 0
	}
	kernels.CombOverlap(y, x, xi, overlap, T0, T1, &g, window)
	if g1 == 0 {
		copy(y[overlap:N], x[xi+overlap:xi+N])
		return
	}
	// Compute the part with the constant filter (comb_filter_const_c).
	kernels.CombConst(y[overlap:], x, xi+overlap, N-overlap, T1, g[3], g[4], g[5])
}

var pfCombGains32 = [3][3]float32{
	{0.3066406250, 0.2170410156, 0.1296386719},
	{0.4638671875, 0.2680664062, 0},
	{0.7998046875, 0.1000976562, 0},
}

// prefilterResult carries the run_prefilter outputs for the frame.
type prefilterResult struct {
	pfOn       bool
	pitchIndex int
	gain       float32
	qg         int
	tapset     int
	// Diagnostics for the oracle comparison.
	searchIndex int       // pitch_search result (max_period - index)
	rawGain     float32   // remove_doubling gain before the 0.7 scaling
	rawIndex    int       // remove_doubling period
	pitchBuf    []float32 // the downsampled pitch buffer
}

// runPrefilter mirrors run_prefilter. in holds the per-channel analysis
// buffers (overlap + N pre-emphasised samples); on return the frame part is comb-filtered and the overlap part
// replaced by the previous frame's filtered tail (st->in_mem). The
// prefilter history, in_mem and the period/gain/tapset state live on the
// encoder.
func (e *Encoder) runPrefilter(in [][]float32, N, overlap int, enabled bool, tfEstimate float32,
	nbAvailableBytes int, toneFreq, toneishness float32, window []float32) prefilterResult {
	CC := len(in)
	maxPeriod := combFilterMaxPeriod
	minPeriod := combFilterMinPeriod
	if !enabled && e.prefilterGain == 0 {
		// Fast path (always taken in hybrid and when prefilter is off with zero
		// previous gain): no comb filtering runs, so update overlap and shift
		// prefilterMem directly without copying the frame into pre first.
		if e.prefilterPeriod < minPeriod {
			e.prefilterPeriod = minPeriod
		}
		for c := 0; c < CC; c++ {
			copy(in[c][:overlap], e.overlap[c])
			copy(e.overlap[c], in[c][N:N+overlap])
			mem := e.prefilterMem[c]
			if N < maxPeriod {
				copy(mem, mem[N:maxPeriod])
				copy(mem[maxPeriod-N:], in[c][overlap:overlap+N])
			} else {
				copy(mem, in[c][overlap+N-maxPeriod:overlap+N])
			}
		}
		return prefilterResult{
			pitchIndex: minPeriod,
			tapset:     e.tapsetDecision,
		}
	}
	// pre is prefilterMem extended by the frame.
	pre := e.prefilterPre
	for c := 0; c < CC; c++ {
		copy(pre[c][maxPeriod:], in[c][overlap:overlap+N])
	}
	var gain1 float32
	pitchIndex := minPeriod
	var res0 prefilterResult
	switch {
	case enabled && toneishness > 0.99:
		// If we detect that the signal is dominated by a single tone, don't
		// rely on the standard pitch estimator, as it can become unreliable.
		multiple := 1
		// Using aliased version of the postfilter above 24 kHz. First value
		// is purposely slightly above pi to avoid triggering for Fs=48kHz.
		if toneFreq >= 3.1416 {
			toneFreq = float32(3.141593) - toneFreq
		}
		// If the pitch is too high for our post-filter, apply pitch doubling
		// until we can get something that fits.
		for toneFreq >= float32(multiple)*float32(0.39) {
			multiple++
		}
		if toneFreq > 0.006148 {
			pitchIndex = int(math.Floor(0.5 + 2.0*math.Pi*float64(multiple)/float64(toneFreq)))
			if pitchIndex > maxPeriod-2 {
				pitchIndex = maxPeriod - 2
			}
		} else {
			// If the pitch is too low, using a very high pitch will actually
			// give us an improvement due to the DC component of the filter
			// that will be close to our tone.
			pitchIndex = minPeriod
		}
		gain1 = 0.75
	case enabled && e.complexity >= 5:
		if len(e.prefilterPitch) < (maxPeriod+N)>>1 {
			e.prefilterPitch = make([]float32, (maxPeriod+N)>>1)
		}
		pitchBuf := e.prefilterPitch[:(maxPeriod+N)>>1]
		pitchDownsample32(pre, pitchBuf, (maxPeriod+N)>>1, CC)
		// Don't search for the fir last 1.5 octave of the range because
		// there's too many false-positives due to short-term correlation.
		pitchIndex = pitchSearch32Scratch(pitchBuf[maxPeriod>>1:], pitchBuf, N, maxPeriod-3*minPeriod, &e.pitchSearchScratch)
		pitchIndex = maxPeriod - pitchIndex
		res0.searchIndex = pitchIndex
		gain1, pitchIndex = removeDoubling32(pitchBuf, maxPeriod, minPeriod, N, pitchIndex, e.prefilterPeriod, e.prefilterGain)
		if pitchIndex > maxPeriod-2 {
			pitchIndex = maxPeriod - 2
		}
		res0.rawGain = gain1
		res0.rawIndex = pitchIndex
		res0.pitchBuf = pitchBuf
		gain1 = float32(0.7) * gain1
		if e.lossRate > 2 {
			gain1 = float32(0.5) * gain1
		}
		if e.lossRate > 4 {
			gain1 = float32(0.5) * gain1
		}
		if e.lossRate > 8 {
			gain1 = 0
		}
	}
	if e.analysis.Valid {
		gain1 = gain1 * e.analysis.MaxPitchRatio
	}
	// Gain threshold for enabling the prefilter/postfilter.
	pfThreshold := float32(0.2)
	// Adjusting the threshold based on rate and continuity.
	if abs(pitchIndex-e.prefilterPeriod)*10 > pitchIndex {
		pfThreshold += 0.2
		// Completely disable the prefilter on strong transients without
		// continuity.
		if tfEstimate > 0.98 {
			gain1 = 0
		}
	}
	if nbAvailableBytes < 25 {
		pfThreshold += 0.1
	}
	if nbAvailableBytes < 35 {
		pfThreshold += 0.1
	}
	if e.prefilterGain > 0.4 {
		pfThreshold -= 0.1
	}
	if e.prefilterGain > 0.55 {
		pfThreshold -= 0.1
	}
	// Hard threshold at 0.2.
	if pfThreshold < 0.2 {
		pfThreshold = 0.2
	}
	res := res0
	res.tapset = e.tapsetDecision
	if gain1 < pfThreshold {
		gain1 = 0
	} else {
		if d := gain1 - e.prefilterGain; d < 0.1 && d > -0.1 {
			gain1 = e.prefilterGain
		}
		qg := int(math.Floor(float64(float32(0.5)+float32(gain1*32)/3))) - 1
		if qg < 0 {
			qg = 0
		}
		if qg > 7 {
			qg = 7
		}
		gain1 = float32(0.09375) * float32(qg+1)
		res.pfOn = true
		res.qg = qg
	}
	// Apply the filter with a crossfade from the previous parameters, and
	// measure whether it helped. With both gains at zero the filter copies its
	// input, which in already holds.
	offset := e.mode.NBase - overlap
	if e.prefilterPeriod < minPeriod {
		e.prefilterPeriod = minPeriod
	}
	if gain1 != 0 || e.prefilterGain != 0 {
		for c := 0; c < CC; c++ {
			y := in[c][overlap : overlap+N]
			if offset > 0 {
				combFilter32(y, pre[c], maxPeriod, e.prefilterPeriod, e.prefilterPeriod, offset,
					-e.prefilterGain, -e.prefilterGain, e.prefilterTapset, e.prefilterTapset, nil, 0)
			}
			combFilter32(y[offset:], pre[c], maxPeriod+offset, e.prefilterPeriod, pitchIndex, N-offset,
				-e.prefilterGain, -gain1, e.prefilterTapset, res.tapset, window, overlap)
		}
		// If needed, revert to a gain of zero.
		if prefilterHurts(pre, in, maxPeriod, overlap, N, gain1) {
			for c := 0; c < CC; c++ {
				y := in[c][overlap : overlap+N]
				copy(y, pre[c][maxPeriod:])
				combFilter32(y[offset:], pre[c], maxPeriod+offset, e.prefilterPeriod, pitchIndex, overlap,
					-e.prefilterGain, 0, e.prefilterTapset, res.tapset, window, overlap)
			}
			gain1 = 0
			res.pfOn = false
			res.qg = 0
		}
	}
	for c := 0; c < CC; c++ {
		// The MDCT overlap comes from the previous filtered frame (st->in_mem,
		// kept in e.overlap); the new tail is the filtered frame's last
		// overlap samples.
		copy(in[c][:overlap], e.overlap[c])
		copy(e.overlap[c], in[c][N:N+overlap])
		copy(e.prefilterMem[c], pre[c][N:N+maxPeriod])
	}
	res.gain = gain1
	res.pitchIndex = pitchIndex
	return res
}

// prefilterHurts is run_prefilter's test whether the filtered frame
// out[c][outAt:] is no better than the unfiltered in[c][inAt:], N samples
// each, by their sums of magnitudes.
//
// The exact sums are serial, so estimates decide unless they are too close
// to call. Whatever the order of its additions, the sum of N <= 960
// magnitudes is within 960*2^-24 of the true one, relatively, so an estimate
// differs from libopus' sum by less than 2^-13 of it.
func prefilterHurts(in, out [][]float32, inAt, outAt, N int, gain float32) bool {
	var before, after [2]float32
	for c := range out {
		before[c] = kernels.AbsSumEstimate32(in[c][inAt : inAt+N])
		after[c] = kernels.AbsSumEstimate32(out[c][outAt : outAt+N])
	}
	if hurts, sure := comparePrefilter(&before, &after, gain, len(out)); sure {
		return hurts
	}
	if len(out) == 2 {
		before[0], before[1] = absSum2(in[0][inAt:inAt+N], in[1][inAt:inAt+N])
		after[0], after[1] = absSum2(out[0][outAt:outAt+N], out[1][outAt:outAt+N])
	} else {
		before[0] = absSum1(in[0][inAt : inAt+N])
		after[0] = absSum1(out[0][outAt : outAt+N])
	}
	hurts, _ := comparePrefilter(&before, &after, gain, len(out))
	return hurts
}

// comparePrefilter decides prefilterHurts from the sums before and after the
// filter. sure is false when changing the sums by up to 2^-13 of themselves
// could change the result: every comparison is between combinations of the
// sums with weights of at most 1.25 in total per sum, so it has a margin of
// 2^-12 of all of them.
func comparePrefilter(before, after *[2]float32, gain float32, C int) (hurts, sure bool) {
	margin := float32(1.0/4096) * ((before[0] + before[1]) + (after[0] + after[1]))
	if C != 2 {
		// Check that the mono channel actually got better.
		return after[0] > before[0], abs32(after[0]-before[0]) > margin
	}
	var thresh [2]float32
	thresh[0] = float32(float32(float32(0.25)*gain)*before[0]) + float32(float32(0.01)*before[1])
	thresh[1] = float32(float32(float32(0.25)*gain)*before[1]) + float32(float32(0.01)*before[0])
	d0, d1 := after[0]-before[0], after[1]-before[1]
	// Don't use the filter if one channel gets significantly worse, and only
	// use it if at least one channel gets significantly better.
	hurts = d0 > thresh[0] || d1 > thresh[1] || (-d0 < thresh[0] && -d1 < thresh[1])
	sure = abs32(d0-thresh[0]) > margin && abs32(d1-thresh[1]) > margin &&
		abs32(d0+thresh[0]) > margin && abs32(d1+thresh[1]) > margin
	return hurts, sure
}

// absSum1 returns the float32 sum of |x[i]| in index order. The absolute
// value clears the sign bit, which leaves the sum as the branching
// "if v < 0 { v = -v }" leaves it: a -0 term adds nothing, and a NaN
// gives NaN either way.
func absSum1(x []float32) (s float32) {
	for _, v := range x {
		s += math.Float32frombits(math.Float32bits(v) &^ (1 << 31))
	}
	return s
}

// absSum2 is absSum1 for two equal-length slices, summed side by side.
func absSum2(a, b []float32) (sa, sb float32) {
	b = b[:len(a)]
	for i, v := range a {
		sa += math.Float32frombits(math.Float32bits(v) &^ (1 << 31))
		sb += math.Float32frombits(math.Float32bits(b[i]) &^ (1 << 31))
	}
	return sa, sb
}
