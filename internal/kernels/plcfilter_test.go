package kernels

import (
	"math/rand"
	"testing"
)

func TestFIR24MatchesReference(t *testing.T) { runTrials(t, 134, 300, checkFIR24) }

func checkFIR24(t *testing.T, r *rand.Rand, trial int) {
	n := r.Intn(70)
	x := make([]float32, n+PLCOrder)
	fillFloat32(r, x, trial%3 == 0)
	var num [PLCOrder]float32
	fillFloat32(r, num[:], trial%3 == 0)
	got, want := make([]float32, n+1), make([]float32, n+1)
	got[n], want[n] = 7, 7
	for i := 0; i < n; i++ {
		sum := x[PLCOrder+i]
		for j := 0; j < PLCOrder; j++ {
			sum += float32(num[PLCOrder-1-j] * x[i+j])
		}
		want[i] = sum
	}
	FIR24(got[:n], x, &num)
	if i := sameSlices(got, want); i >= 0 {
		t.Fatalf("n %d trial %d: value %d is %v, want %v", n, trial, i, got[i], want[i])
	}
}

func TestIIR24MatchesReference(t *testing.T) { runTrials(t, 135, 300, checkIIR24) }

func checkIIR24(t *testing.T, r *rand.Rand, trial int) {
	n := 4 * r.Intn(50)
	if trial%50 == 0 {
		n = 2000 // more than the kernel's stack buffer
	}
	x := make([]float32, n+1)
	var den, hist [PLCOrder]float32
	fillFloat32(r, x, trial%3 == 0)
	fillFloat32(r, den[:], trial%3 == 0)
	fillFloat32(r, hist[:], trial%3 == 0)
	if trial%3 != 0 {
		for i := range den {
			den[i] *= 1e-3 // keeps the recursion from overflowing
		}
	}
	x[n] = 7

	// celt_iir as written in C.
	want := append([]float32(nil), x...)
	yy := make([]float32, n+PLCOrder)
	for i, v := range hist {
		yy[i] = -v
	}
	const ord = PLCOrder
	for i := 0; i+3 < n; i += 4 {
		sum := [4]float32(want[i : i+4])
		for k := range sum {
			for j := 0; j < ord; j++ {
				sum[k] += float32(den[ord-1-j] * yy[i+k+j])
			}
		}
		yy[i+ord] = -sum[0]
		sum[1] += float32(yy[i+ord] * den[0])
		yy[i+ord+1] = -sum[1]
		sum[2] += float32(yy[i+ord+1] * den[0])
		sum[2] += float32(yy[i+ord] * den[1])
		yy[i+ord+2] = -sum[2]
		sum[3] += float32(yy[i+ord+2] * den[0])
		sum[3] += float32(yy[i+ord+1] * den[1])
		sum[3] += float32(yy[i+ord] * den[2])
		yy[i+ord+3] = -sum[3]
		copy(want[i:], sum[:])
	}
	IIR24(x[:n], &den, &hist)
	if i := sameSlices(x, want); i >= 0 {
		t.Fatalf("n %d trial %d: value %d is %v, want %v", n, trial, i, x[i], want[i])
	}
}

func BenchmarkPLCFilters(b *testing.B) {
	r := rand.New(rand.NewSource(136))
	x := make([]float32, 1080+PLCOrder)
	fillFloat32(r, x, false)
	y := make([]float32, 1080)
	var c, hist [PLCOrder]float32
	for i := range c {
		c[i] = float32(r.NormFloat64()) * 1e-3
	}
	b.Run("fir/"+Features(), func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			FIR24(y, x, &c)
		}
	})
	b.Run("iir/"+Features(), func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			copy(y, x)
			IIR24(y, &c, &hist)
		}
	})
}
