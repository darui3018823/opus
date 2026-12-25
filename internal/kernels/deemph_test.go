package kernels

import (
	"math"
	"math/rand"
	"testing"
)

func TestDeemphasis2MatchesReference(t *testing.T) { runTrials(t, 128, 1500, checkDeemphasis2) }

func checkDeemphasis2(t *testing.T, r *rand.Rand, trial int) {
	n := []int{120, 240, 480, 960, 1920, 8 * (60 + r.Intn(100)), r.Intn(1000)}[r.Intn(7)]
	x0, x1 := make([]float32, n), make([]float32, n)
	mem := [2]float32{float32(r.NormFloat64() * 1e4), float32(r.NormFloat64() * 1e4)}
	switch trial % 5 {
	case 0:
		fillFloat32(r, x0, true)
		fillFloat32(r, x1, true)
	case 1: // nearly constant: restarted segments keep a different state
		for i := range x0 {
			x0[i], x1[i] = 1000, float32(r.Intn(2))*1e-3
		}
	case 2: // silence but for the segment starts, which are tested for it
		for i := 0; i < n; i += max(n/4, 1) {
			x0[i] = 1
		}
	case 3: // a loud start and a quiet rest
		for i := range x0 {
			g := 3e4 / float64(1+i*i)
			x0[i], x1[i] = float32(r.NormFloat64()*g), float32(r.NormFloat64())
		}
	default:
		for i := range x0 {
			x0[i], x1[i] = float32(r.NormFloat64()*3000), float32(r.NormFloat64()*300)
		}
	}
	for _, accum := range []bool{false, true} {
		got, want := make([]float32, 2*n+1), make([]float32, 2*n)
		got[2*n] = 7
		gotMem, wantMem := mem, mem
		for i := range x0 {
			for c, v := range [2]float32{x0[i], x1[i]} {
				var y float32
				if accum {
					y = v + wantMem[c]
					y += 1e-30
				} else {
					y = v + 1e-30
					y += wantMem[c]
				}
				wantMem[c] = float32(0.850006103515625 * y)
				want[2*i+c] = y * (1.0 / 32768)
			}
		}
		Deemphasis2(got, x0, x1, &gotMem, accum)
		got = append(got, gotMem[:]...)
		for i, w := range append(want, 7, wantMem[0], wantMem[1]) {
			g := got[i]
			if math.Float32bits(g) != math.Float32bits(w) && !(g != g && w != w) {
				t.Fatalf("trial %d n %d accum %v: value %d of %d+3 is %v, want %v", trial, n, accum, i, 2*n, g, w)
			}
		}
	}
}

func BenchmarkDeemphasis2(b *testing.B) {
	r := rand.New(rand.NewSource(129))
	x0, x1, out := make([]float32, 960), make([]float32, 960), make([]float32, 1920)
	for i := range x0 {
		x0[i], x1[i] = float32(r.NormFloat64()*3000), float32(r.NormFloat64()*3000)
	}
	var mem [2]float32
	for _, accum := range []bool{false, true} {
		name := map[bool]string{false: "plain/", true: "accum/"}[accum]
		b.Run(name+Features(), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				Deemphasis2(out, x0, x1, &mem, accum)
			}
		})
		b.Run(name+"480/"+Features(), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				Deemphasis2(out[:960], x0[:480], x1[:480], &mem, accum)
			}
		})
		b.Run(name+"generic", func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				deemphasis2Generic(out, x0, x1, &mem, accum)
			}
		})
	}
}

func TestEqualBits(t *testing.T) {
	nan, zero := float32(math.NaN()), float32(0)
	for _, c := range []struct {
		a, b []float32
		want bool
	}{
		{nil, []float32{}, true},
		{[]float32{1, nan}, []float32{1, nan}, true},
		{[]float32{1, zero}, []float32{1, float32(math.Copysign(0, -1))}, false},
		{[]float32{1, 2}, []float32{1, 3}, false},
		{[]float32{1, 2}, []float32{1}, false},
	} {
		if got := EqualBits(c.a, c.b); got != c.want {
			t.Errorf("EqualBits(%v, %v) = %v", c.a, c.b, got)
		}
	}
}
