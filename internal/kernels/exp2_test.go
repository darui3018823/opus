package kernels

import (
	"math"
	"math/rand"
	"testing"
)

func TestExp2sMatchesExp2(t *testing.T) { runTrials(t, 131, 3000, checkExp2s) }

func checkExp2s(t *testing.T, r *rand.Rand, trial int) {
	n := r.Intn(30)
	src, dst := make([]float32, n), make([]float32, n+1)
	for i := range src {
		src[i] = float32(r.Float64()*40 - 20)
		switch {
		case trial%4 == 1 && r.Intn(20) == 0:
			src[i] = specialFloat32(r)
		case trial%4 == 2 && r.Intn(4) == 0: // 2**x is exact or nearly so
			src[i] = float32(r.Intn(250) - 125)
		case trial%4 == 3:
			src[i] = float32(r.Float64()*260 - 130)
		}
	}
	dst[n] = 7
	done := Exp2s(dst, src)
	for i, x := range src {
		y, ok := Exp2(x)
		if ok != (i < done) {
			t.Fatalf("trial %d: stopped after %d of %d values, but Exp2(%v) of value %d is %v", trial, done, n, x, i, ok)
		}
		if !ok {
			break
		}
		if math.Float32bits(dst[i]) != math.Float32bits(y) {
			t.Fatalf("trial %d: 2**%v = %v, want %v", trial, x, dst[i], y)
		}
	}
	if dst[n] != 7 {
		t.Fatalf("trial %d: wrote past the end", trial)
	}
}

// TestExp2Undecided looks for arguments that Exp2 leaves open, for which the
// vector version must stop too.
func TestExp2Undecided(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		found := 0
		// 2**x crosses the first halfway point above 1 at x = 2**-24/ln(2).
		mid := math.Float32bits(float32(1.0 / (1 << 24) / math.Ln2))
		for b := mid - 5000; b < mid+5000; b++ {
			x := math.Float32frombits(b)
			src := []float32{1.3, 2.4, x, 0.7}
			want := 4
			if _, ok := Exp2(x); !ok {
				want = 2
				found++
			}
			if got := Exp2s(make([]float32, 4), src); got != want {
				t.Fatalf("Exp2s stopped after %d values for %v, want %d", got, x, want)
			}
		}
		if found == 0 {
			t.Error("no undecided argument tested")
		}
	})
}

func BenchmarkExp2s(b *testing.B) {
	r := rand.New(rand.NewSource(132))
	src, dst := make([]float32, 21), make([]float32, 21)
	for i := range src {
		src[i] = float32(r.Float64()*15 - 3)
	}
	b.Run(Features(), func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			Exp2s(dst, src)
		}
	})
	b.Run("generic", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			for j, x := range src {
				dst[j], _ = Exp2(x)
			}
		}
	})
}

// TestExp2BoundaryValues covers arguments across the supported range,
// including values near the ±120 limits where the uint32 table index is
// largest.
func TestExp2BoundaryValues(t *testing.T) {
	for _, x := range []float32{
		-119.99999, -119.5, -10.25, -1, -0.5, -1e-7,
		0, 1e-7, 0.5, 1, 10.25, 119, 119.99999,
	} {
		got, ok := Exp2(x)
		if !ok {
			t.Fatalf("Exp2(%v) undecided", x)
		}
		want := float32(math.Exp2(float64(x)))
		if math.Float32bits(got) != math.Float32bits(want) {
			t.Errorf("Exp2(%v) = %v (%08x), want %v (%08x)", x, got, math.Float32bits(got), want, math.Float32bits(want))
		}
	}
}
