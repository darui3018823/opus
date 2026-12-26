package kernels

import (
	"fmt"
	"math/rand"
	"testing"
)

func TestDeinterleaveMatchesReference(t *testing.T) { runTrials(t, 130, 400, checkDeinterleave) }

func TestInterleaveMatchesReference(t *testing.T) { runTrials(t, 131, 400, checkInterleave) }

func checkInterleave(t *testing.T, r *rand.Rand, trial int) {
	stride := []int{1, 2, 4, 8, 3, 16}[r.Intn(6)]
	n := []int{120, r.Intn(40)}[r.Intn(2)]
	src := make([]float32, stride*n)
	fillFloat32(r, src, true)
	got := make([]float32, stride*n+1)
	got[stride*n] = 7
	want := make([]float32, stride*n+1)
	want[stride*n] = 7
	for i, v := range src {
		want[i%n*stride+i/n] = v
	}
	Interleave(got, src, stride)
	if i := sameSlices(got, want); i >= 0 {
		t.Fatalf("stride %d n %d: value %d is %v, want %v", stride, n, i, got[i], want[i])
	}
}

func BenchmarkInterleave(b *testing.B) {
	dst, src := make([]float32, 960), make([]float32, 960)
	for _, stride := range []int{2, 4, 8} {
		b.Run(fmt.Sprintf("%d/%s", stride, Features()), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				Interleave(dst, src, stride)
			}
		})
		b.Run(fmt.Sprintf("%d/generic", stride), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				interleaveGeneric(dst, src, stride, 0)
			}
		})
	}
}

func checkDeinterleave(t *testing.T, r *rand.Rand, trial int) {
	stride := []int{1, 2, 4, 8, 3, 16}[r.Intn(6)]
	n := []int{120, r.Intn(40)}[r.Intn(2)]
	src := make([]float32, stride*n)
	fillFloat32(r, src, true)
	got := make([]float32, stride*n+1)
	got[stride*n] = 7
	want := make([]float32, stride*n+1)
	want[stride*n] = 7
	for i, v := range src {
		want[i%stride*n+i/stride] = v
	}
	Deinterleave(got, src, stride)
	if i := sameSlices(got, want); i >= 0 {
		t.Fatalf("stride %d n %d: value %d is %v, want %v", stride, n, i, got[i], want[i])
	}
}

func BenchmarkDeinterleave(b *testing.B) {
	dst, src := make([]float32, 960), make([]float32, 960)
	for _, stride := range []int{2, 4, 8} {
		b.Run(fmt.Sprintf("%d/%s", stride, Features()), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				Deinterleave(dst, src, stride)
			}
		})
		b.Run(fmt.Sprintf("%d/generic", stride), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				deinterleaveGeneric(dst, src, stride, 0)
			}
		})
	}
}
