package silk

import (
	"math"

	"github.com/darui3018823/opus/internal/kernels"
)

// pitch_core_flp32.go is a float32-faithful port of libopus
// silk/float/pitch_analysis_core_FLP.c and the helpers that
// silk/float/find_pitch_lags_FLP.c uses. Values are carried in float64
// slices but every silk_float operation is rounded to float32 through f32,
// and the double accumulations (silk_energy_FLP, silk_inner_product_FLP,
// the recursive normalizers) stay in float64, so the results match the
// scalar C build bit for bit.

// silkFloat2Int16Even mirrors silk_float2short: float2int rounds to nearest
// even (SSE cvtss2si) and the result saturates to int16.
func silkFloat2Int16Even(x float64) int16 {
	return silkSAT16(silkFloat2Int(x))
}

func silkFloat2ShortArray32(out []int16, in []float64) {
	kernels.Float64sToInt16s(out, in[:len(out)], 1)
}

func silkFloat32ToShortArray(out []int16, in []float32) {
	const inv32768 = float32(1.0 / 32768.0)
	var tmp [pcmBlock]float32
	in = in[:len(out)]
	for len(in) > 0 {
		n := min(len(in), pcmBlock)
		kernels.Scale(tmp[:n], in[:n], inv32768)
		kernels.Float32ToInt16(out[:n], tmp[:n])
		out, in = out[n:], in[n:]
	}
}

// silkLog2FLP mirrors silk_log2: (silk_float)(3.32192809488736 * log10(x)).
func silkLog2FLP(x float64) float64 {
	return f32(3.32192809488736 * math.Log10(x))
}

// silkApplySineWindowFLP32 ports silk_apply_sine_window_FLP with float32
// recursion state.
func silkApplySineWindowFLP32(out, in []float64, winType, length int) {
	// freq = PI / (length + 1) with PI the silk_float 3.1415926536f: a
	// float32 division (the double quotient rounds differently for some
	// lengths, e.g. the 12 kHz shaping slope of 72).
	freq := float64(float32(3.1415926536) / float32(length+1))
	c := f32(2.0 - f32(freq*freq))
	var s0, s1 float64
	if winType < 2 {
		s0 = 0.0
		s1 = freq
	} else {
		s0 = 1.0
		s1 = f32(0.5 * c)
	}
	for k := 0; k < length; k += 4 {
		out[k+0] = f32(f32(in[k+0]*0.5) * f32(s0+s1))
		out[k+1] = f32(in[k+1] * s1)
		s0 = f32(f32(c*s1) - s0)
		out[k+2] = f32(f32(in[k+2]*0.5) * f32(s1+s0))
		out[k+3] = f32(in[k+3] * s0)
		s1 = f32(f32(c*s0) - s1)
	}
}

// sineWindow32 keeps the weights of the last window it was asked for.
type sineWindow32 struct {
	slope int
	w     []float32
}

// weights returns the weights of a window of n samples that rises over the
// first slope samples and falls over the last slope samples like
// silk_apply_sine_window_FLP, with ones between. Multiplying a sample by its
// weight equals the C code's multiplications: where that halves the sample
// first, the weight holds the half, which is exact for all but subnormal
// results.
func (c *sineWindow32) weights(slope, n int) []float32 {
	if len(c.w) == n && c.slope == slope {
		return c.w
	}
	w := make([]float32, n)
	ones, edge := make([]float64, slope), make([]float64, slope)
	for i := range ones {
		ones[i] = 1
	}
	for i := range w {
		w[i] = 1
	}
	silkApplySineWindowFLP32(edge, ones, 1, slope)
	kernels.Float64sToFloat32s(w[:slope], edge)
	silkApplySineWindowFLP32(edge, ones, 2, slope)
	kernels.Float64sToFloat32s(w[n-slope:], edge)
	c.slope, c.w = slope, w
	return w
}

// silkAutocorrelationFLP32 ports silk_autocorrelation_FLP.
func silkAutocorrelationFLP32(results, input []float64, n, count int) {
	if count > n {
		count = n
	}
	var inBuf [lpcAnalysisF32Max]float32
	var in []float32
	if n <= len(inBuf) {
		in = inBuf[:n]
	} else {
		in = make([]float32, n)
	}
	kernels.Float64sToFloat32s(in, input[:n])
	results = results[:count]
	silkAutocorrLagsF32(in, 0, results)
	for i, v := range results {
		results[i] = f32(v)
	}
}

