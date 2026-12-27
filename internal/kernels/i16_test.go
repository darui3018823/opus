package kernels

import (
	"math"
	"math/rand"
	"testing"
)

func TestInt16ConversionsMatchScalar(t *testing.T) { runTrials(t, 81, 300, checkInt16Conversions) }

func checkInt16Conversions(t *testing.T, r *rand.Rand, trial int) {
	n := r.Intn(60)
	l := make([]int16, n)
	rt := make([]int16, n)
	for i := range l {
		l[i], rt[i] = int16(r.Uint32()), int16(r.Uint32())
		if r.Intn(8) == 0 {
			l[i], rt[i] = math.MinInt16, math.MaxInt16
		}
	}
	mono := make([]float32, n+1)
	stereo := make([]float32, 2*n+1)
	Int16ToFloat32(mono, l)
	InterleaveInt16(stereo, l, rt)
	for i := range l {
		if mono[i] != float32(float64(l[i])/32768) ||
			stereo[2*i] != float32(float64(l[i])/32768) ||
			stereo[2*i+1] != float32(float64(rt[i])/32768) {
			t.Fatalf("n %d: sample %d (%d, %d) = %v, (%v, %v)", n, i, l[i], rt[i], mono[i], stereo[2*i], stereo[2*i+1])
		}
	}
	pcm := make([]int16, 2*n+1)
	InterleavePCM16(pcm, l, rt)
	for i := range l {
		if pcm[2*i] != l[i] || pcm[2*i+1] != rt[i] {
			t.Fatalf("n %d: pair %d is (%d, %d), want (%d, %d)", n, i, pcm[2*i], pcm[2*i+1], l[i], rt[i])
		}
	}
	if mono[n] != 0 || stereo[2*n] != 0 || pcm[2*n] != 0 {
		t.Fatalf("n %d: wrote past the end", n)
	}
}

func TestAddFloat32(t *testing.T) { runTrials(t, 133, 300, checkAddFloat32) }

func checkAddFloat32(t *testing.T, r *rand.Rand, trial int) {
	n := r.Intn(70)
	dst, src := make([]float32, n+1), make([]float32, n)
	fillFloat32(r, dst, trial%3 == 0)
	fillFloat32(r, src, trial%3 == 0)
	want := append([]float32(nil), dst...)
	for i, v := range src {
		want[i] += v
	}
	AddFloat32(dst, src)
	if i := sameSlices(dst, want); i >= 0 {
		t.Fatalf("n %d: value %d is %v, want %v", n, i, dst[i], want[i])
	}
}

func TestWithinUnit(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		next := math.Nextafter32(1, 2)
		for n := 0; n < 70; n++ {
			x := make([]float32, n)
			for i := range x {
				x[i] = float32(i%3 - 1)
			}
			if !WithinUnit(x) {
				t.Fatalf("n %d: samples in [-1, 1] rejected", n)
			}
			for i := range x {
				old := x[i]
				for _, bad := range []float32{next, -next, float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
					x[i] = bad
					if WithinUnit(x) {
						t.Fatalf("n %d: %v at %d accepted", n, bad, i)
					}
				}
				x[i] = old
			}
		}
	})
}
