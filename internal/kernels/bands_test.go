package kernels

import (
	"math/rand"
	"testing"
)

func TestHaarMatchesScalar(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		r := rand.New(rand.NewSource(81))
		for trial := 0; trial < 2000; trial++ {
			stride := []int{1, 2, 3, 4, 8, 12, 16}[r.Intn(7)]
			n := r.Intn(180)
			src := make([]float32, n)
			fillFloat32(r, src, trial%3 == 0)
			got := make([]float32, n)
			want := append([]float32(nil), src...)
			copy(got, src)
			for i := 0; i+2*stride <= n; i += 2 * stride {
				for j := i; j < i+stride; j++ {
					a, b := float32(haarGain*src[j]), float32(haarGain*src[j+stride])
					want[j], want[j+stride] = a+b, a-b
				}
			}
			Haar(got, src, stride)
			if i := sameSlices(got, want); i >= 0 {
				t.Fatalf("n %d stride %d: [%d] = %v, want %v", n, stride, i, got[i], want[i])
			}
			Haar(src, src, stride)
			if i := sameSlices(src, want); i >= 0 {
				t.Fatalf("in place n %d stride %d: [%d] = %v, want %v", n, stride, i, src[i], want[i])
			}
		}
	})
}

func TestStereoMergeMatchesScalar(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		r := rand.New(rand.NewSource(82))
		for trial := 0; trial < 1000; trial++ {
			n := r.Intn(70)
			x, y := make([]float32, n), make([]float32, n+1)
			fillFloat32(r, x, trial%3 == 0)
			fillFloat32(r, y, trial%3 == 1)
			mid, lg, rg := r.Float32(), float32(r.NormFloat64()), float32(r.NormFloat64())
			wantX, wantY := append([]float32(nil), x...), append([]float32(nil), y...)
			for i := range x {
				l := float32(mid * x[i])
				wantX[i] = lg * (l - y[i])
				wantY[i] = rg * (l + y[i])
			}
			StereoMerge(x, y, mid, lg, rg)
			if i := sameSlices(x, wantX); i >= 0 {
				t.Fatalf("n %d: x[%d] = %v, want %v", n, i, x[i], wantX[i])
			}
			if i := sameSlices(y, wantY); i >= 0 {
				t.Fatalf("n %d: y[%d] = %v, want %v", n, i, y[i], wantY[i])
			}
		}
	})
}