// pitchLagLog2Table holds silk_log2((float)d) for integer 8 kHz lags 1..144.
var pitchLagLog2Table = func() (t [peMaxLagMs*8 + 1]float32) {
	for d := 1; d < len(t); d++ {
		t[d] = float32(3.32192809488736 * math.Log10(float64(d)))
	}
	return t
}()

// silkSchurF32 ports silk_schur_FLP: double recursion with float32 outputs.
func silkSchurF32(reflCoef []float32, autoCorr []float64, order int) float32 {
	var c0, c1 [silkMaxShapeLPCOrder + 1]float64
	copy(c0[:order+1], autoCorr[:order+1])
	copy(c1[:order+1], autoCorr[:order+1])
	reflCoef = reflCoef[:order]
	for k := 0; k < order; k++ {
		denom := c1[0]
		if denom < float64(float32(1e-9)) {
			denom = float64(float32(1e-9))
		}
		rcTmp := -c0[k+1] / denom
		reflCoef[k] = float32(rcTmp)
		a := c0[k+1 : order+1]
		b := c1[:len(a)]
		for n, ctmp1 := range a {
			ctmp2 := b[n]
			a[n] = ctmp1 + float64(ctmp2*rcTmp)
			b[n] = ctmp2 + float64(ctmp1*rcTmp)
		}
	}
	return float32(c1[0])
}

// silkK2aF32 ports silk_k2a_FLP in native float32.
func silkK2aF32(a, rc []float32, order int) {
	for k := 0; k < order; k++ {
		rck := rc[k]
		for n := 0; n < (k+1)>>1; n++ {
			tmp1 := a[n]
			tmp2 := a[k-n-1]
			a[n] = tmp1 + float32(tmp2*rck)
			a[k-n-1] = tmp2 + float32(tmp1*rck)
		}
		a[k] = -rck
	}
}

// silkBwexpanderF32 ports silk_bwexpander_FLP in native float32.
func silkBwexpanderF32(ar []float32, d int, chirp float32) {
	cfac := chirp
	for i := 0; i < d-1; i++ {
		ar[i] = ar[i] * cfac
		cfac = cfac * chirp
	}
	ar[d-1] = ar[d-1] * cfac
}

// silkSchurFLP32 ports silk_schur_FLP: double recursion with float32 outputs.
func silkSchurFLP32(reflCoef, autoCorr []float64, order int) float64 {
	var c [silkMaxShapeLPCOrder + 1][2]float64
	for k := 0; k <= order; k++ {
		c[k][0] = autoCorr[k]
		c[k][1] = autoCorr[k]
	}
	for k := 0; k < order; k++ {
		// silk_max_float is a macro, so the double energy is compared with
		// the float literal and used unconverted.
		denom := c[0][1]
		if denom < float64(float32(1e-9)) {
			denom = float64(float32(1e-9))
		}
		rcTmp := -c[k+1][0] / denom
		reflCoef[k] = f32(rcTmp)
		for n := 0; n < order-k; n++ {
			ctmp1 := c[n+k+1][0]
			ctmp2 := c[n][1]
			c[n+k+1][0] = ctmp1 + float64(ctmp2*rcTmp)
			c[n][1] = ctmp2 + float64(ctmp1*rcTmp)
		}
	}
	return f32(c[0][1])
}

// silkK2aFLP32 ports silk_k2a_FLP in float32.
func silkK2aFLP32(a, rc []float64, order int) {
	for k := 0; k < order; k++ {
		rck := rc[k]
		for n := 0; n < (k+1)>>1; n++ {
			tmp1 := a[n]
			tmp2 := a[k-n-1]
			a[n] = f32(tmp1 + f32(tmp2*rck))
			a[k-n-1] = f32(tmp2 + f32(tmp1*rck))
		}
		a[k] = -rck
	}
}

// silkBwexpanderFLP32 ports silk_bwexpander_FLP in float32.
func silkBwexpanderFLP32(ar []float64, d int, chirp float64) {
	cfac := f32(chirp)
	for i := 0; i < d-1; i++ {
		ar[i] = f32(ar[i] * cfac)
		cfac = f32(cfac * chirp)
	}
	ar[d-1] = f32(ar[d-1] * cfac)
}

// silkInsertionSortDecreasingFLP32 is silk_insertion_sort_decreasing_FLP; it
// only moves values, so the float64 version is already exact.
func silkInsertionSortDecreasingFLP32(a []float64, idx []int, L, K int) {
	silkInsertionSortDecreasingFLP(a, idx, L, K)
}

