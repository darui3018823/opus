package kernels

import (
	"math/rand"
	"testing"
)

func TestScaleMatchesScalar(t *testing.T) { runTrials(t, 80, 400, checkScale) }

func checkScale(t *testing.T, r *rand.Rand, trial int) {
	n := r.Intn(70)
	src := make([]float32, n)
	fillFloat32(r, src, trial%3 == 0)
	ints := make([]int32, n)
	for i := range ints {
		ints[i] = int32(r.Uint32()) >> r.Intn(32)
	}
	g := float32(r.NormFloat64())
	want := make([]float32, n+1)
	wantInt := make([]float32, n+1)
	for i := range src {
		want[i] = src[i] * g
		wantInt[i] = float32(ints[i]) * g
	}
	got := make([]float32, n+1)
	Scale(got, src, g)
	if i := sameSlices(got, want); i >= 0 {
		t.Fatalf("n %d: [%d] = %v, want %v", n, i, got[i], want[i])
	}
	ScaleInt32(got, ints, g)
	if i := sameSlices(got, wantInt); i >= 0 {
		t.Fatalf("int32 n %d: [%d] = %v, want %v", n, i, got[i], wantInt[i])
	}
	Scale(src, src, g)
	if i := sameSlices(src, want[:n]); i >= 0 {
		t.Fatalf("in place n %d: [%d] = %v, want %v", n, i, src[i], want[i])
	}
}

func TestSum32MatchesScalar(t *testing.T) { runTrials(t, 81, 400, checkSum32) }

// checkSum32 covers Sum32 and Mul32.
func checkSum32(t *testing.T, r *rand.Rand, trial int) {
	n := r.Intn(70)
	a, b := make([]float32, n), make([]float32, n)
	fillFloat32(r, a, trial%3 == 0)
	fillFloat32(r, b, trial%3 == 0)
	want := make([]float32, n+1)
	got := make([]float32, n+1)
	for i := range a {
		want[i] = a[i] * b[i]
	}
	Mul32(got[:n], a, b)
	if i := sameSlices(got, want); i >= 0 {
		t.Fatalf("product n %d: [%d] = %v, want %v", n, i, got[i], want[i])
	}
	for i := range a {
		want[i] = a[i] + b[i]
	}
	Sum32(got[:n], a, b)
	if i := sameSlices(got, want); i >= 0 {
		t.Fatalf("n %d: [%d] = %v, want %v", n, i, got[i], want[i])
	}
	Sum32(a, a, b)
	if i := sameSlices(a, want[:n]); i >= 0 {
		t.Fatalf("in place n %d: [%d] = %v, want %v", n, i, a[i], want[i])
	}
}
