package celt

import (
	"math"
	"math/rand"
	"testing"
)

// prefilterHurtsRef is run_prefilter's cancel_pitch from the serial sums.
func prefilterHurtsRef(in, out [][]float32, inAt, outAt, N int, gain float32) bool {
	var before, after [2]float32
	for c := range out {
		for i := 0; i < N; i++ {
			before[c] += float32(math.Abs(float64(in[c][inAt+i])))
			after[c] += float32(math.Abs(float64(out[c][outAt+i])))
		}
	}
	if len(out) != 2 {
		return after[0] > before[0]
	}
	var thresh [2]float32
	thresh[0] = float32(float32(float32(0.25)*gain)*before[0]) + float32(float32(0.01)*before[1])
	thresh[1] = float32(float32(float32(0.25)*gain)*before[1]) + float32(float32(0.01)*before[0])
	if after[0]-before[0] > thresh[0] || after[1]-before[1] > thresh[1] {
		return true
	}
	return before[0]-after[0] < thresh[0] && before[1]-after[1] < thresh[1]
}

// TestPrefilterHurtsMatchesReference steers the sums of the filtered frame
// to, just below and just above every threshold of the decision, where the
// estimates cannot decide it, and to random places.
func TestPrefilterHurtsMatchesReference(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	count := [2]int{}
	for iter := 0; iter < 20000; iter++ {
		N := 120 << uint(r.Intn(4))
		C := 1 + r.Intn(2)
		gain := float32(r.Intn(9)) * 0.09375
		inAt, outAt := r.Intn(9), r.Intn(9)
		in, out := make([][]float32, C), make([][]float32, C)
		amp := math.Pow(10, r.Float64()*8-4)
		for c := range in {
			in[c] = make([]float32, inAt+N)
			for i := range in[c] {
				in[c][i] = float32((r.Float64()*2 - 1) * amp)
			}
			amp *= r.Float64() * 2
		}
		var sum [2]float64
		for c := range in {
			for _, v := range in[c][inAt:] {
				sum[c] += math.Abs(float64(v))
			}
		}
		for c := range out {
			rel := 0.0
			if C == 2 && sum[c] > 0 {
				rel = 0.25*float64(gain) + 0.01*sum[1-c]/sum[c]
			}
			factor := 1 + rel*float64(r.Intn(3)-1)
			switch r.Intn(4) {
			case 0:
				factor = 0.5 + r.Float64()
			case 1:
				factor *= 1 + (r.Float64()-0.5)*1e-3
			case 2:
				factor *= 1 + (r.Float64()-0.5)*1e-6
			}
			out[c] = make([]float32, outAt+N)
			for i := range out[c][outAt:] {
				out[c][outAt+i] = float32(float64(in[c][inAt+i]) * factor)
			}
		}
		if iter%1000 == 0 {
			out[0][outAt+r.Intn(N)] = float32(math.NaN())
		}
		got, want := prefilterHurts(in, out, inAt, outAt, N, gain), prefilterHurtsRef(in, out, inAt, outAt, N, gain)
		if got != want {
			t.Fatalf("iter %d C %d N %d gain %v: got %v, want %v", iter, C, N, gain, got, want)
		}
		if want {
			count[1]++
		} else {
			count[0]++
		}
	}
	if count[0] < 1000 || count[1] < 1000 {
		t.Fatalf("one-sided test: %v", count)
	}
}