// silkPitchAnalysisCoreFLP32 ports silk_pitch_analysis_core_FLP. frame holds
// the whitened residual of length (PE_LTP_MEM_LENGTH_MS +
// nbSubfr*PE_SUBFR_LENGTH_MS)*fsKHz in float32-representable int16 scale;
// ltpCorr is the previous frame's normalized correlation on input and the
// new one on output. It returns the per-subframe lags, lag index, contour
// index, and whether the frame is voiced.
func silkPitchAnalysisCoreFLP32(
	frame []float64,
	ltpCorr *float64,
	prevLag int,
	searchThres1, searchThres2 float64,
	fsKHz, complexity, nbSubfr int,
) (pitchOut []int, lagIndex, contourIndex int, voiced bool) {
	return silkPitchAnalysisCoreFLP32Scratch(new(pitchAnalysisScratch), frame, ltpCorr, prevLag,
		searchThres1, searchThres2, fsKHz, complexity, nbSubfr)
}

// pitchAnalysisScratch holds the working buffers of silkFindPitchLagsFLP32
// and silkPitchAnalysisCoreFLP32 so an encoder reuses them across frames.
// Every buffer is cleared when it is handed out, matching a fresh make.
type pitchAnalysisScratch struct {
	autoCorr, reflCoef, a, res     []float64
	reflCoef32, a32, res32         []float32
	pitchL, pitchOut               []int
	frame8kHz, frame4kHz           []float64
	frame8FIX, frame4FIX, frameFIX []int16
	c0, xcorr, squares             []float64
	dSrch, dComp, dCompOut         []int
	cc                             [peMaxNbSubfr][peCBufLen]float32
	// float32 copies of the silk_float frames for the float32 kernels.
	frame4F32, stage2F32, frameF32, xcorr32, wsig32 []float32
	window                                          sineWindow32
}

// float32Copy returns *buf[:len(src)] holding float32(src[i]), growing *buf
// when needed. The analysis frames hold silk_float values, so the copy is
// exact; where a caller rounds every read to float32 anyway (silk_energy_FLP,
// silk_inner_product_FLP) rounding once here gives the same values.
func float32Copy(buf *[]float32, src []float64) []float32 {
	if cap(*buf) < len(src) {
		*buf = make([]float32, len(src))
	}
	dst := (*buf)[:len(src)]
	kernels.Float64sToFloat32s(dst, src)
	return dst
}

// pitchXcorr32Into runs celt_pitch_xcorr on float32 frames through the
// kernel and widens the lags into xcorr. The kernel rounds each product and
// each sum to float32 and adds the products of every lag in j order, as the
// scalar float build does.
func pitchXcorr32Into(s *pitchAnalysisScratch, x, y []float32, xcorr []float64, length, maxPitch int) {
	if maxPitch <= 0 {
		return
	}
	if cap(s.xcorr32) < maxPitch {
		s.xcorr32 = make([]float32, maxPitch)
	}
	c := s.xcorr32[:maxPitch]
	kernels.PitchXcorr32(x, y, c, length, maxPitch)
	for i, v := range c {
		xcorr[i] = float64(v)
	}
}

// stage2Run is how many adjacent lags the second stage correlates at once.
const stage2Run = 16

// scratchSlice returns (*buf)[:n] cleared, growing *buf when needed.
func scratchSlice[T any](buf *[]T, n int) []T {
	if cap(*buf) < n {
		*buf = make([]T, n)
	}
	s := (*buf)[:n]
	clear(s)
	return s
}

func silkPitchAnalysisCoreFLP32Scratch(
	s *pitchAnalysisScratch,
	frame []float64,
	ltpCorr *float64,
	prevLag int,
	searchThres1, searchThres2 float64,
	fsKHz, complexity, nbSubfr int,
) (pitchOut []int, lagIndex, contourIndex int, voiced bool) {
	frameLength := (peLtpMemLengthMs + nbSubfr*peSubfrLengthMs) * fsKHz
	frameF := float32Copy(&s.frameF32, frame[:frameLength])
	return silkPitchAnalysisCoreF32Scratch(s, frameF, ltpCorr, prevLag, searchThres1, searchThres2, fsKHz, complexity, nbSubfr)
}

