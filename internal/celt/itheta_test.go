package celt

import (
	"math"
	"math/rand"
	"testing"
)

// TestIthetaEstimate checks that the estimated angle stays well inside the
// tolerance that stereoIthetaF allows for, and that stereoIthetaF returns
// the exact angle.
func TestIthetaEstimate(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	var worst float64
	estimated := 0
	const trials = 200000
	for trial := range trials {
		n := 1 + r.Intn(24)
		if trial%8 == 0 {
			n = 1 + r.Intn(176)
		}
		X, Y := make([]float32, n), make([]float32, n)
		gx := math.Exp(6 * r.NormFloat64())
		gy := gx
		if trial%3 != 0 {
			gy = gx * math.Exp(3*r.NormFloat64())
		}
		for i := range X {
			X[i], Y[i] = float32(gx*r.NormFloat64()), float32(gy*r.NormFloat64())
			switch trial % 16 {
			case 3: // nearly equal energies
				Y[i] = X[i] * (1 + float32(r.Intn(3)-1)/(1<<22))
			case 5: // only a few pulses
				X[i], Y[i] = float32(r.Intn(3)-1), float32(r.Intn(3)-1)
			case 7:
				Y[i] = 0
			}
		}
		stereo := trial%2 == 0
		exact := exactItheta(X, Y, stereo)
		if q30, ok := estimateItheta(X, Y, stereo); ok {
			estimated++
			worst = max(worst, math.Abs(float64(q30)-float64(exact))/float64(ithetaTolerance(n)))
		}
		if got := stereoIthetaF(X, Y, stereo, n); got != int(exact>>16) {
			t.Fatalf("n %d stereo %v: angle %d, want %d", n, stereo, got, exact>>16)
		}
	}
	t.Logf("%d estimated, worst difference %.3f of the tolerance", estimated, worst)
	if worst > 0.5 {
		t.Errorf("the estimates differ by %.3f of the tolerance", worst)
	}
	if estimated < trials/2 {
		t.Errorf("only %d of %d angles estimated", estimated, trials)
	}

	inf, nan := float32(math.Inf(1)), float32(math.NaN())
	for _, v := range []float32{0, 1e-30, 1e-10, 1e18, inf, nan} {
		for _, w := range []float32{0, 1e-30, 1e-10, 1, 1e18, inf, nan} {
			X, Y := []float32{v, v, v, v, v}, []float32{w, w, w, w, w}
			for _, stereo := range []bool{false, true} {
				if got, want := stereoIthetaF(X, Y, stereo, 5), int(exactItheta(X, Y, stereo)>>16); got != want {
					t.Errorf("%g/%g stereo %v: angle %d, want %d", v, w, stereo, got, want)
				}
			}
		}
	}
}
