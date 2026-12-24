package kernels

import (
	"math"
	"math/rand"
	"testing"
)

func TestLagProductsMatchSerialSums(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		r := rand.New(rand.NewSource(61))
		for trial := 0; trial < 600; trial++ {
			n, k := r.Intn(70), r.Intn(40)
			lags := make([]int, k)
			for i := range lags {
				lags[i] = r.Intn(90)
			}
			x, y := make([]float32, n), make([]float32, n+90)
			fillFloat32(r, x, trial%4 == 0)
			fillFloat32(r, y, trial%4 == 0)
			a := make([]float32, k+1)
			fillFloat32(r, a, false)
			b := append([]float32(nil), a...)
			LagProducts(x, y, lags, a)
			for j, lag := range lags {
				for i, v := range x {
					b[j] += float32(v * y[lag+i])
				}
			}
			if i := sameSlices(a, b); i >= 0 {
				t.Fatalf("trial %d n %d k %d: sum %d got %v want %v", trial, n, k, i, a[i], b[i])
			}
		}
	})
}

func TestLagProducts64MatchGeneric(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		r := rand.New(rand.NewSource(62))
		for trial := 0; trial < 600; trial++ {
			groups, k := r.Intn(30), r.Intn(20)
			x, y := make([]float32, 4*groups), make([]float32, 4*groups+k)
			fillFloat32(r, x, trial%4 == 0)
			fillFloat32(r, y, trial%4 == 0)
			a, b := make([]float64, k), make([]float64, k)
			for i := range a {
				a[i] = r.NormFloat64()
				b[i] = a[i]
			}
			LagProducts64(x, y, groups, a)
			lagProducts64Generic(x, y, b, 0)
			for i := range a {
				if math.Float64bits(a[i]) != math.Float64bits(b[i]) && !(a[i] != a[i] && b[i] != b[i]) {
					t.Fatalf("trial %d groups %d: sum %d of %d got %v want %v", trial, groups, i, k, a[i], b[i])
				}
			}
		}
	})
}

func TestLPCResidual32MatchesGeneric(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		r := rand.New(rand.NewSource(63))
		for trial := 0; trial < 600; trial++ {
			n, order := r.Intn(100), r.Intn(25)
			s, coef := make([]float32, n+order), make([]float32, order)
			fillFloat32(r, s, trial%4 == 0)
			fillFloat32(r, coef, trial%4 == 0)
			a, b := make([]float32, n), make([]float32, n)
			LPCResidual32(a, s, coef)
			lpcResidual32Generic(b, s, coef, 0)
			if i := sameSlices(a, b); i >= 0 {
				t.Fatalf("trial %d n %d order %d: %d got %v want %v", trial, n, order, i, a[i], b[i])
			}
		}
	})
}