func silkPitchAnalysisCoreF32Scratch(
	s *pitchAnalysisScratch,
	frameF []float32,
	ltpCorr *float64,
	prevLag int,
	searchThres1, searchThres2 float64,
	fsKHz, complexity, nbSubfr int,
) (pitchOut []int, lagIndex, contourIndex int, voiced bool) {
	pitchOut = scratchSlice(&s.pitchOut, nbSubfr)

	frameLength := (peLtpMemLengthMs + nbSubfr*peSubfrLengthMs) * fsKHz
	frameLength4kHz := (peLtpMemLengthMs + nbSubfr*peSubfrLengthMs) * 4
	frameLength8kHz := (peLtpMemLengthMs + nbSubfr*peSubfrLengthMs) * 8
	sfLength := peSubfrLengthMs * fsKHz
	sfLength4kHz := peSubfrLengthMs * 4
	sfLength8kHz := peSubfrLengthMs * 8
	minLag := peMinLagMs * fsKHz
	minLag4kHz := peMinLagMs * 4
	minLag8kHz := peMinLagMs * 8
	maxLag := peMaxLagMs*fsKHz - 1
	maxLag4kHz := peMaxLagMs * 4
	maxLag8kHz := peMaxLagMs*8 - 1

	frame8FIX := growInt16Slice(s.frame8FIX, frameLength8kHz)
	s.frame8FIX = frame8FIX
	frame4FIX := growInt16Slice(s.frame4FIX, frameLength4kHz)
	s.frame4FIX = frame4FIX
	var filtStateArr [6]int32
	filtState := filtStateArr[:]

	var stage2F []float32
	switch fsKHz {
	case 16:
		frame16FIX := growInt16Slice(s.frameFIX, frameLength)
		s.frameFIX = frame16FIX
		silkFloat32ToShortArray(frame16FIX, frameF[:frameLength])
		silkResamplerDown2(filtState[:2], frame8FIX, frame16FIX)
	case 12:
		frame12FIX := growInt16Slice(s.frameFIX, frameLength)
		s.frameFIX = frame12FIX
		silkFloat32ToShortArray(frame12FIX, frameF[:frameLength])
		silkResamplerDown2_3(filtState[:6], frame8FIX, frame12FIX)
	default:
		silkFloat32ToShortArray(frame8FIX, frameF[:frameLength8kHz])
	}

	filtStateArr = [6]int32{}
	silkResamplerDown2(filtState[:2], frame4FIX, frame8FIX)

	// Low-pass filter: silk_ADD_SAT16 on the samples, then directly to float32.
	if cap(s.frame4F32) < frameLength4kHz {
		s.frame4F32 = make([]float32, frameLength4kHz)
	}
	frame4F32 := s.frame4F32[:frameLength4kHz]
	last := int32(0)
	for i, v := range frame4FIX {
		frame4F32[i] = float32(silkSAT16(int32(v) + last))
		last = int32(v)
	}

	// ── FIRST STAGE, operating in 4 kHz ──────────────────────────────────
	c0 := scratchSlice(&s.c0, peCBufLen)
	xcorr := scratchSlice(&s.xcorr, peMaxLagMs*4-peMinLagMs*4+1)
	target := sfLength4kHz << 2
	for k := 0; k < nbSubfr>>1; k++ {
		basis := target - minLag4kHz
		pitchXcorr32Into(s, frame4F32[target:], frame4F32[target-maxLag4kHz:], xcorr, sfLength8kHz, maxLag4kHz-minLag4kHz+1)

		crossCorr := xcorr[maxLag4kHz-minLag4kHz]
		normalizer := silkEnergyF32(frame4F32[target:target+sfLength8kHz]) +
			silkEnergyF32(frame4F32[basis:basis+sfLength8kHz]) +
			f32(float64(sfLength8kHz)*4000.0)
		c0[minLag4kHz] = f32(c0[minLag4kHz] + f32(2*crossCorr/normalizer))

		for d := minLag4kHz + 1; d <= maxLag4kHz; d++ {
			basis--
			crossCorr = xcorr[maxLag4kHz-d]
			b0 := float64(frame4F32[basis])
			b1 := float64(frame4F32[basis+sfLength8kHz])
			normalizer += float64(b0*b0) - float64(b1*b1)
			c0[d] = f32(c0[d] + f32(2*crossCorr/normalizer))
		}
		target += sfLength8kHz
	}

	// Apply short-lag bias.
	for i := maxLag4kHz; i >= minLag4kHz; i-- {
		c0[i] = f32(c0[i] - f32(f32(c0[i]*float64(i))/4096.0))
	}

	lengthDSrch := 4 + 2*complexity
	dSrch := scratchSlice(&s.dSrch, peDSrchLength)
	silkInsertionSortDecreasingFLP32(c0[minLag4kHz:maxLag4kHz+1], dSrch, maxLag4kHz-minLag4kHz+1, lengthDSrch)

	cmax := c0[minLag4kHz]
	if cmax < f32(0.2) {
		*ltpCorr = 0.0
		return pitchOut, 0, 0, false
	}

	threshold := f32(searchThres1 * cmax)
	for i := 0; i < lengthDSrch; i++ {
		if c0[minLag4kHz+i] > threshold {
			dSrch[i] = (dSrch[i] + minLag4kHz) << 1
		} else {
			lengthDSrch = i
			break
		}
	}

	dComp := scratchSlice(&s.dComp, peCBufLen)
	for i := 0; i < lengthDSrch; i++ {
		dComp[dSrch[i]] = 1
	}
	for i := maxLag8kHz + 3; i >= minLag8kHz; i-- {
		dComp[i] += dComp[i-1] + dComp[i-2]
	}
	lengthDSrch = 0
	for i := minLag8kHz; i < maxLag8kHz+1; i++ {
		if dComp[i+1] > 0 {
			dSrch[lengthDSrch] = i
			lengthDSrch++
		}
	}
	for i := maxLag8kHz + 3; i >= minLag8kHz; i-- {
		dComp[i] += dComp[i-1] + dComp[i-2] + dComp[i-3]
	}
	lengthDComp := 0
	dCompOut := scratchSlice(&s.dCompOut, peCBufLen)
	for i := minLag8kHz; i < maxLag8kHz+4; i++ {
		if dComp[i] > 0 {
			dCompOut[lengthDComp] = i - 2
			lengthDComp++
		}
	}

	// ── SECOND STAGE, operating at 8 kHz ─────────────────────────────────
	cc := &s.cc
	clear(cc[:])
	stage2Off := peLtpMemLengthMs * 8
	stage2Len := stage2Off + nbSubfr*sfLength8kHz
	if fsKHz == 8 {
		stage2F = frameF[:stage2Len]
	} else {
		if cap(s.stage2F32) < stage2Len {
			s.stage2F32 = make([]float32, stage2Len)
		}
		stage2F = s.stage2F32[:stage2Len]
		for i, v := range frame8FIX[:stage2Len] {
			stage2F[i] = float32(v)
		}
	}
	// Above 8 kHz the samples are integers of 16 bits. Sums of their squares
	// are exact, so energies are differences of running sums.
	var squares []float64
	if fsKHz > 8 {
		squares = scratchSlice(&s.squares, len(stage2F)+1)
		sum := 0.0
		for i, v := range stage2F {
			sum += float64(float64(v) * float64(v))
			squares[i+1] = sum
		}
	}
	energyAt := func(from int) float64 {
		if squares != nil {
			return squares[from+sfLength8kHz] - squares[from]
		}
		return silkEnergyF32(stage2F[from : from+sfLength8kHz])
	}
	for k := 0; k < nbSubfr; k++ {
		base := stage2Off + k*sfLength8kHz
		energyTmp := energyAt(base) + 1.0
		for lags := dCompOut[:lengthDComp]; len(lags) > 0; {
			// Runs of adjacent lags share their correlation loop.
			n := 1
			for n < len(lags) && n < stage2Run && lags[n] == lags[0]+n {
				n++
			}
			var corr [stage2Run]float64
			last := lags[n-1]
			kernels.LagProducts64(stage2F[base:base+sfLength8kHz], stage2F[base-last:], sfLength8kHz/4, corr[:(n+3)&^3])
			for i, d := range lags[:n] {
				if crossCorr := corr[n-1-i]; crossCorr > 0.0 {
					cc[k][d] = float32(2 * crossCorr / (energyAt(base-d) + energyTmp))
				}
			}
			lags = lags[n:]
		}
	}

	ccmax := float32(0.0)
	ccmaxB := float32(-1000.0)
	cbimax := 0
	lag := -1

	var prevLagLog2 float32
	if prevLag > 0 {
		switch fsKHz {
		case 12:
			prevLag = (prevLag << 1) / 3
		case 16:
			prevLag = prevLag >> 1
		}
		if prevLag < len(pitchLagLog2Table) {
			prevLagLog2 = pitchLagLog2Table[prevLag]
		} else {
			prevLagLog2 = float32(3.32192809488736 * math.Log10(float64(prevLag)))
		}
	}

	var nbCbkSearch int
	cbStage2 := func(i int) []int { return silkCBLagsStage2[i][:] }
	if nbSubfr == peMaxNbSubfr {
		if fsKHz == 8 && complexity > silkPEMinComplex {
			nbCbkSearch = peNbCbksStage2Ext
		} else {
			nbCbkSearch = peNbCbksStage2
		}
	} else {
		cbStage2 = func(i int) []int { return silkCBLagsStage2_10ms[i][:] }
		nbCbkSearch = peNbCbksStage2_10
	}

	nbSubfrF := float32(nbSubfr)
	shortlagBias := float32(peShortlagBias) * nbSubfrF
	prevlagBias := float32(pePrevlagBias) * nbSubfrF
	prevlagBiasCorr := prevlagBias * float32(*ltpCorr)
	thres2 := nbSubfrF * float32(searchThres2)
	for k := 0; k < lengthDSrch; k++ {
		d := dSrch[k]
		var ccArr [peNbCbksStage2Ext]float32
		sums := ccArr[:nbCbkSearch]
		for i := 0; i < nbSubfr; i++ {
			lags := cbStage2(i)[:len(sums)]
			for j, l := range lags {
				sums[j] += cc[i][d+l]
			}
		}
		ccmaxNew := float32(-1000.0)
		cbimaxNew := 0
		for i, v := range sums {
			if v > ccmaxNew {
				ccmaxNew = v
				cbimaxNew = i
			}
		}
		lagLog2 := pitchLagLog2Table[d]
		ccmaxNewB := ccmaxNew - float32(shortlagBias*lagLog2)
		if prevLag > 0 {
			deltaLagLog2Sqr := lagLog2 - prevLagLog2
			deltaLagLog2Sqr = float32(deltaLagLog2Sqr * deltaLagLog2Sqr)
			ccmaxNewB = ccmaxNewB - float32(prevlagBiasCorr*deltaLagLog2Sqr)/(deltaLagLog2Sqr+0.5)
		}
		if ccmaxNewB > ccmaxB && ccmaxNew > thres2 {
			ccmaxB = ccmaxNewB
			ccmax = ccmaxNew
			lag = d
			cbimax = cbimaxNew
		}
	}

	if lag == -1 {
		*ltpCorr = 0.0
		return pitchOut, 0, 0, false
	}

	*ltpCorr = float64(ccmax / nbSubfrF)

	if fsKHz > 8 {
		if fsKHz == 12 {
			lag = int(silkRShiftRound(int64(silkSMULBB(int32(lag), 3)), 1))
		} else {
			lag <<= 1
		}
		lag = clampInt(lag, minLag, maxLag)
		startLag := silkMaxInt(lag-2, minLag)
		endLag := silkMinInt(lag+2, maxLag)
		lagNew := lag
		cbimax = 0
		ccmax = -1000.0

		var stage3 pitchStage3
		stage3.init(nbSubfr, complexity)
		stage3.calcCorr(s, frameF[:frameLength], startLag, sfLength)
		stage3.calcEnergy(frameF[:frameLength], startLag, sfLength)

		contourBias := float32(peFlatcontourBias) / float32(lag)
		var contourScale [peNbCbksStage3Max]float32
		for j := 0; j < stage3.nbCbk; j++ {
			contourScale[j] = float32(1.0) - float32(contourBias*float32(j))
		}

		targetOff := peLtpMemLengthMs * fsKHz
		energyTmp := silkEnergyF32(frameF[targetOff:targetOff+nbSubfr*sfLength]) + 1.0
		lagCounter := 0
		for d := startLag; d <= endLag; d++ {
			for j := 0; j < stage3.nbCbk; j++ {
				crossCorr := 0.0
				energy := energyTmp
				for k := range stage3.subfr[:nbSubfr] {
					sf := &stage3.subfr[k]
					at := sf.cb[j] - sf.lagLow + lagCounter
					crossCorr += sf.corr[at]
					energy += sf.energy[at]
				}
				var ccmaxNew float32
				if crossCorr > 0.0 {
					ccmaxNew = float32(2*crossCorr/energy) * contourScale[j]
				}
				if ccmaxNew > ccmax && (d+silkCBLagsStage3[0][j]) <= maxLag {
					ccmax = ccmaxNew
					lagNew = d
					cbimax = j
				}
			}
			lagCounter++
		}

		for k := 0; k < nbSubfr; k++ {
			pitchOut[k] = clampInt(lagNew+stage3.subfr[k].cb[cbimax], minLag, peMaxLagMs*fsKHz)
		}
		lagIndex = lagNew - minLag
		contourIndex = cbimax
	} else {
		for k := 0; k < nbSubfr; k++ {
			pitchOut[k] = clampInt(lag+cbStage2(k)[cbimax], minLag8kHz, peMaxLagMs*8)
		}
		lagIndex = lag - minLag8kHz
		contourIndex = cbimax
	}
	return pitchOut, lagIndex, contourIndex, true
}

