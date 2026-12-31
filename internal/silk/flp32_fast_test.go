package silk

import (
	"math"
	"math/rand"
	"testing"
)

func TestBurgModifiedSecondHalfReuseExact(t *testing.T) {
	r := rand.New(rand.NewSource(42))
	for _, tc := range []struct {
		subfrLen int
		order    int
	}{
		{50, 10},
		{76, 16},
		{96, 16},
	} {
		xs := make([]float32, 4*tc.subfrLen)
		for i := range xs {
			xs[i] = float32(r.Float64()*20000 - 10000)
		}
		var aFullWant, aFullGot, aHalfWant, aHalfGot [silkMaxLPCOrder]float64
		var halfCorr [silkMaxLPCOrder]float64
		_, nrgFullWant := silkBurgModifiedF32Into(aFullWant[:tc.order], xs, 1e-4, tc.subfrLen, 4, tc.order)
		_, nrgHalfWant := silkBurgModifiedF32Into(aHalfWant[:tc.order], xs[2*tc.subfrLen:], 1e-4, tc.subfrLen, 2, tc.order)

		_, nrgFullGot := silkBurgModifiedF32Core(aFullGot[:tc.order], xs, 1e-4, tc.subfrLen, 4, tc.order, halfCorr[:tc.order], nil)
		_, nrgHalfGot := silkBurgModifiedF32Core(aHalfGot[:tc.order], xs[2*tc.subfrLen:], 1e-4, tc.subfrLen, 2, tc.order, nil, halfCorr[:tc.order])

		if math.Float64bits(nrgFullGot) != math.Float64bits(nrgFullWant) {
			t.Fatalf("order=%d full nrg got=%v want=%v", tc.order, nrgFullGot, nrgFullWant)
		}
		if math.Float64bits(nrgHalfGot) != math.Float64bits(nrgHalfWant) {
			t.Fatalf("order=%d half nrg got=%v want=%v", tc.order, nrgHalfGot, nrgHalfWant)
		}
		for i := 0; i < tc.order; i++ {
			if math.Float64bits(aFullGot[i]) != math.Float64bits(aFullWant[i]) {
				t.Fatalf("order=%d full A[%d] got=%v want=%v", tc.order, i, aFullGot[i], aFullWant[i])
			}
			if math.Float64bits(aHalfGot[i]) != math.Float64bits(aHalfWant[i]) {
				t.Fatalf("order=%d half A[%d] got=%v want=%v", tc.order, i, aHalfGot[i], aHalfWant[i])
			}
		}
	}
}

func TestPitchLagLog2TableExact(t *testing.T) {
	for d := 1; d < len(pitchLagLog2Table); d++ {
		want := float32(silkLog2FLP(float64(d)))
		if math.Float32bits(pitchLagLog2Table[d]) != math.Float32bits(want) {
			t.Fatalf("d=%d: got %v want %v", d, pitchLagLog2Table[d], want)
		}
	}
}

func TestFloat32LPCAndNoiseShapeHelpersExact(t *testing.T) {
	r := rand.New(rand.NewSource(99))
	for _, order := range []int{10, 16, 24} {
		var autoCorr [silkMaxShapeLPCOrder + 1]float64
		autoCorr[0] = 1e6
		for i := 1; i <= order; i++ {
			autoCorr[i] = float64(float32((r.Float64()*2 - 1) * 1e5 / float64(i+1)))
		}
		var rc64, a64 [silkMaxShapeLPCOrder]float64
		var rc32, a32 [silkMaxShapeLPCOrder]float32
		nrg64 := silkSchurFLP32(rc64[:order], autoCorr[:order+1], order)
		nrg32 := silkSchurF32(rc32[:order], autoCorr[:order+1], order)
		if math.Float32bits(float32(nrg64)) != math.Float32bits(nrg32) {
			t.Fatalf("order=%d schur nrg got %v want %v", order, nrg32, nrg64)
		}
		silkK2aFLP32(a64[:order], rc64[:order], order)
		silkK2aF32(a32[:order], rc32[:order], order)
		chirp := float32(0.985)
		silkBwexpanderFLP32(a64[:order], order, float64(chirp))
		silkBwexpanderF32(a32[:order], order, chirp)
		for i := 0; i < order; i++ {
			if math.Float32bits(rc32[i]) != math.Float32bits(float32(rc64[i])) {
				t.Fatalf("order=%d rc[%d] got %v want %v", order, i, rc32[i], rc64[i])
			}
			if math.Float32bits(a32[i]) != math.Float32bits(float32(a64[i])) {
				t.Fatalf("order=%d a[%d] got %v want %v", order, i, a32[i], a64[i])
			}
		}
	}
}
