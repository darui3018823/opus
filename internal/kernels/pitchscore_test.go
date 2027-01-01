package kernels

import (
	"math"
	"math/rand"
	"testing"
)

func TestPitchScores(t *testing.T) { runTrials(t, 77, 1000, checkPitchScores) }

func checkPitchScores(t *testing.T, r *rand.Rand, trial int) {
	lags, n := r.Intn(60), r.Intn(40)
	nan := float32(math.NaN())
	// NaN around the slices shows reads outside of them.
	buf := make([]float32, n+lags+2)
	y := buf[1 : n+lags+1]
	amp := math.Exp(3 * r.NormFloat64())
	for i := range y {
		y[i] = float32(amp * r.NormFloat64())
	}
	buf[0], buf[len(buf)-1] = nan, nan
	corr := make([]float32, lags+2)
	xcorr := corr[1 : lags+1]
	for i := range xcorr {
		xcorr[i] = float32(1e6 * r.NormFloat64())
		if r.Intn(20) == 0 {
			xcorr[i] = nan
		}
	}
	corr[0], corr[lags+1] = nan, nan

	energy, total := float32(1), float32(1)
	for i, v := range y {
		if i < n {
			energy += float32(v * v)
		}
		total += float32(v * v)
	}
	slack := total * float32(r.Intn(3)) / 1024
	const mark = -7
	scores, peaks := make([]float32, lags+1), make([]float32, (lags+7)/8+1)
	scores[lags], peaks[len(peaks)-1] = mark, mark
	if !PitchScores(scores, peaks, xcorr, y, n, energy, slack) {
		if hasPitchScores() {
			t.Fatal("not done")
		}
		return
	}
	if scores[lags] != mark || peaks[len(peaks)-1] != mark {
		t.Fatalf("lags %d: write past the end", lags)
	}
	want, wantPeaks := make([]float32, lags), make([]float32, len(peaks)-1)
	pitchScoresGeneric(want, wantPeaks, xcorr, y[:lags], y[n:][:lags], energy, slack)
	for i, w := range want {
		// The energies differ by about 2^-20 of the total.
		den := float32(1e-24) * xcorr[i] * xcorr[i] / w
		tolerance := w * (1.0/(1<<20) + total/(1<<18)/den)
		if w == 0 && scores[i] != 0 || w != 0 && !(fabs32(scores[i]-w) <= tolerance) {
			t.Fatalf("lags %d n %d: score %d is %g, want about %g", lags, n, i, scores[i], w)
		}
	}
	for b, p := range peaks[:len(peaks)-1] {
		var m float32
		for _, v := range scores[8*b : min(8*b+8, lags)] {
			m = max(m, v)
		}
		if p != m {
			t.Fatalf("lags %d: peak %d is %g, want %g", lags, b, p, m)
		}
	}
}