// pitchStage3 holds the correlations and energies of the third stage. The C
// code spreads them over codebook entries and lags; here they stay by lag:
// those of entry j and lag number i are at cb[j]-lagLow+i.
type pitchStage3 struct {
	nbCbk, nbSubfr int
	subfr          [peMaxNbSubfr]struct {
		cb              []int // lag of each codebook entry
		lagLow, lagHigh int
		corr, energy    [stage3Lags]float64
	}
}

// stage3Lags is SCRATCH_SIZE, the most lags of a subframe.
const stage3Lags = 22

func (p *pitchStage3) init(nbSubfr, complexity int) {
	p.nbSubfr = nbSubfr
	p.nbCbk = peNbCbksStage3_10
	if nbSubfr == peMaxNbSubfr {
		p.nbCbk = silkNbCbkSearchsStage3[complexity]
	}
	for k := range p.subfr[:nbSubfr] {
		sf := &p.subfr[k]
		var lags [2]int
		if nbSubfr == peMaxNbSubfr {
			sf.cb, lags = silkCBLagsStage3[k][:], silkLagRangeStage3[complexity][k]
		} else {
			sf.cb, lags = silkCBLagsStage3_10ms[k][:], silkLagRangeStage3_10ms[k]
		}
		sf.lagLow, sf.lagHigh = lags[0], lags[1]
	}
}

