package celt

import (
	"math"
	"math/rand"
	"testing"
)

func TestMediansOf5(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for trial := range 20000 {
		n := r.Intn(NumBands48000 + 1)
		x := make([]float32, n)
		for i := range x {
			x[i] = float32(r.NormFloat64() * 10)
			switch {
			case trial%3 == 0: // many equal values
				x[i] = float32(r.Intn(3) - 1)
			case trial%7 == 0 && r.Intn(20) == 0:
				x[i] = float32(math.Inf(r.Intn(2) - 1))
			case trial%7 == 1 && r.Intn(20) == 0:
				x[i] = float32(math.NaN())
			}
		}
		var got [NumBands48000]float32
		mediansOf5(&got, x)
		for i := 2; i < n-2; i++ {
			want := medianOf5F32(x[i-2 : i+3])
			if got[i] != want && (got[i] == got[i] || want == want) {
				t.Fatalf("trial %d: median of %v is %v, want %v", trial, x[i-2:i+3], got[i], want)
			}
		}
	}
}
