package kernels

import (
	"math"
	"math/rand"
	"testing"
)

func TestDotF32MatchesScalar(t *testing.T) { runTrials(t, 99, 600, checkDotF32) }

func checkDotF32(t *testing.T, r *rand.Rand, trial int) {
	n := r.Intn(130)
	x, y := make([]float32, n), make([]float32, n)
	fillFloat32(r, x, trial%4 == 0)
	fillFloat32(r, y, trial%4 == 1)

	wantIP, wantEn := 0.0, 0.0
	i := 0
	for ; i < n-3; i += 4 {
		wantIP += float64(float64(x[i])*float64(y[i])) + float64(float64(x[i+1])*float64(y[i+1])) +
			float64(float64(x[i+2])*float64(y[i+2])) + float64(float64(x[i+3])*float64(y[i+3]))
		x0, x1, x2, x3 := float64(x[i]), float64(x[i+1]), float64(x[i+2]), float64(x[i+3])
		wantEn += float64(x0*x0) + float64(x1*x1) + float64(x2*x2) + float64(x3*x3)
	}
	for ; i < n; i++ {
		wantIP += float64(float64(x[i]) * float64(y[i]))
		v := float64(x[i])
		wantEn += float64(v * v)
	}
	gotIP := InnerProductF32(x, y)
	gotEn := EnergyF32(x)
	if math.Float64bits(gotIP) != math.Float64bits(wantIP) {
		t.Fatalf("trial %d n %d: InnerProductF32 = %v (%x), want %v (%x)", trial, n, gotIP, math.Float64bits(gotIP), wantIP, math.Float64bits(wantIP))
	}
	if math.Float64bits(gotEn) != math.Float64bits(wantEn) {
		t.Fatalf("trial %d n %d: EnergyF32 = %v (%x), want %v (%x)", trial, n, gotEn, math.Float64bits(gotEn), wantEn, math.Float64bits(wantEn))
	}
}