// calcCorr ports silk_P_Ana_calc_corr_st3 on the float32 frame.
func (p *pitchStage3) calcCorr(s *pitchAnalysisScratch, frame []float32, startLag, sfLength int) {
	var xcorr [stage3Lags]float64
	target := sfLength << 2
	for k := range p.subfr[:p.nbSubfr] {
		sf := &p.subfr[k]
		n := sf.lagHigh - sf.lagLow + 1
		pitchXcorr32Into(s, frame[target:], frame[target-startLag-sf.lagHigh:], xcorr[:], sfLength, n)
		for i, v := range xcorr[:n] {
			sf.corr[n-1-i] = v
		}
		target += sfLength
	}
}

// calcEnergy ports silk_P_Ana_calc_energy_st3: the energies are computed
// recursively in double with float32 snapshots.
func (p *pitchStage3) calcEnergy(frameF []float32, startLag, sfLength int) {
	target := sfLength << 2
	for k := range p.subfr[:p.nbSubfr] {
		sf := &p.subfr[k]
		n := sf.lagHigh - sf.lagLow + 1
		basis := target - (startLag + sf.lagLow)
		energy := silkEnergyF32(frameF[basis:basis+sfLength]) + 1e-3
		sf.energy[0] = f32(energy)
		first, last := frameF[basis-n+1:basis], frameF[basis+sfLength-n+1:basis+sfLength]
		for i := 1; i < n; i++ {
			out, in := float64(last[len(last)-i]), float64(first[len(first)-i])
			energy -= float64(out * out)
			energy += float64(in * in)
			sf.energy[i] = f32(energy)
		}
		target += sfLength
	}
}

