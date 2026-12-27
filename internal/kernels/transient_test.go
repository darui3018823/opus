package kernels

import (
	"math/rand"
	"testing"
)

// transientForwardReference runs transient_analysis' loops for one channel
// one after the other.
func transientForwardReference(in, tmp []float32, decay float32) (h0, h1, mem, mean float32) {
	y := make([]float32, 2*len(tmp))
	for i := range y {
		x := in[i]
		y[i] = h0 + x
		m00 := h0
		h0 = float32(h0-x) + float32(0.5*h1)
		h1 = x - m00
	}
	for i := range y[:min(12, len(y))] {
		y[i] = 0
	}
	for i := range tmp {
		e := float32(y[2*i]*y[2*i]) + float32(y[2*i+1]*y[2*i+1])
		mean += e
		mem = e + float32((1-decay)*mem)
		tmp[i] = decay * mem
	}
	return h0, h1, mem, mean
}

func TestTransientForwardMatchesReference(t *testing.T) {
	runTrials(t, 65, 1000, checkTransientForward)
}

func checkTransientForward(t *testing.T, r *rand.Rand, trial int) {
	n := r.Intn(150)
	decay := []float32{0.0625, 0.03125}[r.Intn(2)]
	a, b := make([]float32, 2*n), make([]float32, 2*n)
	fillFloat32(r, a, trial%4 == 3)
	fillFloat32(r, b, trial%4 == 3)
	x := make([]float32, r.Intn(300))
	fillFloat32(r, x, trial%4 == 3)
	lagEnd := 0
	if len(x) > 64 {
		lagEnd = r.Intn(len(x) - 63)
		if trial%3 == 0 {
			lagEnd = len(x) - 64
		}
	}
	tmpA, tmpB := make([]float32, n), make([]float32, n)
	wantA, wantB := make([]float32, n), make([]float32, n)
	var got, want TransientForward
	got.Run(a, b, tmpA, tmpB, decay, x, lagEnd)
	want.H0[0], want.H1[0], want.Mem[0], want.Mean[0] = transientForwardReference(a, wantA, decay)
	want.H0[1], want.H1[1], want.Mem[1], want.Mean[1] = transientForwardReference(b, wantB, decay)
	for k, lag := range ToneLags {
		for i := 0; i < lagEnd; i++ {
			want.Lag[k] += float32(x[i] * x[i+lag])
		}
	}
	if i := sameSlices(tmpA, wantA); i >= 0 {
		t.Fatalf("trial %d n %d: a %d got %v want %v", trial, n, i, tmpA[i], wantA[i])
	}
	if i := sameSlices(tmpB, wantB); i >= 0 {
		t.Fatalf("trial %d n %d: b %d got %v want %v", trial, n, i, tmpB[i], wantB[i])
	}
	flat := func(s *TransientForward) []float32 {
		out := append([]float32{}, s.H0[:]...)
		out = append(append(append(out, s.H1[:]...), s.Mem[:]...), s.Mean[:]...)
		return append(out, s.Lag[:]...)
	}
	if i := sameSlices(flat(&got), flat(&want)); i >= 0 {
		t.Fatalf("trial %d n %d lagEnd %d: state %d got %+v want %+v", trial, n, lagEnd, i, got, want)
	}
}
