package kernels

import (
	"math"
	"math/rand"
	"testing"
)

func TestShapeLPC4MatchesGeneric(t *testing.T) { runTrials(t, 95, 600, checkShapeLPC4) }

func checkShapeLPC4(t *testing.T, r *rand.Rand, trial int) {
	order := 2 + r.Intn(MaxShapeOrder-1)
	c := shapeCorrelations(r, order)
	if trial%8 == 0 {
		c[r.Intn(order+1)][r.Intn(4)] = 0
	}
	warping, chirp := float32(r.Float64()*0.3), float32(0.9+r.Float64()*0.1)
	var got, want ShapeLPC4
	d := c
	got.Run(&c, order, warping, chirp)
	want.runGeneric(&d, order, warping, chirp)
	same := func(name string, i int, a, b [4]float32) {
		for k := range a {
			if math.Float32bits(a[k]) != math.Float32bits(b[k]) && (a[k] == a[k] || b[k] == b[k]) {
				t.Fatalf("trial %d order %d: %s %d lane %d got %v want %v", trial, order, name, i, k, a[k], b[k])
			}
		}
	}
	for i := range MaxShapeOrder {
		same("AR", i, got.AR[i], want.AR[i])
		same("Monic", i, got.Monic[i], want.Monic[i])
	}
	same("Gain", 0, got.Gain, want.Gain)
	same("MaxAbs", 0, got.MaxAbs, want.MaxAbs)
}

// shapeCorrelations returns the autocorrelations of four coloured noises.
func shapeCorrelations(r *rand.Rand, order int) (c [MaxShapeOrder + 1][4]float64) {
	var x [240]float64
	for k := range 4 {
		pole, level := 1.9*r.Float64()-0.95, math.Exp(8*r.Float64())
		var s float64
		for i := range x {
			s = float64(pole*s) + float64(level*r.NormFloat64())
			x[i] = s
		}
		for i := range order + 1 {
			var sum float64
			for j, v := range x[i:] {
				sum += float64(v * x[j])
			}
			c[i][k] = float64(float32(sum))
		}
		c[0][k] = float64(float32(c[0][k]*(1+3e-5)) + 1)
	}
	return c
}

func BenchmarkShapeLPC4(b *testing.B) {
	c := shapeCorrelations(rand.New(rand.NewSource(96)), 24)
	var s ShapeLPC4
	for range b.N {
		d := c
		s.Run(&d, 24, 0.24, 0.95)
	}
}

func TestShapeWindow4(t *testing.T) { runTrials(t, 97, 300, checkShapeWindow4) }

func checkShapeWindow4(t *testing.T, r *rand.Rand, trial int) {
	lanes, stride, n := r.Intn(5), r.Intn(90), r.Intn(250)
	x, w := make([]float64, 3*stride+n), make([]float32, n)
	for i := range x {
		x[i] = r.NormFloat64() * 5000
	}
	fillFloat32(r, w, trial%4 == 0)
	got := make([][4]float64, n+1)
	ShapeWindow4(got, x, stride, lanes, w)
	for i := range got {
		for k, v := range got[i] {
			var want float64
			if i < n && k < lanes {
				want = float64(float32(x[k*stride+i]) * w[i])
			}
			if v != want && (v == v || want == want) {
				t.Fatalf("trial %d: sample %d of lane %d is %v, want %v", trial, i, k, v, want)
			}
		}
	}
}

func BenchmarkShapeWindow4(b *testing.B) {
	dst, x, w := make([][4]float64, 240), make([]float64, 480), make([]float32, 240)
	for range b.N {
		ShapeWindow4(dst, x, 80, 4, w)
	}
}