// findPitchLagsResult collects the checkpoints of silkFindPitchLagsFLP32.
type findPitchLagsResult struct {
	autoCorr     []float64
	reflCoef     []float64
	a            []float64
	reflCoef32   []float32
	a32          []float32
	resNrg       float64
	predGain     float64
	threshold    float64
	res          []float64
	res32        []float32
	pitchL       []int
	lagIndex     int
	contourIndex int
	ltpCorr      float64
	voiced       bool
}

// silkFindPitchLagsFLP32 ports silk_find_pitch_lags_FLP on an explicit
// x_buf of ltp_mem_length + frame_length + la_pitch float32-valued samples in
// int16 scale. When runCore is false only the whitening stages run (the
// libopus inactive/first-frame branch).
func silkFindPitchLagsFLP32(xBuf []float64, laPitch, winLen, order, fsKHz, nbSubfr, peComplexity int,
	speechActivityQ8, prevSignalType, inputTiltQ15, pitchEstThresholdQ16, prevLag int, ltpCorrIn float64, runCore bool) findPitchLagsResult {
	s := new(pitchAnalysisScratch)
	x32 := make([]float32, len(xBuf))
	kernels.Float64sToFloat32s(x32, xBuf)
	r := silkFindPitchLagsF32Scratch(s, x32, laPitch, winLen, order, fsKHz, nbSubfr, peComplexity,
		speechActivityQ8, prevSignalType, inputTiltQ15, pitchEstThresholdQ16, prevLag, ltpCorrIn, runCore)
	r.reflCoef = make([]float64, len(r.reflCoef32))
	kernels.Float32sToFloat64s(r.reflCoef, r.reflCoef32)
	r.a = make([]float64, len(r.a32))
	kernels.Float32sToFloat64s(r.a, r.a32)
	r.res = make([]float64, len(r.res32))
	kernels.Float32sToFloat64s(r.res, r.res32)
	return r
}

