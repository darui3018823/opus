package celt

import (
	"math"
	"math/rand"
	"testing"

	"github.com/darui3018823/opus/internal/kernels"
)

// The functions below follow find_best_pitch, pitch_search and
// remove_doubling loop by loop, as the reference for the versions in
// prefilter_flp32.go that skip and overlap work.

func findBestPitchRef(xcorr []float32, y []float32, length, maxPitch int, bestPitch *[2]int) {
	Syy := float32(1)
	bestNum := [2]float32{-1, -1}
	bestDen := [2]float32{0, 0}
	bestPitch[0] = 0
	bestPitch[1] = 1
	for j := 0; j < length; j++ {
		Syy += float32(y[j] * y[j])
	}
	for i := 0; i < maxPitch; i++ {
		if xcorr[i] > 0 {
			// Considering the range of xcorr16, this should avoid both
			// underflows and overflows (inf) when squaring xcorr16.
			xcorr16 := xcorr[i] * float32(1e-12)
			num := float32(xcorr16 * xcorr16)
			if float32(num*bestDen[1]) > float32(bestNum[1]*Syy) {
				if float32(num*bestDen[0]) > float32(bestNum[0]*Syy) {
					bestNum[1] = bestNum[0]
					bestDen[1] = bestDen[0]
					bestPitch[1] = bestPitch[0]
					bestNum[0] = num
					bestDen[0] = Syy
					bestPitch[0] = i
				} else {
					bestNum[1] = num
					bestDen[1] = Syy
					bestPitch[1] = i
				}
			}
		}
		Syy += float32(y[i+length]*y[i+length]) - float32(y[i]*y[i])
		if Syy < 1 {
			Syy = 1
		}
	}
}

func pitchSearchRef(xLP []float32, y []float32, length, maxPitch int) int {
	lag := length + maxPitch
	// Stack buffers cover the encoder (960 + 979) and PLC (1328 + 620) sizes.
	var xLP4Arr, yLP4Arr, xcorrArr [512]float32
	xLP4, yLP4, xcorr := xLP4Arr[:], yLP4Arr[:], xcorrArr[:]
	if length>>2 > len(xLP4Arr) {
		xLP4 = make([]float32, length>>2)
	}
	if lag>>2 > len(yLP4Arr) {
		yLP4 = make([]float32, lag>>2)
	}
	if maxPitch>>1 > len(xcorrArr) {
		xcorr = make([]float32, maxPitch>>1)
	}
	xLP4, yLP4, xcorr = xLP4[:length>>2], yLP4[:lag>>2], xcorr[:maxPitch>>1]
	// Downsample by 2 again.
	for j := 0; j < length>>2; j++ {
		xLP4[j] = xLP[2*j]
	}
	for j := 0; j < lag>>2; j++ {
		yLP4[j] = y[2*j]
	}
	var bestPitch [2]int
	// Coarse search with 4x decimation.
	pitchXcorr32(xLP4, yLP4, xcorr, length>>2, maxPitch>>2)
	findBestPitchRef(xcorr, yLP4, length>>2, maxPitch>>2, &bestPitch)
	// Finer search with 2x decimation, only within two lags of the two
	// coarse candidates. Each run of consecutive lags goes through the
	// cross-correlation kernel, which sums every lag in index order with
	// float32 rounding, as celt_inner_prod does, but several lags at once.
	clear(xcorr)
	near := func(i int) bool { return abs(i-2*bestPitch[0]) <= 2 || abs(i-2*bestPitch[1]) <= 2 }
	for i := 0; i < maxPitch>>1; {
		if !near(i) {
			i++
			continue
		}
		lo := i
		for i < maxPitch>>1 && near(i) {
			i++
		}
		run := xcorr[lo:i]
		pitchXcorr32(xLP, y[lo:], run, length>>1, i-lo)
		for k, sum := range run {
			if sum < -1 {
				run[k] = -1
			}
		}
	}
	findBestPitchRef(xcorr, y, length>>1, maxPitch>>1, &bestPitch)
	// Refine by pseudo-interpolation.
	offset := 0
	if bestPitch[0] > 0 && bestPitch[0] < (maxPitch>>1)-1 {
		a := xcorr[bestPitch[0]-1]
		b := xcorr[bestPitch[0]]
		c := xcorr[bestPitch[0]+1]
		if (c - a) > float32(0.7)*(b-a) {
			offset = 1
		} else if (a - c) > float32(0.7)*(b-c) {
			offset = -1
		}
	}
	return 2*bestPitch[0] - offset
}

