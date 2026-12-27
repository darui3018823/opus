package kernels

import (
	"math"
	"math/rand"
	"testing"
)

func TestHalfBand2MatchesGeneric(t *testing.T) { runTrials(t, 51, 500, checkHalfBand2) }

func checkHalfBand2(t *testing.T, r *rand.Rand, trial int) {
	n := r.Intn(80)
	src := make([]float32, 2*n)
	fillFloat32(r, src, trial%4 == 0)
	a := make([]float32, n)
	fillFloat32(r, a, trial%4 == 0)
	b := append([]float32(nil), a...)
	HalfBand2(a, src, trial%2 == 0)
	halfBand2Generic(b, src, trial%2 == 0, 1)
	if i := sameSlices(a, b); i >= 0 {
		t.Fatalf("trial %d n %d: %d got %v want %v", trial, n, i, a[i], b[i])
	}
}

func TestFIRInPlace32MatchesDefinition(t *testing.T) { runTrials(t, 52, 500, checkFIRInPlace32) }

func checkFIRInPlace32(t *testing.T, r *rand.Rand, trial int) {
	n, order := r.Intn(90), r.Intn(8)
	a, coef := make([]float32, n), make([]float32, order)
	fillFloat32(r, a, trial%4 == 0)
	fillFloat32(r, coef, trial%4 == 0)
	b := make([]float32, n)
	for i := range b {
		b[i] = a[i]
		for j, c := range coef {
			var v float32
			if i-1-j >= 0 {
				v = a[i-1-j]
			}
			b[i] += float32(c * v)
		}
	}
	FIRInPlace32(a, coef)
	if i := sameSlices(a, b); i >= 0 {
		t.Fatalf("trial %d n %d order %d: %d got %v want %v", trial, n, order, i, a[i], b[i])
	}
}

func TestMaxAbs64MatchesScalar(t *testing.T) { runTrials(t, 53, 500, checkMaxAbs64) }

func checkMaxAbs64(t *testing.T, r *rand.Rand, trial int) {
	x := make([]float64, r.Intn(100))
	var want float32
	for i := range x {
		v := float32(r.NormFloat64())
		if trial%3 == 0 {
			v = specialFloat32(r)
		}
		x[i] = float64(v)
		if v > want {
			want = v
		} else if -v > want {
			want = -v
		}
	}
	if got := MaxAbs64(x); !sameBits(got, want) {
		t.Fatalf("trial %d: got %v want %v", trial, got, want)
	}
}

func TestEnergyEstimate64IsClose(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		r := rand.New(rand.NewSource(54))
		for trial := 0; trial < 200; trial++ {
			x := make([]float64, r.Intn(12000))
			var want float32
			for i := range x {
				x[i] = r.NormFloat64()
				want += float32(float32(x[i]) * float32(x[i]))
			}
			if got := EnergyEstimate64(x); got > want*1.002 || got < want/1.002 {
				t.Fatalf("trial %d n %d: got %v want about %v", trial, len(x), got, want)
			}
			if len(x) > 0 {
				x[r.Intn(len(x))] = math.NaN()
				if got := EnergyEstimate64(x); got == got {
					t.Fatalf("NaN lost: got %v", got)
				}
			}
		}
	})
}

func TestAbsSumEstimate32IsClose(t *testing.T) { runTrials(t, 55, 300, checkAbsSumEstimate32) }

func checkAbsSumEstimate32(t *testing.T, r *rand.Rand, trial int) {
	// Guard samples around x show reads outside of it.
	buf := make([]float32, r.Intn(1000)+2)
	for i := range buf {
		buf[i] = float32(math.NaN())
	}
	x := buf[1 : len(buf)-1]
	var want float32
	for i := range x {
		x[i] = float32(r.Intn(2001)-1000) / 7
		want += fabs32(x[i])
	}
	if got := AbsSumEstimate32(x); got > want*1.0002 || got < want*0.9998 || got != got {
		t.Fatalf("trial %d n %d: got %v want about %v", trial, len(x), got, want)
	}
	if len(x) > 0 {
		x[r.Intn(len(x))] = float32(math.NaN())
		if got := AbsSumEstimate32(x); got == got {
			t.Fatalf("NaN lost: got %v", got)
		}
	}
}