// silkFindPitchLagsF32Scratch is silkFindPitchLagsFLP32 on float32 x_buf and
// reused buffers: the slices in the result alias s and stay valid until the
// next call with the same s.
func silkFindPitchLagsF32Scratch(s *pitchAnalysisScratch, xBuf []float32, laPitch, winLen, order, fsKHz, nbSubfr, peComplexity int,
	speechActivityQ8, prevSignalType, inputTiltQ15, pitchEstThresholdQ16, prevLag int, ltpCorrIn float64, runCore bool) findPitchLagsResult {
	bufLen := len(xBuf)
	var r findPitchLagsResult

	if cap(s.wsig32) < winLen {
		s.wsig32 = make([]float32, winLen)
	}
	wsig := s.wsig32[:winLen]
	xStart := bufLen - winLen
	xs := xBuf[xStart:][:len(wsig)]
	for i, w := range s.window.weights(laPitch, winLen)[:len(wsig)] {
		wsig[i] = xs[i] * w
	}

	r.autoCorr = scratchSlice(&s.autoCorr, order+1)
	silkAutocorrLagsF32(wsig, 0, r.autoCorr)
	for i, v := range r.autoCorr {
		r.autoCorr[i] = float64(float32(v))
	}
	// auto_corr[0] += auto_corr[0] * FIND_PITCH_WHITE_NOISE_FRACTION + 1
	c0 := float32(r.autoCorr[0])
	c0 = c0 + (float32(c0*float32(findPitchWhiteNoiseFraction)) + 1.0)
	r.autoCorr[0] = float64(c0)

	var rcArr, aArr [silkMaxShapeLPCOrder]float32
	rc32, a32 := rcArr[:order], aArr[:order]
	resNrg32 := silkSchurF32(rc32, r.autoCorr, order)
	r.resNrg = float64(resNrg32)
	denom := resNrg32
	if denom < 1.0 {
		denom = 1.0
	}
	r.predGain = float64(c0 / denom)

	silkK2aF32(a32, rc32, order)
	silkBwexpanderF32(a32, order, float32(findPitchBandwidthExpansion))
	r.reflCoef32 = append(s.reflCoef32[:0], rc32...)
	s.reflCoef32 = r.reflCoef32
	r.a32 = append(s.a32[:0], a32...)
	s.a32 = r.a32

	if cap(s.res32) < bufLen {
		s.res32 = make([]float32, bufLen)
	}
	r.res32 = s.res32[:bufLen]
	clear(r.res32[:min(max(order, 0), bufLen)])
	if order > 0 && bufLen > order {
		kernels.LPCResidual32(r.res32[order:bufLen], xBuf, a32)
	}

	r.pitchL = scratchSlice(&s.pitchL, nbSubfr)
	if !runCore {
		return r
	}
	thrhld := float32(0.6)
	thrhld = thrhld - float32(float32(0.004)*float32(order))
	thrhld = thrhld - float32(float32(float32(0.1)*float32(speechActivityQ8))*float32(1.0/256.0))
	thrhld = thrhld - float32(float32(0.15)*float32(prevSignalType>>1))
	thrhld = thrhld - float32(float32(float32(0.1)*float32(inputTiltQ15))*float32(1.0/32768.0))
	r.threshold = float64(thrhld)
	thres1 := float64(float32(pitchEstThresholdQ16) * float32(1.0/65536.0))

	ltpCorr := ltpCorrIn
	pitchL, lagIndex, contourIndex, voiced := silkPitchAnalysisCoreF32Scratch(s, r.res32, &ltpCorr, prevLag, thres1, float64(thrhld), fsKHz, peComplexity, nbSubfr)
	r.pitchL = pitchL
	r.lagIndex = lagIndex
	r.contourIndex = contourIndex
	r.ltpCorr = ltpCorr
	r.voiced = voiced
	return r
}
