package kernels

import (
	"fmt"
	"math"
	"math/rand"
	"testing"
)

// warpedAutocorrScalar is silk_warped_autocorrelation_FLP for one input.
func warpedAutocorrScalar(c []float64, x []float64, order int, warping float64) {
	state := make([]float64, order+1)
	for _, tmp1 := range x {
		for i := 0; i < order; i += 2 {
			tmp2 := state[i] + float64(warping*(state[i+1]-tmp1))
			state[i] = tmp1
			c[i] += float64(state[0] * tmp1)
			tmp1 = state[i+1] + float64(warping*(state[i+2]-tmp2))
			state[i+1] = tmp2
			c[i+1] += float64(state[0] * tmp2)
		}
		state[order] = tmp1
		c[order] += float64(state[0] * tmp1)
	}
}

func TestWarpedAutocorr4MatchesScalar(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		r := rand.New(rand.NewSource(31))
		for trial := 0; trial < 400; trial++ {
			order := 2 * (1 + r.Intn(MaxShapeOrder/2))
			n := 1 + r.Intn(360)
			warping := float64(float32(r.Float64()*0.9 - 0.1))
			x := make([][4]float64, n)
			for i := range x {
				for k := range x[i] {
					v := float64(float32(r.NormFloat64() * 3000))
					if trial%5 == 0 && r.Intn(7) == 0 {
						v = [...]float64{0, math.Copysign(0, -1), 1e-310, 32767}[r.Intn(4)]
					}
					x[i][k] = v
				}
			}
			var got [MaxShapeOrder + 1][4]float64
			WarpedAutocorr4(&got, x, order, warping)
			for k := 0; k < 4; k++ {
				in := make([]float64, n)
				for i := range x {
					in[i] = x[i][k]
				}
				want := make([]float64, order+1)
				warpedAutocorrScalar(want, in, order, warping)
				for i := range want {
					if math.Float64bits(got[i][k]) != math.Float64bits(want[i]) {
						t.Fatalf("trial %d order %d n %d lane %d lag %d: got %v want %v", trial, order, n, k, i, got[i][k], want[i])
					}
				}
			}
		}
	})
}

func BenchmarkWarpedAutocorr4(b *testing.B) {
	// Complexity 5 and 10, one 20 ms frame at 16 kHz.
	for _, order := range []int{16, 24} {
		b.Run(fmt.Sprintf("order%d", order), func(b *testing.B) {
			r := rand.New(rand.NewSource(32))
			x := make([][4]float64, 240)
			for i := range x {
				for k := range x[i] {
					x[i][k] = r.NormFloat64() * 3000
				}
			}
			for range b.N {
				var c [MaxShapeOrder + 1][4]float64
				WarpedAutocorr4(&c, x, order, 0.24)
			}
		})
	}
}
