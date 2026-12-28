package silk

import (
	"math/rand"
	"testing"
)

func BenchmarkBurgModifiedF32(b *testing.B) {
	// A 20 ms frame at 16 kHz.
	r := rand.New(rand.NewSource(93))
	x := make([]float32, 4*96)
	var s float64
	for i := range x {
		s = 0.9*s + 1000*r.NormFloat64()
		x[i] = float32(s)
	}
	a := make([]float64, 16)
	for range b.N {
		silkBurgModifiedF32Into(a, x, 1e-4, 96, 4, 16)
	}
}