func removeDoublingRef(x []float32, maxPeriod, minPeriod, N, T0 int, prevPeriod int, prevGain float32) (float32, int) {
	minPeriod0 := minPeriod
	maxPeriod /= 2
	minPeriod /= 2
	T0 /= 2
	prevPeriod /= 2
	N /= 2
	xs := x[maxPeriod:] // xs[-i] is x[maxPeriod-i]
	at := func(i int) float32 { return x[maxPeriod+i] }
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
	var lagArr [2 + 2*14]int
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
	for k, lag := range lags {
		sums[k] = innerProd32(xs, x[lag:], N)
	}
	xx, xy := sums[0], sums[1]
	yyLookup[0] = xx
	yy := xx
	for i := 1; i <= maxPeriod; i++ {
		yy = yy + float32(at(-i)*at(-i)) - float32(at(N-i)*at(N-i))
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
	// xcorr[k] is the correlation at lag T+k-1. The kernel's lag i starts
	// at x[maxPeriod-T-1+i], so it yields them in reverse.
	var rev [3]float32
	pitchXcorr32(xs, x[maxPeriod-T-1:], rev[:], N, 3)
	xcorr := [3]float32{rev[2], rev[1], rev[0]}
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

// pitchTestSignal fills a buffer with one of several kinds of input.
func pitchTestSignal(r *rand.Rand, n int) []float32 {
	x := make([]float32, n)
	kind := r.Intn(8)
	period := 8 + r.Intn(500)
	amp := float32(math.Pow(10, r.Float64()*9-4))
	for i := range x {
		var v float64
		switch kind {
		case 0:
			v = r.Float64()*2 - 1
		case 1: // periodic with a little noise
			v = math.Sin(2*math.Pi*float64(i)/float64(period)) + 0.1*r.Float64()
		case 2: // pulses
			if i%period == 0 {
				v = 1
			}
		case 3: // onset
			if i > n/2 {
				v = r.Float64()*2 - 1
			}
		case 4: // decay
			v = (r.Float64()*2 - 1) * math.Exp(-float64(i)/100)
		case 5: // constant
			v = 1
		case 6: // silence
		case 7:
			v = r.Float64()
			if r.Intn(300) == 0 {
				v = math.NaN()
			}
		}
		x[i] = float32(v) * amp
	}
	return x
}

func TestPitchSearchMatchesReference(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	shapes := [][2]int{{960, 979}, {480, 979}, {240, 979}, {120, 979}, {1328, 620}}
	for iter := 0; iter < 3000; iter++ {
		sh := shapes[iter%len(shapes)]
		length, maxPitch := sh[0], sh[1]
		y := pitchTestSignal(r, (length+maxPitch)/2+16)
		x := y[len(y)-length/2-8:]
		if r.Intn(4) == 0 {
			x = pitchTestSignal(r, length/2)
		}
		if got, want := pitchSearch32Scratch(x, y, length, maxPitch, new(pitchSearchScratch)), pitchSearchRef(x, y, length, maxPitch); got != want {
			t.Fatalf("iter %d length %d: got %d, want %d", iter, length, got, want)
		}
	}
}

func TestRemoveDoublingMatchesReference(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	for iter := 0; iter < 5000; iter++ {
		N := 120 << uint(r.Intn(4))
		x := pitchTestSignal(r, (combFilterMaxPeriod+N)/2)
		T0 := 2*combFilterMinPeriod + r.Intn(combFilterMaxPeriod-2*combFilterMinPeriod)
		prev := r.Intn(combFilterMaxPeriod)
		if r.Intn(2) == 0 {
			prev = T0/(1+r.Intn(5)) + r.Intn(5)
		}
		gain := float32(r.Intn(8)) * 0.09375
		g, p := removeDoubling32(x, combFilterMaxPeriod, combFilterMinPeriod, N, T0, prev, gain)
		wg, wp := removeDoublingRef(x, combFilterMaxPeriod, combFilterMinPeriod, N, T0, prev, gain)
		if p != wp || (g != wg && (g == g || wg == wg)) {
			t.Fatalf("iter %d N %d T0 %d: got %v %d, want %v %d", iter, N, T0, g, p, wg, wp)
		}
	}
}

// TestPitchEstimatesDecide checks the estimates of the pitch search against
// the exact search where they decide, and that they do for most signals.
func TestPitchEstimatesDecide(t *testing.T) {
	if !kernels.PitchScores(make([]float32, 8), make([]float32, 1), make([]float32, 8), make([]float32, 8), 0, 1, 0) {
		t.Skip("no fast scores on this build")
	}
	r := rand.New(rand.NewSource(4))
	coarse, fine := 0, 0
	const trials = 2000
	for iter := range trials {
		n := 60 << uint(r.Intn(4))
		const maxPitch = 979 / 2
		y := pitchTestSignal(r, n+maxPitch+1)
		x := y[len(y)-n:]
		energies := newPitchEnergies(x, y, n)

		xcorr := make([]float32, maxPitch)
		pitchXcorr32(x, y, xcorr, n, maxPitch)
		if lag0, lag1, ok := energies.bestCoarse(make([]float32, 2*maxPitch), xcorr, y, n); ok {
			coarse++
			want0, want1 := bestCoarsePitches(xcorr, y, n)
			if min(lag0, lag1) != min(want0, want1) || max(lag0, lag1) != max(want0, want1) {
				t.Fatalf("iter %d n %d: lags %d and %d, want %d and %d", iter, n, lag0, lag1, want0, want1)
			}
		}

		var lags []int
		var sums []float32
		at := r.Intn(8)
		for len(lags) < 1+iter%10 {
			lags, sums = append(lags, at), append(sums, xcorr[at])
			at++
			if len(lags) == 5 {
				at += r.Intn(maxPitch - 20)
			}
		}
		if lag, ok := energies.bestFine(sums, y, lags); ok {
			fine++
			if want := bestFinePitch(sums, y, lags, n); lag != want {
				t.Fatalf("iter %d n %d: fine lag %d, want %d", iter, n, lag, want)
			}
		}
	}
	t.Logf("%d coarse and %d fine searches of %d decided", coarse, fine, trials)
	if coarse < trials/5 || fine < trials/5 {
		t.Errorf("only %d coarse and %d fine searches of %d decided", coarse, fine, trials)
	}
}
