package kernels

import (
	"math"
	"math/rand"
	"testing"
)

func TestEstimatesAreClose(t *testing.T) { runTrials(t, 99, 500, checkEstimates) }

func checkEstimates(t *testing.T, r *rand.Rand, trial int) {
	n := r.Intn(200)
	// NaN around the slices shows reads outside of them.
	bufX, bufY := make([]float32, n+2), make([]float32, n+2)
	for i := range bufX {
		bufX[i], bufY[i] = float32(r.NormFloat64()), float32(r.NormFloat64())
	}
	nan := float32(math.NaN())
	bufX[0], bufX[n+1], bufY[0], bufY[n+1] = nan, nan, nan, nan
	x, y := bufX[1:n+1], bufY[1:n+1]
	var dot, mag, lr, ms, xx, yy, mm, ss float32
	for i := range x {
		p := float32(x[i] * y[i])
		dot += p
		mag += fabs32(p)
		xx += float32(x[i] * x[i])
		yy += float32(y[i] * y[i])
		mm += float32((x[i] + y[i]) * (x[i] + y[i]))
		ss += float32((x[i] - y[i]) * (x[i] - y[i]))
		lr += fabs32(x[i]) + fabs32(y[i])
		ms += fabs32(x[i]+y[i]) + fabs32(x[i]-y[i])
	}
	near := func(name string, got, want, scale float32) {
		if !(fabs32(got-want) <= scale/(1<<14)) {
			t.Fatalf("n %d %s: got %v want about %v", n, name, got, want)
		}
	}
	gotDot, gotMag := DotEstimate32(x, y)
	near("dot", gotDot, dot, mag)
	near("magnitudes", gotMag, mag, mag)
	gotLR, gotMS := StereoAbsEstimate(x, y)
	near("left/right", gotLR, lr, lr)
	near("mid/side", gotMS, ms, ms)
	gotXX, gotYY := EnergyEstimates(x, y, false)
	near("left energy", gotXX, xx, xx)
	near("right energy", gotYY, yy, yy)
	gotMM, gotSS := EnergyEstimates(x, y, true)
	near("mid energy", gotMM, mm, mm)
	near("side energy", gotSS, ss, ss)
	if n > 0 {
		x[r.Intn(n)] = nan
		gotDot, gotMag = DotEstimate32(x, y)
		gotLR, gotMS = StereoAbsEstimate(x, y)
		gotXX, _ = EnergyEstimates(x, y, false)
		_, gotYY = EnergyEstimates(y, x, false)
		gotMM, gotSS = EnergyEstimates(x, y, true)
		if gotXX == gotXX || gotYY == gotYY || gotMM == gotMM || gotSS == gotSS {
			t.Fatalf("n %d: NaN lost in the energies", n)
		}
		if gotDot == gotDot || gotMag == gotMag || gotLR == gotLR || gotMS == gotMS {
			t.Fatalf("n %d: NaN lost", n)
		}
	}
}
