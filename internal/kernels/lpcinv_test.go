package kernels

import (
	"math/rand"
	"testing"
)

func TestLPCInversePredGainQ12MatchesGeneric(t *testing.T) {
	runTrials(t, 102, 1000, checkLPCInv)
}

func checkLPCInv(t *testing.T, r *rand.Rand, trial int) {
	order := []int{2, 6, 10, 12, 16, 20, 24}[trial%7]
	a := make([]int16, order)
	switch trial % 5 {
	case 0: // stable small coefficients
		for i := range a {
			a[i] = int16(r.Intn(1200) - 600)
		}
	case 1: // moderately resonant (mix of stable & unstable)
		for i := range a {
			a[i] = int16(r.Intn(4000) - 2000)
		}
	case 2: // large / unstable / overflow-prone
		for i := range a {
			a[i] = int16(r.Intn(20000) - 10000)
		}
	case 3: // DC unstable
		for i := range a {
			a[i] = int16(300 + r.Intn(400))
		}
	default: // full int16 range
		for i := range a {
			a[i] = int16(r.Uint32())
		}
	}
	want := lpcInvPredGainQ12Generic(a, order)
	got := LPCInversePredGainQ12(a, order)
	if got != want {
		t.Fatalf("trial %d order %d: got %d, want %d (a=%v)", trial, order, got, want, a)
	}
}
