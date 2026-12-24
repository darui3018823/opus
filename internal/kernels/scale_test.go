package kernels

import (
	"math/rand"
	"testing"
)

func TestScaleMatchesScalar(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		r := rand.New(rand.NewSource(80))
		for trial := 0; trial < 400; trial++ {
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
	})
}
