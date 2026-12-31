package celt

import (
	"math"
	"math/rand"
	"testing"
)

func TestBiasedLogE(t *testing.T) {
	inf, nan := float32(math.Inf(1)), float32(math.NaN())
	below := math.Nextafter32(2, 0)
	values := []float32{0, float32(math.Copysign(0, -1)), 1, -1, 2, -2, below, -below, 28, -28, inf, -inf, nan}
	check := func(logE, prev, prevError float32) {
		want := logE
		if d := logE - prev; d < 2 && d > -2 {
			want = logE - float32(float32(0.25)*prevError)
		}
		got := biasedLogE(logE, prev, prevError)
		if math.Float32bits(got) != math.Float32bits(want) && (got == got || want == want) {
			t.Fatalf("biasedLogE(%v, %v, %v) = %v, want %v", logE, prev, prevError, got, want)
		}
	}
	for _, a := range values {
		for _, b := range values {
			for _, c := range values {
				check(a, b, c)
			}
		}
	}
	r := rand.New(rand.NewSource(1))
	for range 100000 {
		check(float32(r.NormFloat64()*4), float32(r.NormFloat64()*4), float32(r.NormFloat64()))
	}
}
